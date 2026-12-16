// Package retention disk üst sınırını koruyan janitor'ı içerir: veritabanı ve
// spool toplamı sınırı aşarsa logs'un en eski günlük partition'ını düşürür.
package retention

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/settings"
)

// Interval janitor'ın çalışma aralığıdır.
const Interval = 5 * time.Minute

// Arşivleme (BACKUP) büyük bir günlük partition için dakikalar sürebilir.
const runTimeout = 30 * time.Minute

// DB janitor'ın veritabanı işlemleridir.
type DB interface {
	// UsedBytes veritabanındaki aktif parçaların diskteki toplam boyutudur.
	UsedBytes(ctx context.Context) (uint64, error)
	// Partitions logs'un aktif partition kimliklerini (YYYYMMDD) artan sırayla döner.
	Partitions(ctx context.Context) ([]string, error)
	DropPartition(ctx context.Context, id string) error
}

// Janitor disk üst sınırını uygular. Bugünün (UTC) ve sonraki günlerin
// partition'ları hiçbir koşulda düşürülmez.
type Janitor struct {
	db    DB
	cap   func(ctx context.Context) (uint64, error) // bayt; 0 = hesaplanmadı (atla)
	spool func() int64
	now   func() time.Time
	log   *slog.Logger
	drops atomic.Uint64
	// archiveFailures disk sınırı baskısında arşivlenemeden düşürülen partition sayısıdır.
	archiveFailures atomic.Uint64

	// RawDays retention.raw_days değerini verir (nil = saklama geçişi yok).
	// N > 0 iken today−N gününden eski logs partition'ları düşürülür; TTL
	// (materialize_ttl_after_modify = 0) mevcut parçalara uygulanmadığı için
	// var olan veriyi bu geçiş temizler.
	RawDays func(ctx context.Context) (int64, error)

	// Archiver nil ise arşivleme yoktur. ArchiveOn retention.archive'i,
	// ArchiveDays retention.archive_days'i (0 = sonsuz) verir; ArchiveOn nil = kapalı.
	Archiver    Archiver
	ArchiveOn   func(ctx context.Context) (bool, error)
	ArchiveDays func(ctx context.Context) (int64, error)
	// PruneNotify arşivler silinmiş işaretlendikten sonra, geçiş başına en çok bir kez çağrılır
	// (host ajanına archive-prune işi verir). nil ise çağrılmaz; hata yalnız loglanır.
	PruneNotify func(ctx context.Context) error
	// Pinned geri yüklenip sabitlenmiş partition'ları (id -> keep_until) verir.
	Pinned func(ctx context.Context) (map[string]time.Time, error)
}

// NewJanitor bir janitor oluşturur. spool nil olabilir.
func NewJanitor(db DB, capFn func(ctx context.Context) (uint64, error), spool func() int64, log *slog.Logger) *Janitor {
	if log == nil {
		log = slog.Default()
	}
	if spool == nil {
		spool = func() int64 { return 0 }
	}
	return &Janitor{db: db, cap: capFn, spool: spool, now: time.Now, log: log}
}

// ArchiveFailures disk sınırı yüzünden arşivsiz düşürülen partition sayısıdır (archive_failures).
func (j *Janitor) ArchiveFailures() uint64 { return j.archiveFailures.Load() }

// Drops şimdiye dek düşürülen partition sayısıdır (janitor_drops).
func (j *Janitor) Drops() uint64 { return j.drops.Load() }

