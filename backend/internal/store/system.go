package store

import (
	"context"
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
	Received, Parsed, ParseErrors, Truncated, Written, Spooled, SpoolReplayed, Dropped, UDPKernelDrops uint64
}

// SystemInfo disk, tablo boyutları, büyüme tahmini ve collector sağlığıdır.
type SystemInfo struct {
	DiskTotal, DiskFree uint64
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

// System sistem durumunu okur. Tüm pencereler now'a göredir.
func (r *Reader) System(ctx context.Context, now time.Time) (SystemInfo, error) {
	var si SystemInfo
	now = now.UTC()

	if err := r.conn.QueryRow(ctx, "SELECT total_space, free_space FROM system.disks WHERE name = 'default'").
		Scan(&si.DiskTotal, &si.DiskFree); err != nil {
		return si, fmt.Errorf("disk bilgisi: %w", err)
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
		si.DaysLeft = float64(si.DiskFree) / float64(si.DailyGrowth)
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
sum(spooled), sum(spool_replayed), sum(dropped), sum(udp_kernel_drops)
FROM collector_stats WHERE ts > fromUnixTimestamp64Milli(?, 'UTC')`, since.UnixMilli()).
		Scan(&c.Received, &c.Parsed, &c.ParseErrors, &c.Truncated, &c.Written,
			&c.Spooled, &c.SpoolReplayed, &c.Dropped, &c.UDPKernelDrops)
	if err != nil {
		return c, fmt.Errorf("collector sayaçları: %w", err)
	}
	return c, nil
}
