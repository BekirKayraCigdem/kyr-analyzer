package store

import (
	"context"
	"fmt"
	"net/netip"
	"strconv"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// Web kullanımı kaynakları (web_1h.kind).
const (
	WebFilter  = "web"
	WebDNS     = "dns"
	WebApp     = "app"
	WebTraffic = "traffic"
)

// WebQuery web kullanımı sorgusudur; F query.Snap(f, Hour) ile hizalanmış olmalıdır.
// Who (kullanıcı ya da adres), Site ve Cat boşsa süzülmez.
type WebQuery struct {
	F                    query.Filter
	Kind, Who, Site, Cat string
	Blocked              bool // yalnız engellenen kayıtlar
}

// WebRow bir site, kullanıcı ya da kategorinin özetidir.
type WebRow struct {
	Key                          string
	Count, Blocked, Users, Sites uint64
	Sent, Rcvd                   uint64
	Last                         time.Time
	Cat                          string   // en sık kategori
	IPs                          []string // en çok 3 kaynak adres
}

// WebURL tam adres sayacıdır (ham loglardan).
type WebURL struct {
	URL                   string
	Count, Blocked, Users uint64
}

// WebPoint web kullanımının bir zaman kovasıdır.
type WebPoint struct {
	T              time.Time
	Count, Blocked uint64
}

const (
	// IP adresleri alan adı gibi kısaltılmaz ("1.1.1.187" → "1.187" olmasın).
	siteOf  = "if(isIPv4String(%[1]s) OR isIPv6String(%[1]s) OR cutToFirstSignificantSubdomain(%[1]s) = '', %[1]s, cutToFirstSignificantSubdomain(%[1]s))"
	rawUser = "toString(who)" // migration 0026
)

var (
	webWho  = "if(user != '', user, " + ipText("srcip") + ")"
	webSite = fmt.Sprintf(siteOf, "host")
	webDims = map[string]string{"site": webSite, "host": "host", "who": webWho, "cat": "toString(cat)"}
)

func (q WebQuery) where() (string, []any) {
	w := "kind = ? AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < fromUnixTimestamp64Milli(?, 'UTC')"
	args := []any{q.Kind, q.F.From.UnixMilli(), q.F.To.UnixMilli()}
	if len(q.F.Devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, q.F.Devids)
	}
	if len(q.F.VDs) > 0 {
		w, args = w+" AND vd IN (?)", append(args, q.F.VDs)
	}
	if q.Who != "" {
		w, args = w+" AND "+webWho+" = ?", append(args, q.Who)
	}
	if q.Site != "" {
		w, args = w+" AND "+webSite+" = ?", append(args, q.Site)
	}
	if q.Cat != "" {
		w, args = w+" AND cat = ?", append(args, q.Cat)
	}
	if q.Blocked {
		w += " AND action IN " + blockedActions
	}
	return w, args
}

