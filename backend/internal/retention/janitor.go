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

const runTimeout = 2 * time.Minute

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

	// RawDays retention.raw_days değerini verir (nil = saklama geçişi yok).
	// N > 0 iken today−N gününden eski logs partition'ları düşürülür; TTL
	// (materialize_ttl_after_modify = 0) mevcut parçalara uygulanmadığı için
	// var olan veriyi bu geçiş temizler.
	RawDays func(ctx context.Context) (int64, error)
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
		id := parts[0]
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
