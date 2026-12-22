package store

import (
	"context"
	"encoding/json"
	"fmt"
	"time"
)

// TableSize bir tablonun aktif part'larının toplam boyutudur.
type TableSize struct {
	Name                                   string
	Rows, Compressed, Uncompressed, OnDisk uint64
}

// Counters collector_stats delta sayaçlarının pencere toplamıdır.
type Counters struct {
	Received, Parsed, ParseErrors, Truncated, Written, Spooled, SpoolReplayed, Dropped, UDPKernelDrops, ArchiveFailures uint64
	Filtered, Rejected                                                                                                  uint64
}

// SystemInfo disk, tablo boyutları, büyüme tahmini ve collector sağlığıdır.
type SystemInfo struct {
	DiskTotal, DiskFree uint64
	DiskCap             uint64 // bayt; 0 = ayar yok / hesaplanmadı
	Tables              []TableSize
	Ratio               float64
	OldestLog           time.Time
	DailyGrowth         uint64
	DaysLeft            float64 // DailyGrowth == 0 ise -1
	CollectorLast       time.Time
	CollectorAlive      bool
	Last1h, Last24h     Counters
}

// collectorAliveWindow son sayaç satırının "canlı" sayılma süresidir.
const collectorAliveWindow = 60 * time.Second

// ComputeDaysLeft kalan gün tahminidir: min(cap-used, free)/growth. cap == 0 ise
// yalnız boş disk kullanılır; growth == 0 ise -1 döner.
func ComputeDaysLeft(capBytes, used, free, growth uint64) float64 {
	if growth == 0 {
		return -1
	}
	room := free
	if capBytes > 0 {
		var left uint64
		if capBytes > used {
			left = capBytes - used
		}
		room = min(left, free)
	}
	return float64(room) / float64(growth)
}

// DiskTotal varsayılan diskin toplam baytıdır (System ile aynı kaynak).
func (r *Reader) DiskTotal(ctx context.Context) (uint64, error) {
	var total, free uint64
	if err := r.conn.QueryRow(ctx, "SELECT total_space, free_space FROM system.disks WHERE name = 'default'").
		Scan(&total, &free); err != nil {
		return 0, fmt.Errorf("disk bilgisi: %w", err)
	}
	return total, nil
}

// diskCap retention.disk_cap_gb ayarını bayta çevirir; yok ya da geçersizse 0.
func (r *Reader) diskCap(ctx context.Context) (uint64, error) {
	var vals []string
	rows, err := r.conn.Query(ctx, "SELECT value FROM settings FINAL WHERE key = 'retention.disk_cap_gb'")
	if err != nil {
		return 0, fmt.Errorf("disk sınırı: %w", err)
	}
	for rows.Next() {
		var v string
		if err := rows.Scan(&v); err != nil {
			_ = rows.Close()
			return 0, fmt.Errorf("disk sınırı tarama: %w", err)
		}
		vals = append(vals, v)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return 0, fmt.Errorf("disk sınırı: %w", err)
	}
	var gb int64
	if len(vals) == 0 || json.Unmarshal([]byte(vals[0]), &gb) != nil || gb <= 0 {
		return 0, nil
	}
	return uint64(gb) * 1_000_000_000, nil
}

