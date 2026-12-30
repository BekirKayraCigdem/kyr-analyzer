package store

import (
	"context"
	"errors"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
)

// IPSeen bir IP'nin "bizde" görülme özetidir (ips_1d / ips_1h / logs).
// SentBytes/RcvdBytes IP'nin bakış açısındandır: kaynakken gönderdiği, hedefken aldığı.
type IPSeen struct {
	First, Last                                                 *time.Time
	Count, AsSrc, AsDst, SentBytes, RcvdBytes, Allowed, Blocked uint64
}

// PortCount hedef port sayısıdır.
type PortCount struct {
	Port  uint16
	Count uint64
}

// PeerCount karşı IP sayısıdır.
type PeerCount struct {
	IP    string
	Count uint64
}

// IPInfo IP bilgi kartının sorgu sonucudur. Scope: public | private | reserved.
type IPInfo struct {
	IP         string
	Scope      string
	CC         string
	ASN        uint32
	Org        string
	FGTCountry string
	Seen       IPSeen
	TopPorts   []PortCount
	TopPeers   []PeerCount
	Threats    uint64
}

// TypeCount type/subtype başına log sayısıdır.
type TypeCount struct {
	Type, Subtype string
	Count         uint64
}

// ipCardWindow top port/eş ve FGT ülkesi için adresin son görüldüğü andan geriye bakılan süredir.
// Loglar IP'ye göre sıralı değildir: aralığın tamamı taranır, bu yüzden kısa tutulur.
const ipCardWindow = 24 * time.Hour

// isGeoMissing hata eksik GeoIP sözlüğünden mi kaynaklanıyor (ClickHouse kod 36).
func isGeoMissing(err error) bool {
	var ex *clickhouse.Exception
	if !errors.As(err, &ex) || ex.Code != 36 {
		return false
	}
	return strings.Contains(ex.Message, "Dictionary (`geo_") && strings.Contains(ex.Message, "not found")
}

// scopeOf sözlük yoksa kullanılan yerel sınıflandırmadır.
func scopeOf(a netip.Addr) string {
	a = a.Unmap()
	switch {
	case a.IsPrivate() || a.IsLoopback() || a.IsLinkLocalUnicast():
		return "private"
	case a.IsUnspecified() || a.IsMulticast():
		return "reserved"
	}
	return "public"
}

// IPInfo ip için sözlük, özet tablolar ve görüldüğü son 24 saatin loglarından kartı kurar.
// Sözlükler yoksa yalnızca coğrafi alanlar boş kalır; diğer veriler döner.
func (r *Reader) IPInfo(ctx context.Context, ip netip.Addr, now time.Time) (IPInfo, error) {
	ip = ip.Unmap()
	out := IPInfo{IP: ip.String(), Scope: scopeOf(ip)}
	v6 := toV6(ip).String()

	// CC/ASN/Org: sanal sütun ifadeleri (geo.go) tek satırlık alt sorguya uygulanır.
	geoSQL := "SELECT " + virtualCols["src_cc"].expr + ", " + virtualCols["src_asn"].expr + ", " +
		virtualCols["src_org"].expr + " FROM (SELECT toIPv6(?) AS srcip)"
	var cc, org string
	var asn uint32
	switch err := r.conn.QueryRow(ctx, geoSQL, v6).Scan(&cc, &asn, &org); {
	case err == nil:
		out.CC, out.ASN, out.Org = cc, asn, org
		switch cc {
		case "XL":
			out.Scope = "private"
		case "XR":
			out.Scope = "reserved"
		default:
			out.Scope = "public"
		}
	case isGeoMissing(err):
	default:
		return out, err
	}

	lctx := clickhouse.Context(ctx, clickhouse.WithSettings(clickhouse.Settings{"max_execution_time": 10}))
	if err := r.ipSeen(ctx, lctx, v6, &out.Seen); err != nil {
		return out, err
	}

	if last := out.Seen.Last; last != nil {
		if err := r.ipLogs(lctx, v6, *last, &out); err != nil {
			return out, err
		}
	}
	if err := r.conn.QueryRow(ctx,
		"SELECT sum(cnt) FROM threats_1h WHERE (srcip = toIPv6(?) OR dstip = toIPv6(?)) AND subtype IN "+attackSubtypes, v6, v6).Scan(&out.Threats); err != nil {
		return out, err
	}
	return out, nil
}

