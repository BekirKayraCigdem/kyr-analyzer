package retention

import (
	"context"
	"errors"
	"fmt"
	"slices"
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
	arch := NewCHArchiver(conn)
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

	// Release sonrası düşer; arşiv durur.
	if err := arch.Release(ctx, day(5)); err != nil {
		t.Fatal(err)
	}
	if dropped, err = j.RunOnce(ctx); err != nil || !slices.Equal(dropped, []string{day(5)}) {
		t.Fatalf("release sonrası: %v %v", dropped, err)
	}
	if n := rowCount(t, conn, "toYYYYMMDD(ts) = "+day(5)); n != 0 {
		t.Fatalf("partition kalmış: %d", n)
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
