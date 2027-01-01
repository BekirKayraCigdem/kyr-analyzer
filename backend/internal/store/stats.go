package store

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// Summary seçili aralığın özet sayaçlarıdır.
type Summary struct {
	Logs, Sessions, SentBytes, RcvdBytes, Blocked, Threats, Attacks uint64
	EPS                                                             float64
}

// countExprs ham tablo (logs) veya rollup için (logs, sessions, sent, rcvd)
// toplama ifadeleridir; Summary, Timeseries ve Top ortak kullanır.
//
// Bayt yalnız trafik kayıtlarından toplanır: VPN tunnel-stats olayları tünel açıldığından beri geçen
// birikimli toplamı, web süzgeci kayıtları ise trafik kaydındaki baytları yeniden bildirir.
func countExprs(table string) string {
	switch table {
	case "logs":
		return "count() AS c_logs, countIf(logid != '0000000020') AS c_sessions, sumIf(sentdelta, type = 'traffic') AS c_sent, sumIf(rcvddelta, type = 'traffic') AS c_rcvd"
	case "events_1m", "events_1h":
		return "sum(cnt) AS c_logs, sum(sessions) AS c_sessions, sumIf(sent_bytes, type = 'traffic') AS c_sent, sumIf(rcvd_bytes, type = 'traffic') AS c_rcvd"
	}
	return "sum(cnt) AS c_logs, sum(sessions) AS c_sessions, sum(sent_bytes) AS c_sent, sum(rcvd_bytes) AS c_rcvd"
}

// condCount cond'u sağlayan satır sayısı ifadesidir (ham: countIf, rollup: sumIf).
func condCount(raw bool, cond string) string {
	if raw {
		return "countIf(" + cond + ")"
	}
	return "sumIf(cnt, " + cond + ")"
}

// eventsTable kaynağa göre olay tablosunun adıdır.
func eventsTable(src query.Source) string {
	switch src {
	case query.Minute:
		return "events_1m"
	case query.Hour:
		return "events_1h"
	}
	return "logs"
}

// aggregates kaynağa göre (logs, sessions, sent, rcvd, blocked, threats, attacks) ifadeleri.
func aggregates(src query.Source) (table, sel string) {
	raw := src == query.Raw
	return eventsTable(src), countExprs(eventsTable(src)) + ",\n" +
		condCount(raw, "action IN "+blockedActions) + ", " + condCount(raw, threatCond) + ", " + condCount(raw, attackCond)
}

// Summary özet sayaçları verilen kaynaktan okur. Rollup kaynakları için
// çağıran Filter'ı query.Snap ile hizalamış olmalıdır.
func (r *Reader) Summary(ctx context.Context, f query.Filter, src query.Source) (Summary, error) {
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return Summary{}, err
	}
	table, sel := aggregates(src)
	var s Summary
	err = r.conn.QueryRow(ctx, "SELECT "+sel+" FROM "+table+" WHERE "+where, args...).
		Scan(&s.Logs, &s.Sessions, &s.SentBytes, &s.RcvdBytes, &s.Blocked, &s.Threats, &s.Attacks)
	if err != nil {
		return Summary{}, fmt.Errorf("özet sorgusu: %w", err)
	}
	if d := f.To.Sub(f.From).Seconds(); d > 0 {
		s.EPS = float64(s.Logs) / d
	}
	return s, nil
}

// SeriesPoint bir zaman kovasının (ve grup anahtarının) sayaçlarıdır.
type SeriesPoint struct {
	T                                    time.Time
	Key                                  string
	Logs, Sessions, SentBytes, RcvdBytes uint64
}

// groupCols izinli group değerleri → kolon adı.
var groupCols = map[string]string{"": "", "action": "action", "type": "type", "devid": "devid", "severity": "severity"}

// rawOnlyGroups rollup tablolarında (events_1m/1h) bulunmayan, yalnız ham logs'ta olan group değerleri.
func rawOnlyGroup(group string) bool { return group == "severity" }

// NeedsRawSeries group değeri ham kaynağı zorunlu kılıyorsa true döner.
func NeedsRawSeries(group string) bool { return rawOnlyGroup(group) }

