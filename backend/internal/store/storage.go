package store

import (
	"context"
	"fmt"
	"strings"
	"time"
)

// StorageRaw ham depolama ölçümleridir; türetilmiş alanlar (oran, tahmin) API katmanında hesaplanır.
type StorageRaw struct {
	// Grup başına diskteki bayt (bytes_on_disk, etkin part'lar).
	Logs, Rollups, Geo, Other, System uint64
	// Archive: silinmemiş arşiv kayıtlarının bayt toplamı; ArchiveCount bayt > 0 olanların sayısıdır
	// (her arşiv bir gündür).
	Archive, ArchiveCount uint64

	LogsRows, LogsCompressed, LogsUncompressed uint64
	Oldest, Newest                             time.Time // sıfır = veri yok

	// Son tam günler penceresi: WindowDays gün (0..7), logs part'larının satır ve bayt toplamı.
	WindowDays                   int
	WindowRows, WindowBytes      uint64
	DiskFree, DiskTotal, DiskCap uint64
	// ArchiveFailures24h son 24 saatteki collector_stats.archive_failures toplamıdır.
	ArchiveFailures24h uint64
}

// isRollup tablo adının rollup ( _1m, _1h, _1d ) olup olmadığını söyler.
func isRollup(name string) bool {
	return strings.HasSuffix(name, "_1m") || strings.HasSuffix(name, "_1h") || strings.HasSuffix(name, "_1d")
}

const storageWindowDays = 7

// windowDays pencere gün sayısıdır: son 7 tam gün; en eski verinin bulunduğu gün kısmi olduğundan
// sayılmaz. Veri yoksa ya da bugünden başlıyorsa 0.
func windowDays(now, oldest time.Time) int {
	today := now.UTC().Truncate(24 * time.Hour)
	if oldest.IsZero() {
		return 0
	}
	start := today.AddDate(0, 0, -storageWindowDays)
	if od := oldest.UTC().Truncate(24 * time.Hour); od.After(start.Add(-time.Nanosecond)) {
		start = od.AddDate(0, 0, 1)
	}
	if !start.Before(today) {
		return 0
	}
	return int(today.Sub(start) / (24 * time.Hour))
}

// Storage depolama ölçümlerini okur. Tüm pencereler now'a göredir.
func (r *Reader) Storage(ctx context.Context, now time.Time) (StorageRaw, error) {
	var s StorageRaw
	now = now.UTC()

	cur := ""
	if err := r.conn.QueryRow(ctx, "SELECT currentDatabase()").Scan(&cur); err != nil {
		return s, fmt.Errorf("storage database: %w", err)
	}
	rows, err := r.conn.Query(ctx, `SELECT database, table, sum(bytes_on_disk), sum(rows), sum(data_compressed_bytes), sum(data_uncompressed_bytes)
FROM system.parts WHERE active AND (database = currentDatabase() OR database = 'system') GROUP BY database, table`)
	if err != nil {
		return s, fmt.Errorf("storage groups: %w", err)
	}
	for rows.Next() {
		var db, table string
		var bytes, nrows, comp, uncomp uint64
		if err := rows.Scan(&db, &table, &bytes, &nrows, &comp, &uncomp); err != nil {
			_ = rows.Close()
			return s, fmt.Errorf("storage groups scan: %w", err)
		}
		switch {
		case db == "system" && cur != "system":
			s.System += bytes
		case table == "logs":
			s.Logs += bytes
			s.LogsRows, s.LogsCompressed, s.LogsUncompressed = nrows, comp, uncomp
		case isRollup(table):
			s.Rollups += bytes
		case strings.HasPrefix(table, "geo_"):
			s.Geo += bytes
		default:
			s.Other += bytes
		}
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil {
		return s, fmt.Errorf("storage groups: %w", err)
	}

	if err := r.conn.QueryRow(ctx, "SELECT total_space, free_space FROM system.disks WHERE name = 'default'").
		Scan(&s.DiskTotal, &s.DiskFree); err != nil {
		return s, fmt.Errorf("disk info: %w", err)
	}
	if s.DiskCap, err = r.diskCap(ctx); err != nil {
		return s, err
	}

	if err := r.conn.QueryRow(ctx, "SELECT toUInt64(ifNotFinite(sum(bytes), 0)), count() FROM archives FINAL WHERE deleted = 0 AND bytes > 0").
		Scan(&s.Archive, &s.ArchiveCount); err != nil {
		return s, fmt.Errorf("archive bytes: %w", err)
	}

	var oldest, newest *time.Time
	if err := r.conn.QueryRow(ctx, "SELECT minOrNull(ts), maxOrNull(ts) FROM logs").Scan(&oldest, &newest); err != nil {
		return s, fmt.Errorf("log range: %w", err)
	}
	if oldest != nil {
		s.Oldest = oldest.UTC()
	}
	if newest != nil {
		s.Newest = newest.UTC()
	}

	if err := r.conn.QueryRow(ctx, "SELECT sum(archive_failures) FROM collector_stats WHERE ts > fromUnixTimestamp64Milli(?, 'UTC')",
		now.Add(-24*time.Hour).UnixMilli()).Scan(&s.ArchiveFailures24h); err != nil {
		return s, fmt.Errorf("archive failures: %w", err)
	}

	s.WindowDays = windowDays(now, s.Oldest)
	if s.WindowDays > 0 {
		today := now.Truncate(24 * time.Hour)
		from := today.AddDate(0, 0, -s.WindowDays).Format("20060102")
		to := today.Format("20060102")
		if err := r.conn.QueryRow(ctx, `SELECT sum(rows), sum(bytes_on_disk) FROM system.parts
WHERE active AND database = currentDatabase() AND table = 'logs' AND partition >= ? AND partition < ?`, from, to).
			Scan(&s.WindowRows, &s.WindowBytes); err != nil {
			return s, fmt.Errorf("storage window: %w", err)
		}
	}
	return s, nil
}
