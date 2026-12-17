package retention

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

func rowCount(t *testing.T, conn driver.Conn, where string) uint64 {
	t.Helper()
	var n uint64
	if err := conn.QueryRow(context.Background(), "SELECT count() FROM logs WHERE "+where).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestJanitor_ArchiveRestorePinRelease(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	day := func(d int) string { return today.AddDate(0, 0, -d).Format("20060102") }
	for _, d := range []int{6, 5, 3, 0} {
		ts := today.AddDate(0, 0, -d).Add(time.Hour).Format("2006-01-02 15:04:05")
		q := fmt.Sprintf("INSERT INTO logs (ts, received_at, devid, type, raw) SELECT toDateTime64('%s', 3, 'UTC'), now64(3), 'FG', 'traffic', randomPrintableASCII(100) FROM numbers(500)", ts)
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	db := NewCHStore(conn)
	arch := testArchiver(t, conn)
	j := NewJanitor(db, func(context.Context) (uint64, error) { return 0, nil }, nil, nil)
	j.RawDays = func(context.Context) (int64, error) { return 4, nil } // 6 ve 5 gün önce dolar
	j.Archiver, j.Pinned = arch, arch.Pinned
	j.ArchiveOn = func(context.Context) (bool, error) { return true, nil }

	dropped, err := j.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(dropped, []string{day(6), day(5)}) {
		t.Fatalf("dropped=%v", dropped)
	}
	list, err := arch.List(ctx)
	if err != nil || len(list) != 2 || list[0].ID != day(5) || list[1].ID != day(6) || list[0].Restored {
		t.Fatalf("list=%+v err=%v", list, err)
	}
	if list[0].Day != today.AddDate(0, 0, -5).Format("2006-01-02") || list[0].Bytes == 0 {
		t.Fatalf("list[0]=%+v", list[0])
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+day(5)); n != 0 {
		t.Fatalf("partition düşmedi: %d", n)
	}
	// Arşivsiz id.
	if err := arch.RestorePinned(ctx, day(1), time.Now().Add(time.Hour)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("arşivsiz restore: %v", err)
	}
	// Etkin partition'a restore 409 (yinelenen satır olmaz).
	if err := arch.Archive(ctx, day(3)); err != nil {
		t.Fatal(err)
	}
	if err := arch.RestorePinned(ctx, day(3), time.Now().Add(time.Hour)); !errors.Is(err, ErrActive) {
		t.Fatalf("etkin partition restore: %v", err)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+day(3)); n != 500 {
		t.Fatalf("satır sayısı değişti: %d", n)
	}
	// Mevcut arşivi tekrar arşivlemek başarılı sayılır.
	if err := arch.Archive(ctx, day(5)); err != nil {
		t.Fatalf("var olan arşiv: %v", err)
	}

	if err := arch.RestorePinned(ctx, day(5), time.Now().Add(24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+day(5)); n != 500 {
		t.Fatalf("restore sonrası satır = %d", n)
	}
	list, _ = arch.List(ctx)
	if !list[1].Restored || list[1].KeepUntil == nil || list[0].Restored {
		t.Fatalf("restored bayrağı: %+v", list)
	}
	if err := arch.Delete(ctx, day(5)); !errors.Is(err, ErrPinned) {
		t.Fatalf("pinned delete: %v", err)
	}

	// Sabitliyken janitor düşürmez ve yeniden arşivlemez.
	if dropped, err = j.RunOnce(ctx); err != nil || len(dropped) != 0 {
		t.Fatalf("sabitli partition düştü: %v %v", dropped, err)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+day(5)); n != 500 {
		t.Fatalf("sabitli partition satırı = %d", n)
	}

	// Release partition'ı hemen düşürür (janitor'ın ulaşmasını beklemeden); arşiv durur.
	if err := arch.Release(ctx, day(5)); err != nil {
		t.Fatal(err)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+day(5)); n != 0 {
		t.Fatalf("release sonrası partition kalmış: %d", n)
	}
	if pins, _ := arch.Pinned(ctx); len(pins) != 0 {
		t.Fatalf("sabit kalkmalı: %v", pins)
	}
	if dropped, err = j.RunOnce(ctx); err != nil || len(dropped) != 0 {
		t.Fatalf("janitor'a düşecek bir şey kalmamalı: %v %v", dropped, err)
	}
	list, _ = arch.List(ctx)
	if len(list) != 3 || list[1].ID != day(5) || list[1].Restored {
		t.Fatalf("arşiv durmalı: %+v", list)
	}
	// Delete arşivi silinmiş işaretler: listeden kalkar, ikinci silme 404, restore 404;
	// archive-prune sorgusu (deleted=1) bu kimliği görür.
	if err := arch.Delete(ctx, day(5)); err != nil {
		t.Fatalf("delete: %v", err)
	}
	if list, _ = arch.List(ctx); len(list) != 2 {
		t.Fatalf("silinen arşiv listede kalmış: %+v", list)
	}
	if err := arch.Delete(ctx, day(5)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ikinci delete: %v", err)
	}
	if err := arch.Restore(ctx, day(5)); !errors.Is(err, ErrNotFound) {
		t.Fatalf("silinen arşiv restore: %v", err)
	}
	var del []string
	rows, qerr := conn.Query(ctx, "SELECT partition FROM archives FINAL WHERE deleted = 1")
	if qerr != nil {
		t.Fatal(qerr)
	}
	for rows.Next() {
		var p string
		_ = rows.Scan(&p)
		del = append(del, p)
	}
	rows.Close()
	if !slices.Equal(del, []string{day(5)}) {
		t.Fatalf("deleted=1 kimlikler: %v", del)
	}
	// Bugünün partition'ı asla arşivlenmez.
	if err := arch.Archive(ctx, day(0)); err == nil {
		t.Fatal("bugün arşivlenmemeli")
	}
}

// testArchiver arşivleri Disk('backups') altında test veritabanına özel bir dizine yazar
// (test/<veritabanı>/archive/): aynı ClickHouse'u paylaşan üretim arşivleriyle (archive/logs-<gün>.zip)
// ve önceki test koşularıyla çakışmaz.
func testArchiver(t *testing.T, conn driver.Conn) *CHArchiver {
	t.Helper()
	var db string
	if err := conn.QueryRow(context.Background(), "SELECT currentDatabase()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	a := NewCHArchiver(conn)
	a.dir = "test/" + db + "/archive/"
	return a
}

// seedDay logs'a n satır yazar. Arşiv dosyaları (archive/logs-<id>.zip) testler arasında aynı diski paylaşır;
// bu yüzden her test kendine ait mutlak bir gün (YYYYMMDD) kullanır; "" canlı veri için dünü verir.
func seedDay(t *testing.T, conn driver.Conn, day string, n int) (id string) {
	t.Helper()
	d := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -1)
	if day != "" {
		var err error
		if d, err = time.Parse("20060102", day); err != nil {
			t.Fatal(err)
		}
	}
	q := fmt.Sprintf("INSERT INTO logs (ts, received_at, devid, type, raw) SELECT toDateTime64('%s', 3, 'UTC'), now64(3), 'FG', 'traffic', randomPrintableASCII(100) FROM numbers(%d)",
		d.Add(time.Hour).Format("2006-01-02 15:04:05"), n)
	if err := conn.Exec(context.Background(), q); err != nil {
		t.Fatal(err)
	}
	return d.Format("20060102")
}

// I1: arşiv alındıktan sonra logs şeması değişirse (compression.level -> codec) restore yine çalışır.
func TestArchive_RestoreAfterCodecChange(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	id := seedDay(t, conn, "20250110", 400)
	arch := testArchiver(t, conn)
	if err := arch.Archive(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE logs DROP PARTITION ID '"+id+"'"); err != nil {
		t.Fatal(err)
	}
	// compression.level=9 ile applyCodec'in yaptığı gibi tablo tanımı değişir.
	for _, q := range []string{
		"ALTER TABLE logs MODIFY COLUMN raw String CODEC(ZSTD(9))",
		"ALTER TABLE logs MODIFY COLUMN ts DateTime64(3, 'UTC') CODEC(Delta, ZSTD(9))",
	} {
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := arch.RestorePinned(ctx, id, time.Now().Add(time.Hour)); err != nil {
		t.Fatalf("şema değişikliği sonrası restore: %v", err)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+id); n != 400 {
		t.Fatalf("satır = %d", n)
	}
}

// I2/M10: aynı güne eşzamanlı iki restore satırı yinelemez.
func TestArchive_ConcurrentRestoreNoDuplicates(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	id := seedDay(t, conn, "20250111", 2000)
	arch := testArchiver(t, conn)
	if err := arch.Archive(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE logs DROP PARTITION ID '"+id+"'"); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	errs := make([]error, 4)
	for i := range errs {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = arch.RestorePinned(ctx, id, time.Now().Add(time.Hour))
		}()
	}
	wg.Wait()
	ok := 0
	for _, e := range errs {
		switch {
		case e == nil:
			ok++
		case errors.Is(e, ErrRestoring), errors.Is(e, ErrActive):
		default:
			t.Fatalf("beklenmeyen hata: %v", e)
		}
	}
	if ok != 1 {
		t.Fatalf("tam bir restore başarılı olmalı: %v", errs)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+id); n != 2000 {
		t.Fatalf("yinelenen satır: %d", n)
	}
}

// I3: dosya var ama kayıt yok -> arşiv başarılı sayılmaz (yarım zip olabilir).
func TestArchive_ExistingFileWithoutRecordIsError(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	id := seedDay(t, conn, "20250112", 100)
	arch := testArchiver(t, conn)
	if err := arch.Archive(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE archives DELETE WHERE partition = '"+id+"' SETTINGS mutations_sync = 2"); err != nil {
		t.Fatal(err)
	}
	err := arch.Archive(ctx, id)
	if !errors.Is(err, ErrExists) || !strings.Contains(err.Error(), "archive/logs-"+id+".zip") {
		t.Fatalf("beklenen ErrExists, alınan: %v", err)
	}
	if list, _ := arch.List(ctx); len(list) != 0 {
		t.Fatalf("kayıt yazılmamalı: %+v", list)
	}
	// Janitor da (raw_days) partition'ı düşürmez.
	j := NewJanitor(NewCHStore(conn), func(context.Context) (uint64, error) { return 0, nil }, nil, nil)
	j.RawDays = func(context.Context) (int64, error) { return 1, nil }
	j.Archiver, j.Pinned = arch, arch.Pinned
	j.ArchiveOn = func(context.Context) (bool, error) { return true, nil }
	if _, err := j.RunOnce(ctx); err == nil {
		t.Fatal("hata bekleniyordu")
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+id); n != 100 {
		t.Fatalf("partition düşmemeli: %d", n)
	}
}

// I4: sabiti dolmuş geri yükleme etkin kaldığı sürece arşiv silinemez.
func TestArchive_DeleteRefusedWhileActive(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	id := seedDay(t, conn, "20250113", 100)
	arch := testArchiver(t, conn)
	if err := arch.Archive(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := arch.Delete(ctx, id); !errors.Is(err, ErrActive) {
		t.Fatalf("etkin partition'ın arşivi silinmemeli: %v", err)
	}
}

// I5: sabiti süresi dolmuş geri yükleme: janitor arşivi doğrulayıp düşürür ve sabiti kaldırır.
func TestJanitor_ExpiredPinRearchivesAndUnpins(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	id := seedDay(t, conn, "20250114", 100)
	arch := testArchiver(t, conn)
	if err := arch.Archive(ctx, id); err != nil {
		t.Fatal(err)
	}
	if err := arch.pin(ctx, id, time.Now().Add(-time.Hour), 0); err != nil {
		t.Fatal(err)
	}
	j := NewJanitor(NewCHStore(conn), func(context.Context) (uint64, error) { return 0, nil }, nil, nil)
	j.RawDays = func(context.Context) (int64, error) { return 2, nil }
	j.Archiver, j.Pinned = arch, arch.Pinned
	j.ArchiveOn = func(context.Context) (bool, error) { return true, nil }
	if dropped, err := j.RunOnce(ctx); err != nil || !slices.Equal(dropped, []string{id}) {
		t.Fatalf("dropped=%v err=%v", dropped, err)
	}
	if pins, _ := arch.Pinned(ctx); len(pins) != 0 {
		t.Fatalf("sabit kalkmalı: %v", pins)
	}
	if list, _ := arch.List(ctx); len(list) != 1 || list[0].ID != id {
		t.Fatalf("arşiv durmalı: %+v", list)
	}
}

// C1: disk sınırı arşivleri de sayar; yalnız arşivler yüzünden aşılırsa en eski arşiv silinir.
func TestJanitor_CapCountsArchivesIntegration(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	old, newer := seedDay(t, conn, "20250115", 300), seedDay(t, conn, "20250116", 300)
	arch := testArchiver(t, conn)
	for _, id := range []string{old, newer} {
		if err := arch.Archive(ctx, id); err != nil {
			t.Fatal(err)
		}
		if err := conn.Exec(ctx, "ALTER TABLE logs DROP PARTITION ID '"+id+"'"); err != nil {
			t.Fatal(err)
		}
	}
	seedDay(t, conn, "", 300) // canlı veri (dün)
	store := NewCHStore(conn)
	used, _ := store.UsedBytes(ctx)
	list, _ := arch.List(ctx)
	var archBytes uint64
	for _, a := range list {
		archBytes += uint64(a.Bytes)
	}
	if archBytes == 0 {
		t.Fatal("arşiv boyutu okunamadı")
	}
	capB := used + archBytes - 1 // yalnız arşivler yüzünden aşılıyor
	j := NewJanitor(store, func(context.Context) (uint64, error) { return capB, nil }, nil, nil)
	j.Archiver, j.Pinned = arch, arch.Pinned
	dropped, err := j.RunOnce(ctx)
	if err != nil || len(dropped) != 0 {
		t.Fatalf("canlı partition düşmemeli: %v %v", dropped, err)
	}
	list, _ = arch.List(ctx)
	if len(list) != 1 || list[0].ID != newer {
		t.Fatalf("en eski arşiv silinmeli: %+v", list)
	}
	if n, _ := arch.PendingPrune(ctx); n != 1 {
		t.Fatalf("bekleyen prune = %d", n)
	}
}