// Timeseries verisi olan kovaları T artan sırada döndürür.
func (r *Reader) Timeseries(ctx context.Context, f query.Filter, src query.Source, step time.Duration, group string) ([]SeriesPoint, error) {
	gcol, ok := groupCols[group]
	if !ok {
		return nil, &query.Error{Msg: "geçersiz group değeri"}
	}
	if rawOnlyGroup(group) {
		src = query.Raw // severity events_* rollup'larında yok
	}
	secs := int64(step / time.Second)
	if secs < 1 {
		return nil, fmt.Errorf("store: step en az 1 sn olmalı: %s", step)
	}
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return nil, err
	}
	key := "''"
	if gcol != "" {
		key = "toString(" + gcol + ")"
	}
	table, sel := eventsTable(src), countExprs(eventsTable(src))
	sql := "SELECT toStartOfInterval(" + timeCol(src) + ", INTERVAL " + strconv.FormatInt(secs, 10) +
		" SECOND) AS t, " + key + " AS k, " + sel + " FROM " + table + " WHERE " + where + " GROUP BY t, k ORDER BY t, k"
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("seri sorgusu: %w", err)
	}
	defer rows.Close()
	var out []SeriesPoint
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.T, &p.Key, &p.Logs, &p.Sessions, &p.SentBytes, &p.RcvdBytes); err != nil {
			return nil, fmt.Errorf("seri tarama: %w", err)
		}
		p.T = p.T.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// TopRow top-N sonucunun bir satırıdır (tehdit sorgularında yalnız Logs dolu).
type TopRow struct {
	Key                                  string
	Logs, Sessions, SentBytes, RcvdBytes uint64
}

// topDims dim → (rollup tablosu, IP tarafı, IP mi). Ham kaynakta hepsi logs'tur.
// side dolu olan boyutlar IP başına özetlerden (ips_1h / ips_1d) okunur.
var topDims = map[string]struct {
	table, side string
	ip          bool
}{
	"srcip": {"", "src", true}, "dstip": {"", "dst", true},
	"app": {"apps_1h", "", false}, "appcat": {"apps_1h", "", false},
	"srccountry": {"countries_1h", "", false}, "dstcountry": {"countries_1h", "", false},
	"action": {"events_1h", "", false}, "type": {"events_1h", "", false}, "subtype": {"events_1h", "", false},
	"devid": {"events_1h", "", false}, "vd": {"events_1h", "", false},
	"service": {"", "", false}, // özeti yok, yalnız ham loglardan
}

// topMetrics metrik → ORDER BY ifadesi (kolon takma adları).
var topMetrics = map[string]string{"logs": "c_logs", "sessions": "c_sessions", "bytes": "c_sent + c_rcvd"}

const emptyIP = "toIPv6('::')"

// splitEdges hizalanmış aralığı tam kovalara ve istenen aralığın yarım kalan kenarlarına böler.
// Hizalama aralığı bir kova (saat ya da gün) kadar büyütür; o kovadaki tek büyük aktarım bir adresi
// toplam trafiğin üstüne çıkarabilir. Aralık bir tam kovadan kısaysa bölünmez.
func splitEdges(f query.Filter, src query.Source) (query.Filter, []query.Filter) {
	unit, fine := time.Hour, time.Minute
	if src == query.Day {
		unit, fine = 24*time.Hour, time.Hour
	}
	if src == query.Raw || f.Asked == nil {
		return f, nil
	}
	whole := f
	var edges []query.Filter
	if from := f.Asked.From.Truncate(fine); from.After(f.From) {
		e := f
		whole.From = f.From.Add(unit)
		e.From, e.To = from, whole.From
		edges = append(edges, e)
	}
	// Son kova şimdi dolmaktaysa fazlası yoktur.
	if to := f.Asked.To; to.Before(f.To) && time.Since(to) > fine {
		if t := to.Truncate(fine); t.Before(to) {
			to = t.Add(fine)
		}
		if to.Before(f.To) {
			e := f
			whole.To = f.To.Add(-unit)
			e.From, e.To = whole.To, to
			edges = append(edges, e)
		}
	}
	if !whole.From.Before(whole.To) {
		return f, nil
	}
	return whole, edges
}

