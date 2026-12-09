// Package retention disk üst sınırını koruyan janitor'ı içerir: veritabanı ve
// spool toplamı sınırı aşarsa logs'un en eski günlük partition'ını düşürür.
package retention

import (
	"context"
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

// RunOnce kullanım sınırın altına inene ya da bugünden eski partition
// kalmayana dek en eski partition'ı düşürür; düşürülenleri döner.
func (j *Janitor) RunOnce(ctx context.Context) ([]string, error) {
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
		if err := j.db.DropPartition(ctx, id); err != nil {
			return dropped, fmt.Errorf("partition %s düşürülemedi (çok büyük partition için ClickHouse max_partition_size_to_drop sınırı olabilir): %w", id, err)
		}
		dropped = append(dropped, id)
		n := j.drops.Add(1)
		j.log.Warn("disk sınırı aşıldı, en eski günlük partition silindi",
			"partition", id, "used", total, "cap", limit, "janitor_drops", n)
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
