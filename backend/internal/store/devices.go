package store

import (
	"context"
	"fmt"
	"net/netip"
	"time"
)

// DeviceRow cihaz listesi satırıdır.
type DeviceRow struct {
	Devid, Devname, SourceIP, Transport string
	FirstSeen, LastSeen                 time.Time
	Logs24h, Bytes24h                   uint64
	EPS1h                               float64
}

// Devices cihazları LastSeen azalan sırada listeler. Son 24 sa log/bayt
// toplamı events_1h'den, son 60 dk hızı events_1m'den gelir; now argümandan
// bağlanır (ClickHouse saatinden bağımsız). Log göndermeyen cihaz 0 alır.
func (r *Reader) Devices(ctx context.Context, now time.Time) ([]DeviceRow, error) {
	const sql = `SELECT d.devid, d.devname, d.source_ip, d.transport, d.first_seen, d.last_seen,
  ifNull(h.logs, 0), ifNull(h.bytes, 0), ifNull(m.cnt, 0)
FROM devices AS d FINAL
LEFT JOIN (SELECT devid, sum(cnt) AS logs, sum(sent_bytes + rcvd_bytes) AS bytes
           FROM events_1h WHERE hour >= toDateTime(?, 'UTC') GROUP BY devid) AS h ON d.devid = h.devid
LEFT JOIN (SELECT devid, sum(cnt) AS cnt
           FROM events_1m WHERE minute >= toDateTime(?, 'UTC') GROUP BY devid) AS m ON d.devid = m.devid
ORDER BY d.last_seen DESC, d.devid`
	rows, err := r.conn.Query(ctx, sql, now.Add(-24*time.Hour).Unix(), now.Add(-60*time.Minute).Unix())
	if err != nil {
		return nil, fmt.Errorf("cihaz listesi: %w", err)
	}
	defer rows.Close()
	var out []DeviceRow
	for rows.Next() {
		var d DeviceRow
		var ip netip.Addr
		var cnt1m uint64
		if err := rows.Scan(&d.Devid, &d.Devname, &ip, &d.Transport, &d.FirstSeen, &d.LastSeen, &d.Logs24h, &d.Bytes24h, &cnt1m); err != nil {
			return nil, fmt.Errorf("cihaz tarama: %w", err)
		}
		d.SourceIP = ipString(ip)
		d.EPS1h = float64(cnt1m) / 3600
		out = append(out, d)
	}
	return out, rows.Err()
}