// Top dim'e göre en yüksek N anahtarı döndürür. Minute, Hour gibi işlenir.
// Day yalnız srcip/dstip için geçerlidir (ips_1d); Filter query.Snap(f, Day)
// ile UTC gün sınırına hizalanmış olmalıdır.
func (r *Reader) Top(ctx context.Context, f query.Filter, src query.Source, dim, metric string, limit int) ([]TopRow, error) {
	d, ok := topDims[dim]
	if !ok {
		return nil, &query.Error{Msg: "geçersiz dim değeri"}
	}
	order, ok := topMetrics[metric]
	if !ok {
		return nil, &query.Error{Msg: "geçersiz metric değeri"}
	}
	// Cihaz tablosu bütün cihazların sayısını tek istekte alır.
	if limit < 1 || (limit > 100 && (dim != "devid" || limit > 1000)) {
		return nil, &query.Error{Msg: "limit 1 ile 100 arasında olmalı"}
	}
	if src == query.Minute {
		src = query.Hour
	}
	table, col, side := "logs", dim, ""
	switch {
	case src == query.Raw:
	case d.side == "" && d.table == "":
		return nil, &query.Error{Msg: "this dimension needs a shorter range or a field filter"}
	case d.side != "":
		table, col, side = "ips_1h", "ip", " AND side = '"+d.side+"'"
		if src == query.Day {
			table = "ips_1d"
		}
	case src == query.Day:
		return nil, fmt.Errorf("store: %s kaynağı %s boyutu için yok", src, dim)
	default:
		table = d.table
	}
	part := func(f query.Filter, src query.Source, table, col, side string) (string, []any, error) {
		where, args, err := buildWhere(f, src, true)
		empty := col + " != ''"
		if d.ip {
			empty = col + " != " + emptyIP
		}
		return "SELECT toString(" + col + ") AS k, " + countExprs(table) + " FROM " + table + " WHERE " + where + side + " AND " + empty + " GROUP BY " + col, args, err
	}
	whole, edges := splitEdges(f, src)
	sql, args, err := part(whole, src, table, col, side)
	if err != nil {
		return nil, err
	}
	if len(edges) > 0 {
		// Yarım kalan kenarlar bir alt kaynaktan: saatin kenarı ham kayıttan, günün kenarı saatlik özetten.
		es, et, ec, sd := query.Raw, "logs", dim, ""
		if src == query.Day {
			es, et, ec, sd = query.Hour, "ips_1h", col, side
		}
		for _, e := range edges {
			s, a, err := part(e, es, et, ec, sd)
			if err != nil {
				return nil, err
			}
			sql, args = sql+" UNION ALL "+s, append(args, a...)
		}
		sql = "SELECT k, sum(c_logs) AS t_logs, sum(c_sessions) AS t_sessions, sum(c_sent) AS t_sent, sum(c_rcvd) AS t_rcvd FROM (" + sql + ") GROUP BY k"
		order = strings.ReplaceAll(order, "c_", "t_")
	}
	return r.topQuery(ctx, sql+" ORDER BY "+order+" DESC, k ASC LIMIT ?", append(args, limit), d.ip, "top sorgusu")
}

// threatDims dim → (rollup kolonu, ham ifade, IP mi).
var threatDims = map[string]struct {
	hourCol, rawExpr string
	ip               bool
}{
	"signature": {"signature", "multiIf(attack != '', attack, virus != '', virus, app != '', app, hostname)", false},
	"srcip":     {"srcip", "srcip", true},
	"dstip":     {"dstip", "dstip", true},
	"severity":  {"severity", "severity", false},
	"subtype":   {"subtype", "subtype", false},
}

// ThreatTop f.Threats türündeki güvenlik kayıtlarını dim'e göre sayar; yalnız Logs dolu.
func (r *Reader) ThreatTop(ctx context.Context, f query.Filter, src query.Source, dim string, limit int) ([]TopRow, error) {
	d, ok := threatDims[dim]
	if !ok {
		return nil, &query.Error{Msg: "geçersiz dim değeri"}
	}
	if limit < 1 || limit > 100 {
		return nil, &query.Error{Msg: "limit 1 ile 100 arasında olmalı"}
	}
	if src == query.Minute {
		src = query.Hour
	}
	kind := threatKind(f.Threats)
	f.Threats = "" // özet tabloda type kolonu yoktur
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return nil, err
	}
	where += " AND " + kind
	table, expr, cnt := "threats_1h", d.hourCol, "sum(cnt)"
	if src == query.Raw {
		table, expr, cnt = "logs", d.rawExpr, "count()"
		where += " AND type = 'utm'"
	}
	empty := expr + " != ''"
	if d.ip {
		empty = expr + " != " + emptyIP
	}
	args = append(args, limit)
	sql := "SELECT toString(" + expr + ") AS k, " + cnt + " AS c, toUInt64(0), toUInt64(0), toUInt64(0)" +
		" FROM " + table + " WHERE " + where + " AND " + empty +
		" GROUP BY k ORDER BY c DESC, k ASC LIMIT ?"
	return r.topQuery(ctx, sql, args, d.ip, "tehdit sorgusu")
}

// topQuery (anahtar, logs, sessions, sent, rcvd) döndüren sorguyu çalıştırır;
// ip ise anahtar API biçimine (düz IPv4) çevrilir.
func (r *Reader) topQuery(ctx context.Context, sql string, args []any, ip bool, what string) ([]TopRow, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []TopRow
	for rows.Next() {
		var t TopRow
		if err := rows.Scan(&t.Key, &t.Logs, &t.Sessions, &t.SentBytes, &t.RcvdBytes); err != nil {
			return nil, fmt.Errorf("%s tarama: %w", what, err)
		}
		if ip {
			if a, err := netip.ParseAddr(t.Key); err == nil {
				t.Key = ipString(a)
			}
		}
		out = append(out, t)
	}
	return out, rows.Err()
}