// ipSeen özet tablolardan Seen'i doldurur. Bayt yönü IP'nin bakış açısındandır:
// ips_* satırında sent_bytes/rcvd_bytes her iki side için de logun sentdelta/rcvddelta
// toplamıdır (0009: src ve dst MV'leri aynı ifadeyi kullanır; sentdelta = kaynağın
// gönderdiği). IP kaynakken Sent=sent_bytes; hedefken Sent=rcvd_bytes (hedefin
// gönderdiği = logun rcvddelta'sı). lctx, ham logs sorgusu için süre sınırlı bağlamdır.
func (r *Reader) ipSeen(ctx, lctx context.Context, v6 string, s *IPSeen) error {
	rows, err := r.conn.Query(ctx, `SELECT toString(side), action, sum(cnt), sum(sent_bytes), sum(rcvd_bytes), min(day)
FROM ips_1d WHERE ip = toIPv6(?) GROUP BY side, action`, v6)
	if err != nil {
		return err
	}
	defer rows.Close()
	var first time.Time
	found := false
	for rows.Next() {
		var side, action string
		var cnt, sent, rcvd uint64
		var day time.Time
		if err := rows.Scan(&side, &action, &cnt, &sent, &rcvd, &day); err != nil {
			return err
		}
		if !found || day.Before(first) {
			first = day
		}
		found = true
		s.Count += cnt
		if side == "src" {
			s.AsSrc += cnt
			s.SentBytes += sent
			s.RcvdBytes += rcvd
		} else {
			s.AsDst += cnt
			s.SentBytes += rcvd
			s.RcvdBytes += sent
		}
		switch {
		case IsBlocked(action):
			s.Blocked += cnt
		case slices.Contains([]string{"accept", "close", "timeout", "server-rst", "client-rst"}, action):
			s.Allowed += cnt
		}
	}
	if err := rows.Err(); err != nil {
		return err
	}
	if !found {
		return nil
	}
	f := time.Date(first.Year(), first.Month(), first.Day(), 0, 0, 0, 0, time.UTC)
	s.First = &f

	var hour time.Time
	var n uint64
	if err := r.conn.QueryRow(ctx, "SELECT max(hour), count() FROM ips_1h WHERE ip = toIPv6(?)", v6).Scan(&hour, &n); err != nil {
		return err
	}
	if n == 0 {
		return nil
	}
	last := hour.UTC()
	var ts time.Time
	// Yalnızca o saatin içi taranır; zaman aşımında saat değeri kullanılır.
	if err := r.conn.QueryRow(lctx, `SELECT max(ts) FROM logs WHERE ts >= ? AND ts < ? + INTERVAL 1 HOUR
AND (srcip = toIPv6(?) OR dstip = toIPv6(?))`, hour, hour, v6, v6).Scan(&ts); err != nil {
		var ex *clickhouse.Exception
		if !errors.As(err, &ex) || ex.Code != 159 {
			return err
		}
	} else if ts.After(last) {
		last = ts.UTC()
	}
	s.Last = &last
	return nil
}

// ipLogs üç ayrıntıyı aynı anda okur; her biri out'un ayrı alanına yazar.
func (r *Reader) ipLogs(ctx context.Context, v6 string, last time.Time, out *IPInfo) error {
	from, to := last.Add(-ipCardWindow).UnixMilli(), last.Add(time.Hour).UnixMilli()
	parts := []func(context.Context, string, int64, int64, *IPInfo) error{r.ipPorts, r.ipPeers}
	if out.Scope == "public" { // yerel adresin ülkesi yoktur
		parts = append(parts, r.ipCountry)
	}
	errs := make([]error, len(parts))
	var wg sync.WaitGroup
	for i, f := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			errs[i] = f(ctx, v6, from, to, out)
		}()
	}
	wg.Wait()
	return errors.Join(errs...)
}

func (r *Reader) ipPorts(ctx context.Context, v6 string, from, to int64, out *IPInfo) error {
	rows, err := r.conn.Query(ctx, `SELECT dstport, count() AS c FROM logs
WHERE `+tsRange+` AND srcip = toIPv6(?) AND dstport > 0 GROUP BY dstport ORDER BY c DESC, dstport LIMIT 5`, from, to, v6)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var p PortCount
		if err := rows.Scan(&p.Port, &p.Count); err != nil {
			return err
		}
		out.TopPorts = append(out.TopPorts, p)
	}
	return rows.Err()
}

func (r *Reader) ipPeers(ctx context.Context, v6 string, from, to int64, out *IPInfo) error {
	rows, err := r.conn.Query(ctx, `SELECT if(srcip = toIPv6(?), dstip, srcip) AS peer, count() AS c FROM logs
WHERE `+tsRange+` AND type != 'unparsed' AND (srcip = toIPv6(?) OR dstip = toIPv6(?)) AND peer != toIPv6('::') AND peer != toIPv6(?)
GROUP BY peer ORDER BY c DESC, peer LIMIT 5`, v6, from, to, v6, v6, v6)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var a netip.Addr
		var c uint64
		if err := rows.Scan(&a, &c); err != nil {
			return err
		}
		out.TopPeers = append(out.TopPeers, PeerCount{IP: ipString(a), Count: c})
	}
	return rows.Err()
}

func (r *Reader) ipCountry(ctx context.Context, v6 string, from, to int64, out *IPInfo) error {
	var dstC, srcC string
	if err := r.conn.QueryRow(ctx, `SELECT
argMaxIf(dstcountry, ts, dstip = toIPv6(?) AND dstcountry NOT IN ('', 'Reserved')),
argMaxIf(srccountry, ts, srcip = toIPv6(?) AND srccountry NOT IN ('', 'Reserved'))
FROM logs WHERE `+tsRange+` AND (srcip = toIPv6(?) OR dstip = toIPv6(?))`, v6, v6, from, to, v6, v6).Scan(&dstC, &srcC); err != nil {
		return err
	}
	out.FGTCountry = dstC
	if out.FGTCountry == "" {
		out.FGTCountry = srcC
	}
	return nil
}

// TypeCounts son 24 saatin type/subtype başına log sayısıdır; devids boşsa tüm cihazlar.
func (r *Reader) TypeCounts(ctx context.Context, now time.Time, devids []string) ([]TypeCount, error) {
	where, args := "ts >= ?", []any{now.Add(-24 * time.Hour)}
	if len(devids) > 0 {
		where += " AND devid IN ?"
		args = append(args, devids)
	}
	rows, err := r.conn.Query(ctx, "SELECT type, subtype, count() AS c FROM logs WHERE "+where+" GROUP BY type, subtype ORDER BY type, subtype", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []TypeCount{}
	for rows.Next() {
		var t TypeCount
		if err := rows.Scan(&t.Type, &t.Subtype, &t.Count); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
