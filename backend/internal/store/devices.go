package store

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/model"
)

// DeviceRow cihaz listesi satırıdır.
type DeviceRow struct {
	Devid, Devname, SourceIP, Transport string
	// Vendor fortinet | paloalto; hiç log göndermemiş kayıtta boştur.
	Vendor              string
	FirstSeen, LastSeen time.Time
	Logs24h, Bytes24h   uint64
	EPS1h               float64
	// Note, Status (active|blocked), Origin (auto|manual) device_meta'dan gelir;
	// KeyType "devid" veya "ip" ("ip:" önekli kayıt).
	Note, Status, Origin, KeyType string

	named bool // ad panelden verilmiş
}

// Devices cihazları LastSeen azalan sırada listeler. Son 24 sa log/bayt
// toplamı events_1h'den, son 60 dk hızı events_1m'den gelir; now argümandan
// bağlanır (ClickHouse saatinden bağımsız). Log göndermeyen cihaz 0 alır.
func (r *Reader) Devices(ctx context.Context, now time.Time) ([]DeviceRow, error) {
	// devices ile device_meta devid'de FULL OUTER JOIN edilir: yalnız meta'daki (elle
	// eklenmiş, henüz görülmemiş) kayıt sıfır istatistikle listelenir; boş olmayan
	// meta devname'i collector'ınkini ezer. join_use_nulls=0: eksik taraf varsayılan
	// değer verir, varlık devid != '' ile anlaşılır. Mezar taşlı (silinmiş) meta: yalnız
	// first_seen'i mezar taşından yeni devices satırı (auto yeniden kaydolma) listelenir
	// ve meta alanları yok sayılır.
	const sql = `SELECT b.devid, b.devname, b.source_ip, b.transport, b.first_seen, b.last_seen,
  ifNull(h.logs, 0), ifNull(h.bytes, 0), ifNull(m.cnt, 0), b.note, b.status, b.origin, b.vendor, b.named
FROM (
  SELECT if(d.devid != '', d.devid, mt.devid) AS devid,
         if(mt.devname != '' AND mt.deleted = 0, mt.devname, d.devname) AS devname,
         if(d.devid != '', d.source_ip, mt.source_ip) AS source_ip,
         d.transport AS transport, toString(d.vendor) AS vendor, d.first_seen AS first_seen, d.last_seen AS last_seen,
         if(mt.deleted = 0, mt.note, '') AS note,
         if(mt.devid != '' AND mt.deleted = 0, toString(mt.status), 'active') AS status,
         if(mt.devid != '' AND mt.deleted = 0, toString(mt.origin), 'auto') AS origin,
         mt.devname != '' AND mt.deleted = 0 AS named
  FROM (SELECT devid, devname, source_ip, transport, vendor, first_seen, last_seen FROM devices FINAL) AS d
  FULL OUTER JOIN (SELECT devid, source_ip, devname, note, status, origin, deleted, updated_at FROM device_meta FINAL) AS mt ON d.devid = mt.devid
  WHERE mt.deleted = 0 OR (d.devid != '' AND d.first_seen > mt.updated_at)
) AS b
LEFT JOIN (SELECT devid, sum(cnt) AS logs, sumIf(sent_bytes + rcvd_bytes, type = 'traffic') AS bytes
           FROM events_1h WHERE hour >= toDateTime(?, 'UTC') GROUP BY devid) AS h ON b.devid = h.devid
LEFT JOIN (SELECT devid, sum(cnt) AS cnt
           FROM events_1m WHERE minute >= toDateTime(?, 'UTC') GROUP BY devid) AS m ON b.devid = m.devid
ORDER BY b.last_seen DESC, b.devid`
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
		if err := rows.Scan(&d.Devid, &d.Devname, &ip, &d.Transport, &d.FirstSeen, &d.LastSeen, &d.Logs24h, &d.Bytes24h, &cnt1m, &d.Note, &d.Status, &d.Origin, &d.Vendor, &d.named); err != nil {
			return nil, fmt.Errorf("cihaz tarama: %w", err)
		}
		d.SourceIP = ipString(ip)
		d.KeyType = "devid"
		if strings.HasPrefix(d.Devid, "ip:") {
			d.KeyType = "ip"
		}
		d.EPS1h = float64(cnt1m) / 3600
		out = append(out, d)
	}
	return mergeIPRows(dropCutSerials(out)), rows.Err()
}

// serialLen FortiGate seri numarasının uzunluğudur.
const serialLen = 16

// dropCutSerials yarım satırdan kaydolmuş cihazları düşürür: seri numarası, aynı adresten gönderen gerçek
// bir cihazın numarasının başıdır. Ayrıştırıcı artık böyle kayıt üretmez; eskiden kalanlar hep "sessiz" görünürdü.
func dropCutSerials(rows []DeviceRow) []DeviceRow {
	return slices.DeleteFunc(slices.Clone(rows), func(d DeviceRow) bool {
		return d.Vendor == model.VendorFortinet && d.Origin == "auto" && d.Status == "active" && len(d.Devid) < serialLen &&
			slices.ContainsFunc(rows, func(o DeviceRow) bool {
				return len(o.Devid) == serialLen && o.SourceIP == d.SourceIP && strings.HasPrefix(o.Devid, d.Devid)
			})
	})
}

// mergeIPRows IP ile eklenmiş etkin kaydı, aynı adresten log gönderen cihaz varken listeden
// düşürür: ikisi aynı cihazdır, IP satırı hep "sessiz" görünürdü. Verilen ad ve not cihaza geçer.
// Cihaz silinirse IP kaydı yeniden listelenir.
func mergeIPRows(rows []DeviceRow) []DeviceRow {
	seen := map[string]int{}
	for i, d := range rows {
		if _, ok := seen[d.SourceIP]; !ok && d.KeyType == "devid" && d.LastSeen.Unix() > 0 && d.SourceIP != "" {
			seen[d.SourceIP] = i // satırlar son görülmeye göre sıralı: en yenisi
		}
	}
	out := make([]DeviceRow, 0, len(rows))
	drop := map[int]bool{}
	for i, d := range rows {
		rec, isIP := model.IPRecord(d.Devid)
		if j, ok := seen[rec.String()]; ok && isIP && d.Status == "active" {
			drop[i] = true
			if d.named && !rows[j].named {
				rows[j].Devname, rows[j].named = d.Devname, true
			}
			if rows[j].Note == "" {
				rows[j].Note = d.Note
			}
		}
	}
	for i, d := range rows {
		if !drop[i] {
			out = append(out, d)
		}
	}
	return out
}