// Run ctx iptal edilene dek hemen ve her Interval'de bir RunOnce çalıştırır.
func (j *Janitor) Run(ctx context.Context) {
	t := time.NewTicker(Interval)
	defer t.Stop()
	for {
		rctx, cancel := context.WithTimeout(ctx, runTimeout)
		if _, err := j.RunOnce(rctx); err != nil && ctx.Err() == nil {
			j.log.Warn("janitor turu başarısız, sonraki turda yeniden denenecek", "err", err)
		}
		cancel()
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// RunOnce önce saklama geçişini (RawDays), sonra sınır geçişini çalıştırır ve
// düşürülen partition'ları döner. Saklama geçişinin hatası sınır geçişini durdurmaz.
func (j *Janitor) RunOnce(ctx context.Context) ([]string, error) {
	var errs []error
	dropped, err := j.retentionPass(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	more, err := j.capPass(ctx)
	if err != nil {
		errs = append(errs, err)
	}
	if err := j.prunePass(ctx); err != nil {
		errs = append(errs, err)
	}
	return append(dropped, more...), errors.Join(errs...)
}

// retentionPass today−N gününden eski partition'ları düşürür. Eşik bugünden
// küçük olduğu için bugünün ve sonraki günlerin partition'ları düşmez.
func (j *Janitor) retentionPass(ctx context.Context) ([]string, error) {
	if j.RawDays == nil {
		return nil, nil
	}
	n, err := j.RawDays(ctx)
	if err != nil {
		return nil, fmt.Errorf("saklama süresi okunamadı: %w", err)
	}
	if n <= 0 {
		return nil, nil
	}
	now := j.now().UTC()
	today := now.Format("20060102")
	cutoff := now.AddDate(0, 0, -int(n)).Format("20060102")
	parts, err := j.db.Partitions(ctx)
	if err != nil {
		return nil, err
	}
	var dropped []string
	for _, id := range parts {
		if id >= cutoff || id >= today {
			break // artan sıralı
		}
		skip, err := j.prepare(ctx, id, true)
		if err != nil {
			return dropped, err
		}
		if skip {
			continue
		}
		if err := j.drop(ctx, id); err != nil {
			return dropped, err
		}
		dropped = append(dropped, id)
		j.log.Warn("saklama süresi doldu, günlük partition silindi",
			"reason", "saklama süresi", "partition", id, "raw_days", n, "janitor_drops", j.drops.Load())
	}
	return dropped, nil
}

func (j *Janitor) drop(ctx context.Context, id string) error {
	if err := j.db.DropPartition(ctx, id); err != nil {
		return fmt.Errorf("partition %s düşürülemedi (çok büyük partition için ClickHouse max_partition_size_to_drop sınırı olabilir): %w", id, err)
	}
	j.drops.Add(1)
	return nil
}

// capPass kullanım sınırın altına inene ya da bugünden eski partition
// kalmayana dek en eski partition'ı düşürür.
func (j *Janitor) capPass(ctx context.Context) ([]string, error) {
	limit, err := j.cap(ctx)
	if err != nil {
		return nil, fmt.Errorf("disk sınırı okunamadı: %w", err)
	}
	if limit == 0 {
		return nil, nil
	}
	today := j.now().UTC().Format("20060102")
	var dropped []string
	skipped := map[string]bool{}
	for {
		used, err := j.db.UsedBytes(ctx)
		if err != nil {
			return dropped, err
		}
		total := used + uint64(max(j.spool(), 0))
		if total <= limit {
			return dropped, nil
		}
		parts, err := j.db.Partitions(ctx)
		if err != nil {
			return dropped, err
		}
		if len(parts) == 0 || parts[0] >= today {
			j.log.Warn("disk sınırı aşıldı ama bugünden eski veri yok; bugünün verisi silinmez",
				"used", total, "cap", limit, "today", today)
			return dropped, nil
		}
		// En eski, bugünden eski ve sabitlenmemiş (ya da sabiti dolmuş) partition.
		id, found := "", false
		for _, p := range parts {
			if p >= today {
				break
			}
			if skipped[p] {
				continue
			}
			skip, err := j.prepare(ctx, p, false)
			if err != nil {
				return dropped, err
			}
			if skip {
				skipped[p] = true
				continue
			}
			id, found = p, true
			break
		}
		if !found {
			j.log.Warn("disk sınırı aşıldı ama düşürülebilir partition yok (kalanlar bugünün verisi ya da geri yüklenip sabitlenmiş)",
				"used", total, "cap", limit)
			return dropped, nil
		}
		if len(dropped) > 0 && dropped[len(dropped)-1] == id {
			// Düşürülen partition hâlâ listede: döngüye girmemek için dur.
			return dropped, fmt.Errorf("partition %s düşürüldükten sonra hâlâ görünüyor", id)
		}
		if err := j.drop(ctx, id); err != nil {
			return dropped, err
		}
		dropped = append(dropped, id)
		j.log.Warn("disk sınırı aşıldı, en eski günlük partition silindi",
			"reason", "disk sınırı", "partition", id, "used", total, "cap", limit, "janitor_drops", j.drops.Load())
	}
}

// prepare bir partition'ı düşürmeden önce çalışır. skip true ise partition düşürülmez.
// Sabitlenmiş ve keep_until'i gelmemişse atlanır; sabiti dolmuşsa arşiv zaten var
// olduğundan arşivlenmeden düşer. Aksi halde arşivleme açıksa arşivlenir: saklama
// geçişinde (strict) hata düşürmeyi engeller ve döner; disk sınırında (güvenlik
// supabı) hata ERROR olarak loglanır, sayılır ve düşürme sürer.
func (j *Janitor) prepare(ctx context.Context, id string, strict bool) (skip bool, err error) {
	if j.Pinned != nil {
		pins, perr := j.Pinned(ctx)
		if perr != nil {
			if strict {
				return false, fmt.Errorf("pinned partitions could not be read: %w", perr)
			}
			j.log.Error("pinned partitions could not be read; continuing under disk cap pressure", "err", perr)
		} else if until, ok := pins[id]; ok {
			if j.now().Before(until) {
				return true, nil
			}
			return false, nil // sabit doldu; arşiv zaten var
		}
	}
	if j.Archiver == nil || j.ArchiveOn == nil {
		return false, nil
	}
	on, oerr := j.ArchiveOn(ctx)
	if oerr != nil {
		if strict {
			return false, fmt.Errorf("retention.archive could not be read: %w", oerr)
		}
		on = true // güvenli taraf: arşivlemeyi dene
	}
	if !on {
		return false, nil
	}
	if aerr := j.Archiver.Archive(ctx, id); aerr != nil {
		if strict {
			return false, fmt.Errorf("partition %s could not be archived; not dropped: %w", id, aerr)
		}
		j.archiveFailures.Add(1)
		j.log.Error("archive failed; dropping partition anyway because of disk cap pressure",
			"partition", id, "err", aerr, "archive_failures", j.archiveFailures.Load())
	}
	return false, nil
}

// prunePass retention.archive_days'ten eski arşivleri siler (sabitlenmişler atlanır).
// Arşivler silinmiş işaretlenir (dosyaları host ajanı kaldırır); bir şey işaretlendiyse
// PruneNotify geçiş sonunda bir kez çağrılır.
func (j *Janitor) prunePass(ctx context.Context) error {
	if j.Archiver == nil || j.ArchiveDays == nil {
		return nil
	}
	n, err := j.ArchiveDays(ctx)
	if err != nil {
		return fmt.Errorf("retention.archive_days could not be read: %w", err)
	}
	if n <= 0 {
		return nil
	}
	list, err := j.Archiver.List(ctx)
	if err != nil {
		return err
	}
	cutoff := j.now().UTC().AddDate(0, 0, -int(n)).Format("20060102")
	marked := 0
	defer func() {
		if marked == 0 || j.PruneNotify == nil {
			return
		}
		if nerr := j.PruneNotify(ctx); nerr != nil {
			j.log.Warn("archive-prune job could not be requested; files are removed on the next prune run", "err", nerr)
		}
	}()
	for i := len(list) - 1; i >= 0; i-- { // en eskiden başla
		a := list[i]
		if a.ID >= cutoff || a.Restored {
			continue
		}
		switch err := j.Archiver.Delete(ctx, a.ID); {
		case err == nil:
			marked++
			j.log.Warn("archive expired and marked deleted", "partition", a.ID, "archive_days", n)
		case errors.Is(err, ErrPinned), errors.Is(err, ErrNotFound):
		default:
			return fmt.Errorf("archive %s could not be deleted: %w", a.ID, err)
		}
	}
	return nil
}

// CHStore DB'nin ClickHouse uygulamasıdır (bağlantının veritabanı üzerinde).
type CHStore struct{ conn driver.Conn }

func NewCHStore(conn driver.Conn) *CHStore { return &CHStore{conn: conn} }

func (s *CHStore) UsedBytes(ctx context.Context) (uint64, error) {
	var b uint64
	err := s.conn.QueryRow(ctx, "SELECT sum(bytes_on_disk) FROM system.parts WHERE active AND database = currentDatabase()").Scan(&b)
	return b, err
}

func (s *CHStore) Partitions(ctx context.Context) ([]string, error) {
	rows, err := s.conn.Query(ctx, "SELECT DISTINCT partition_id FROM system.parts WHERE active AND database = currentDatabase() AND table = 'logs' ORDER BY partition_id")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var p string
		if err := rows.Scan(&p); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func (s *CHStore) DropPartition(ctx context.Context, id string) error {
	if len(id) != 8 {
		return fmt.Errorf("beklenmeyen partition kimliği: %q", id)
	}
	for _, c := range id {
		if c < '0' || c > '9' {
			return fmt.Errorf("beklenmeyen partition kimliği: %q", id)
		}
	}
	return s.conn.Exec(ctx, "ALTER TABLE logs DROP PARTITION ID '"+id+"'")
}

// SettingsCap retention.disk_cap_gb ayarını bayt olarak okuyan işlevi döner.
func SettingsCap(l interface {
	Load(ctx context.Context) (settings.Values, error)
}) func(ctx context.Context) (uint64, error) {
	return func(ctx context.Context) (uint64, error) {
		v, err := l.Load(ctx)
		if err != nil {
			return 0, err
		}
		g, _ := v["retention.disk_cap_gb"].(int64)
		if g <= 0 {
			return 0, nil
		}
		return uint64(g) * 1_000_000_000, nil
	}
}

// SettingsRawDays retention.raw_days ayarını okuyan işlevi döner.
func SettingsRawDays(l interface {
	Load(ctx context.Context) (settings.Values, error)
}) func(ctx context.Context) (int64, error) {
	return func(ctx context.Context) (int64, error) {
		v, err := l.Load(ctx)
		if err != nil {
			return 0, err
		}
		n, _ := v["retention.raw_days"].(int64)
		return n, nil
	}
}

// SettingsArchive retention.archive ayarını okuyan işlevi döner.
func SettingsArchive(l interface {
	Load(ctx context.Context) (settings.Values, error)
}) func(ctx context.Context) (bool, error) {
	return func(ctx context.Context) (bool, error) {
		v, err := l.Load(ctx)
		if err != nil {
			return false, err
		}
		b, ok := v["retention.archive"].(bool)
		return b || !ok, nil // tanımsızsa varsayılan: açık
	}
}

// SettingsArchiveDays retention.archive_days ayarını okuyan işlevi döner.
func SettingsArchiveDays(l interface {
	Load(ctx context.Context) (settings.Values, error)
}) func(ctx context.Context) (int64, error) {
	return func(ctx context.Context) (int64, error) {
		v, err := l.Load(ctx)
		if err != nil {
			return 0, err
		}
		n, _ := v["retention.archive_days"].(int64)
		return n, nil
	}
}