// WebKinds aralıkta hangi kaynaktan kaç kayıt olduğunu verir.
func (r *Reader) WebKinds(ctx context.Context, f query.Filter) (map[string]uint64, error) {
	w, args := WebQuery{F: f}.where()
	rows, err := r.conn.Query(ctx, "SELECT toString(kind), sum(cnt) FROM web_1h WHERE kind != ? AND "+w[len("kind = ? AND "):]+" GROUP BY kind", args...)
	if err != nil {
		return nil, fmt.Errorf("web kaynakları: %w", err)
	}
	defer rows.Close()
	out := map[string]uint64{}
	for rows.Next() {
		var k string
		var n uint64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}

// WebTotals aralığın toplamlarıdır (Users ve Sites farklı sayıdır).
func (r *Reader) WebTotals(ctx context.Context, q WebQuery) (WebRow, error) {
	w, args := q.where()
	var t WebRow
	err := r.conn.QueryRow(ctx, "SELECT sum(cnt), sumIf(cnt, action IN "+blockedActions+"), uniq("+webWho+"), uniq("+webSite+"), sum(sent_bytes), sum(rcvd_bytes) FROM web_1h WHERE "+w, args...).
		Scan(&t.Count, &t.Blocked, &t.Users, &t.Sites, &t.Sent, &t.Rcvd)
	if err != nil {
		return t, fmt.Errorf("web toplamları: %w", err)
	}
	return t, nil
}

// WebTop dim'e (site, host, who, cat) göre en yüksek satırlardır; byBytes trafiğe göre sıralar.
func (r *Reader) WebTop(ctx context.Context, q WebQuery, dim string, byBytes bool, limit int) ([]WebRow, error) {
	d, ok := webDims[dim]
	if !ok {
		return nil, &query.Error{Msg: "geçersiz dim değeri"}
	}
	order := "n"
	if byBytes {
		order = "s + v"
	}
	w, args := q.where()
	rows, err := r.conn.Query(ctx, "SELECT "+d+" AS k, sum(cnt) AS n, sumIf(cnt, action IN "+blockedActions+"), uniq("+webWho+"), uniq("+webSite+"), sum(sent_bytes) AS s, sum(rcvd_bytes) AS v, max(hour), "+
		"arrayElement(topKWeightedIf(1)(toString(cat), cnt, cat != ''), 1), groupUniqArray(3)("+ipText("srcip")+") FROM web_1h WHERE "+w+
		" GROUP BY k HAVING k != '' ORDER BY "+order+" DESC, k LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("web sorgusu: %w", err)
	}
	defer rows.Close()
	var out []WebRow
	for rows.Next() {
		var x WebRow
		if err := rows.Scan(&x.Key, &x.Count, &x.Blocked, &x.Users, &x.Sites, &x.Sent, &x.Rcvd, &x.Last, &x.Cat, &x.IPs); err != nil {
			return nil, fmt.Errorf("web tarama: %w", err)
		}
		x.Last = x.Last.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// WebPeople aralıkta kaydı olan kullanıcı ve adreslerdir (bütün kaynaklar), en etkin önce.
func (r *Reader) WebPeople(ctx context.Context, f query.Filter, limit int) ([]WebRow, error) {
	w, args := WebQuery{F: f}.where()
	rows, err := r.conn.Query(ctx, "SELECT "+webWho+" AS k, sumIf(cnt, kind != 'traffic'), sumIf(cnt, kind != 'traffic' AND action IN "+blockedActions+"), sumIf(sent_bytes, kind = 'traffic'), sumIf(rcvd_bytes, kind = 'traffic'), max(hour), groupUniqArray(3)("+ipText("srcip")+
		") FROM web_1h WHERE kind != ? AND "+w[len("kind = ? AND "):]+" AND (user != '' OR "+privateIP("srcip")+") GROUP BY k ORDER BY any(user) = '', sum(cnt) DESC, k LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("kullanıcı listesi: %w", err)
	}
	defer rows.Close()
	var out []WebRow
	for rows.Next() {
		var x WebRow
		if err := rows.Scan(&x.Key, &x.Count, &x.Blocked, &x.Sent, &x.Rcvd, &x.Last, &x.IPs); err != nil {
			return nil, err
		}
		x.Last = x.Last.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// WebSeries ziyaret sayısının zaman serisidir (yalnız dolu kovalar).
func (r *Reader) WebSeries(ctx context.Context, q WebQuery, step time.Duration) ([]WebPoint, error) {
	w, args := q.where()
	rows, err := r.conn.Query(ctx, "SELECT toStartOfInterval(hour, INTERVAL "+strconv.FormatInt(int64(max(step, time.Hour)/time.Second), 10)+
		" SECOND) AS t, sum(cnt), sumIf(cnt, action IN "+blockedActions+") FROM web_1h WHERE "+w+" GROUP BY t ORDER BY t", args...)
	if err != nil {
		return nil, fmt.Errorf("web serisi: %w", err)
	}
	defer rows.Close()
	var out []WebPoint
	for rows.Next() {
		var p WebPoint
		if err := rows.Scan(&p.T, &p.Count, &p.Blocked); err != nil {
			return nil, err
		}
		p.T = p.T.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// whoCond ham loglarda kişiyi, adı yoksa adresi süzer.
func whoCond(who string) (string, []any) {
	if ip, err := netip.ParseAddr(who); err == nil {
		return "(srcip = toIPv6(?) AND who = '')", []any{ip.String()}
	}
	return "who = ?", []any{who}
}

func (q WebQuery) rawWhere() (string, []any) {
	w, args := "type = 'utm' AND subtype = 'webfilter' AND hostname != '' AND "+tsRange, []any{q.F.From.UnixMilli(), q.F.To.UnixMilli()}
	if len(q.F.Devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, q.F.Devids)
	}
	if len(q.F.VDs) > 0 {
		w, args = w+" AND vd IN (?)", append(args, q.F.VDs)
	}
	if q.Who != "" {
		c, a := whoCond(q.Who)
		w, args = w+" AND "+c, append(args, a...)
	}
	if q.Site != "" {
		w, args = w+" AND "+fmt.Sprintf(siteOf, "lower(hostname)")+" = ?", append(args, q.Site)
	}
	if q.Cat != "" {
		w, args = w+" AND extra['catdesc'] = ?", append(args, q.Cat)
	}
	if q.Blocked {
		w += " AND action IN " + blockedActions
	}
	return w, args
}

// WebURLs en çok açılan tam adreslerdir. Sorgu dizesi atılır: oturum bilgisi taşıyabilir ve aynı
// sayfayı binlerce satıra böler.
func (r *Reader) WebURLs(ctx context.Context, q WebQuery, limit int) ([]WebURL, error) {
	w, args := q.rawWhere()
	rows, err := r.conn.Query(ctx, "SELECT cutQueryStringAndFragment(multiIf(position(url, '://') > 0, url, startsWith(url, hostname), url, concat(hostname, url))) AS u, count() AS n, "+
		"countIf(action IN "+blockedActions+"), uniq(if("+rawUser+" != '', "+rawUser+", "+ipText("srcip")+")) FROM logs WHERE "+w+" GROUP BY u ORDER BY n DESC, u LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("adres sorgusu: %w", err)
	}
	defer rows.Close()
	var out []WebURL
	for rows.Next() {
		var x WebURL
		if err := rows.Scan(&x.URL, &x.Count, &x.Blocked, &x.Users); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// WebBytes site başına veri miktarıdır: web süzgeci kaydı ile aynı oturumun trafik kaydı eşleştirilir.
// Bir oturumda birden çok site varsa bayt ilk siteye yazılır (yaklaşık değer).
func (r *Reader) WebBytes(ctx context.Context, q WebQuery) (map[string]uint64, error) {
	w, args := q.rawWhere()
	sessions := "SELECT devid, sessionid, any(" + fmt.Sprintf(siteOf, "lower(hostname)") + ") AS site FROM logs WHERE " + w + " AND sessionid != 0 GROUP BY devid, sessionid"
	all := append(append([]any{q.F.From.UnixMilli(), q.F.To.UnixMilli()}, args...), args...)
	rows, err := r.conn.Query(ctx, "SELECT site, sum(b) FROM (SELECT devid, sessionid, sum(sentdelta + rcvddelta) AS b FROM logs WHERE type = 'traffic' AND "+tsRange+
		" AND (devid, sessionid) IN (SELECT devid, sessionid FROM ("+sessions+")) GROUP BY devid, sessionid) AS t INNER JOIN ("+sessions+") AS s USING (devid, sessionid) GROUP BY site", all...)
	if err != nil {
		return nil, fmt.Errorf("site trafiği: %w", err)
	}
	defer rows.Close()
	out := map[string]uint64{}
	for rows.Next() {
		var k string
		var n uint64
		if err := rows.Scan(&k, &n); err != nil {
			return nil, err
		}
		out[k] = n
	}
	return out, rows.Err()
}