// System sistem durumunu okur. Tüm pencereler now'a göredir.
func (r *Reader) System(ctx context.Context, now time.Time) (SystemInfo, error) {
	var si SystemInfo
	var err error
	now = now.UTC()

	if err := r.conn.QueryRow(ctx, "SELECT total_space, free_space FROM system.disks WHERE name = 'default'").
		Scan(&si.DiskTotal, &si.DiskFree); err != nil {
		return si, fmt.Errorf("disk bilgisi: %w", err)
	}

	if si.DiskCap, err = r.diskCap(ctx); err != nil {
		return si, err
	}

	rows, err := r.conn.Query(ctx, `SELECT table, sum(rows), sum(data_compressed_bytes), sum(data_uncompressed_bytes), sum(bytes_on_disk) AS od
FROM system.parts WHERE active AND database = currentDatabase()
GROUP BY table ORDER BY od DESC, table`)
	if err != nil {
		return si, fmt.Errorf("tablo boyutları: %w", err)
	}
	for rows.Next() {
		var ts TableSize
		if err := rows.Scan(&ts.Name, &ts.Rows, &ts.Compressed, &ts.Uncompressed, &ts.OnDisk); err != nil {
			_ = rows.Close()
			return si, fmt.Errorf("tablo boyutları tarama: %w", err)
		}
		if ts.Name == "logs" && ts.Compressed > 0 {
			si.Ratio = float64(ts.Uncompressed) / float64(ts.Compressed)
		}
		si.Tables = append(si.Tables, ts)
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return si, fmt.Errorf("tablo boyutları: %w", err)
	}

	var oldest *time.Time
	if err := r.conn.QueryRow(ctx, "SELECT minOrNull(ts) FROM logs").Scan(&oldest); err != nil {
		return si, fmt.Errorf("en eski log: %w", err)
	}
	if oldest != nil {
		si.OldestLog = oldest.UTC()
	}

	// Son 7 tam gün (bugün hariç), UTC gün sınırları Go'da; partition = toYYYYMMDD(ts).
	today := now.Truncate(24 * time.Hour)
	from := today.AddDate(0, 0, -7).Format("20060102")
	to := today.Format("20060102")
	if err := r.conn.QueryRow(ctx, `SELECT toUInt64(ifNotFinite(avg(b), 0)) FROM (
SELECT sum(bytes_on_disk) AS b FROM system.parts
WHERE active AND database = currentDatabase() AND table = 'logs' AND partition >= ? AND partition < ?
GROUP BY partition)`, from, to).Scan(&si.DailyGrowth); err != nil {
		return si, fmt.Errorf("günlük büyüme: %w", err)
	}
	si.DaysLeft = -1
	if si.DailyGrowth > 0 {
		var used uint64
		for _, t := range si.Tables {
			used += t.OnDisk
		}
		si.DaysLeft = ComputeDaysLeft(si.DiskCap, used, si.DiskFree, si.DailyGrowth)
	}

	var last *time.Time
	if err := r.conn.QueryRow(ctx, "SELECT maxOrNull(ts) FROM collector_stats").Scan(&last); err != nil {
		return si, fmt.Errorf("collector son satır: %w", err)
	}
	if last != nil {
		si.CollectorLast = last.UTC()
		si.CollectorAlive = now.Sub(si.CollectorLast) < collectorAliveWindow
	}
	if si.Last1h, err = r.counters(ctx, now.Add(-time.Hour)); err != nil {
		return si, err
	}
	if si.Last24h, err = r.counters(ctx, now.Add(-24*time.Hour)); err != nil {
		return si, err
	}
	return si, nil
}

// counters since'den (hariç) sonraki collector_stats delta toplamlarını verir.
func (r *Reader) counters(ctx context.Context, since time.Time) (Counters, error) {
	var c Counters
	err := r.conn.QueryRow(ctx, `SELECT sum(received), sum(parsed), sum(parse_errors), sum(truncated), sum(written),
sum(spooled), sum(spool_replayed), sum(dropped), sum(udp_kernel_drops), sum(filtered), sum(rejected), sum(archive_failures)
FROM collector_stats WHERE ts > fromUnixTimestamp64Milli(?, 'UTC')`, since.UnixMilli()).
		Scan(&c.Received, &c.Parsed, &c.ParseErrors, &c.Truncated, &c.Written,
			&c.Spooled, &c.SpoolReplayed, &c.Dropped, &c.UDPKernelDrops, &c.Filtered, &c.Rejected, &c.ArchiveFailures)
	if err != nil {
		return c, fmt.Errorf("collector sayaçları: %w", err)
	}
	return c, nil
}

// ThreatCount since'den (dahil) bu yana saldırı (attackCond) sayısıdır.
func (r *Reader) ThreatCount(ctx context.Context, since time.Time) (uint64, error) {
	var n uint64
	if err := r.conn.QueryRow(ctx, "SELECT count() FROM logs WHERE "+attackCond+" AND ts >= fromUnixTimestamp64Milli(?, 'UTC')",
		since.UnixMilli()).Scan(&n); err != nil {
		return 0, fmt.Errorf("threat count: %w", err)
	}
	return n, nil
}
