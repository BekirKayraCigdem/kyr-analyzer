package store

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Anomaly anomalies tablosunun bir satırıdır.
type Anomaly struct {
	ID, Kind, Devid, Entity, Severity, Status string
	Score, Observed, Expected                 float64
	Details                                   string // JSON nesnesi
	Note, UpdatedBy                           string
	FirstSeen, LastSeen, UpdatedAt            time.Time
}

const anomalyCols = "id, kind, devid, entity, severity, status, score, observed, expected, details, note, updated_by, first_seen, last_seen, updated_at"

func scanAnomalies(rows driver.Rows) ([]Anomaly, error) {
	defer rows.Close()
	out := []Anomaly{}
	for rows.Next() {
		var a Anomaly
		if err := rows.Scan(&a.ID, &a.Kind, &a.Devid, &a.Entity, &a.Severity, &a.Status, &a.Score, &a.Observed, &a.Expected,
			&a.Details, &a.Note, &a.UpdatedBy, &a.FirstSeen, &a.LastSeen, &a.UpdatedAt); err != nil {
			return nil, fmt.Errorf("anomali tarama: %w", err)
		}
		a.FirstSeen, a.LastSeen, a.UpdatedAt = a.FirstSeen.UTC(), a.LastSeen.UTC(), a.UpdatedAt.UTC()
		out = append(out, a)
	}
	return out, rows.Err()
}

// Anomalies [from, to) ile kesişen kayıtları son görülme sırasıyla (en yeni önce) verir; devids boşsa hepsi.
func (r *Reader) Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]Anomaly, error) {
	sql := "SELECT " + anomalyCols + " FROM anomalies FINAL WHERE last_seen >= fromUnixTimestamp64Milli(?, 'UTC') AND first_seen < fromUnixTimestamp64Milli(?, 'UTC')"
	args := []any{from.UnixMilli(), to.UnixMilli()}
	if len(devids) > 0 {
		sql += " AND devid IN (?)"
		args = append(args, devids)
	}
	rows, err := r.conn.Query(ctx, sql+" ORDER BY last_seen DESC, id LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("anomali listesi: %w", err)
	}
	return scanAnomalies(rows)
}

// RuleStat bir bulgu türünün dönem içindeki sonucudur.
type RuleStat struct {
	Kind                                              string
	Total, Active, FalseAlarm, Handled, Closed, Heavy uint64 // Handled: kullanıcı kapattı; Closed: kendiliğinden kapandı; Heavy: yüksek ya da kritik
	Repeats, Subjects                                 uint64
	TopEntity                                         string // en çok kayıt açan konu
	TopCount                                          uint64
	Last                                              time.Time
	Days                                              [7]uint64 // son 7 günde ilk kez açılan kayıtlar; 0 son 24 saat
}

// RuleStats [from, now) içinde görülen kayıtları tür başına sayar; devids boşsa bütün cihazlar.
func (r *Reader) RuleStats(ctx context.Context, from, now time.Time, devids []string) ([]RuleStat, error) {
	sql := `SELECT kind, sum(n), sum(act), sum(wrong), sum(hand), sum(auto), sum(heavy), sum(rep), count(), argMax(entity, (n, entity)), max(n), max(seen), sumForEach(days) FROM
		(SELECT kind, entity, count() AS n, countIf(status IN ('open', 'ack')) AS act, countIf(status = 'dismissed') AS wrong,
			countIf(status = 'resolved' AND updated_by != '') AS hand, countIf(status = 'resolved' AND updated_by = '') AS auto,
			countIf(severity IN ('high', 'critical')) AS heavy, sum(JSONExtractUInt(details, 'repeats')) AS rep, max(last_seen) AS seen,
			arrayMap(d -> countEqual(groupArray(intDiv(greatest(? - toUnixTimestamp64Milli(first_seen), 0), 86400000)), d), range(7)) AS days
		FROM anomalies FINAL WHERE last_seen >= fromUnixTimestamp64Milli(?, 'UTC')`
	args := []any{now.UnixMilli(), from.UnixMilli()}
	if len(devids) > 0 {
		sql += " AND devid IN (?)"
		args = append(args, devids)
	}
	rows, err := r.conn.Query(ctx, sql+" GROUP BY kind, entity) GROUP BY kind ORDER BY kind", args...)
	if err != nil {
		return nil, fmt.Errorf("kural sonuçları: %w", err)
	}
	defer rows.Close()
	var out []RuleStat
	for rows.Next() {
		var s RuleStat
		var days []uint64
		if err := rows.Scan(&s.Kind, &s.Total, &s.Active, &s.FalseAlarm, &s.Handled, &s.Closed, &s.Heavy, &s.Repeats, &s.Subjects, &s.TopEntity, &s.TopCount, &s.Last, &days); err != nil {
			return nil, fmt.Errorf("kural sonucu tarama: %w", err)
		}
		s.Last = s.Last.UTC()
		copy(s.Days[:], days)
		out = append(out, s)
	}
	return out, rows.Err()
}

// OpenAnomalies ilgilenilmemiş (open) yüksek ve kritik anomalileri verir.
func (r *Reader) OpenAnomalies(ctx context.Context) ([]Anomaly, error) {
	rows, err := r.conn.Query(ctx, "SELECT "+anomalyCols+" FROM anomalies FINAL WHERE status = 'open' AND severity IN ('high', 'critical') ORDER BY last_seen DESC LIMIT 100")
	if err != nil {
		return nil, fmt.Errorf("açık anomaliler: %w", err)
	}
	return scanAnomalies(rows)
}

// AnomalyStore anomalies tablosuna yazar.
type AnomalyStore struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

// NewAnomalyStore yazma yetkili bağlantıdan depo üretir.
func NewAnomalyStore(conn driver.Conn) *AnomalyStore { return &AnomalyStore{conn: conn} }

// Live motorun izlediği kayıtlardır: açık/üstlenilmiş olanların tümü, muted'dan yeni susturulmuş (dismissed) olanlar
// ve resolved'dan sonra görülüp kendiliğinden kapanmış olanlar.
func (s *AnomalyStore) Live(ctx context.Context, muted, resolved time.Time) ([]Anomaly, error) {
	rows, err := s.conn.Query(ctx, "SELECT "+anomalyCols+` FROM anomalies FINAL
		WHERE status IN ('open', 'ack') OR (status = 'dismissed' AND updated_at >= fromUnixTimestamp64Milli(?, 'UTC'))
		OR (status = 'resolved' AND updated_by = '' AND last_seen >= fromUnixTimestamp64Milli(?, 'UTC'))`, muted.UnixMilli(), resolved.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("etkin anomaliler: %w", err)
	}
	return scanAnomalies(rows)
}

// Get tek kaydı okur.
func (s *AnomalyStore) Get(ctx context.Context, id string) (Anomaly, bool, error) {
	rows, err := s.conn.Query(ctx, "SELECT "+anomalyCols+" FROM anomalies FINAL WHERE id = ?", id)
	if err != nil {
		return Anomaly{}, false, fmt.Errorf("anomali okuma: %w", err)
	}
	l, err := scanAnomalies(rows)
	if err != nil || len(l) == 0 {
		return Anomaly{}, false, err
	}
	return l[0], true, nil
}

// Empty tabloda hiç kayıt yoksa true döner.
func (s *AnomalyStore) Empty(ctx context.Context) (bool, error) {
	var n uint64
	err := s.conn.QueryRow(ctx, "SELECT count() FROM anomalies").Scan(&n)
	return n == 0, err
}

// Put kayıtları yeni sürüm olarak yazar; updated_at kesin artar.
func (s *AnomalyStore) Put(ctx context.Context, list ...Anomaly) error {
	if len(list) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO anomalies ("+anomalyCols+")")
	if err != nil {
		return fmt.Errorf("anomali yazma: %w", err)
	}
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	for _, a := range list {
		if err := b.Append(a.ID, a.Kind, a.Devid, a.Entity, a.Severity, a.Status, a.Score, a.Observed, a.Expected,
			a.Details, a.Note, a.UpdatedBy, a.FirstSeen, a.LastSeen, t); err != nil {
			_ = b.Abort()
			return fmt.Errorf("anomali satırı: %w", err)
		}
	}
	return b.Send()
}

// --- Dedektör sorguları ---------------------------------------------------------

// DeviceHour bir cihazın bir zaman kovasındaki sayaçlarıdır.
type DeviceHour struct {
	Devid                 string
	Hour                  time.Time
	Logs, Blocked, Threat uint64
}

// DeviceHours [from, to) içindeki tam saatlerin cihaz başına sayaçlarıdır (events_1h).
func (r *Reader) DeviceHours(ctx context.Context, from, to time.Time) ([]DeviceHour, error) {
	return r.deviceCounts(ctx, "hour", "events_1h", "hour", from, to)
}

// DeviceWindow [from, to) penceresinin cihaz başına toplamlarıdır (events_1m).
func (r *Reader) DeviceWindow(ctx context.Context, from, to time.Time) ([]DeviceHour, error) {
	return r.deviceCounts(ctx, "min(minute)", "events_1m", "minute", from, to)
}

func (r *Reader) deviceCounts(ctx context.Context, sel, table, col string, from, to time.Time) ([]DeviceHour, error) {
	group := "devid"
	if table == "events_1h" {
		group += ", hour"
	}
	rows, err := r.conn.Query(ctx, "SELECT devid, "+sel+" AS t, sum(cnt), sumIf(cnt, action IN "+blockedActions+"), sumIf(cnt, "+attackCond+") FROM "+table+
		" WHERE "+col+" >= fromUnixTimestamp64Milli(?, 'UTC') AND "+col+" < fromUnixTimestamp64Milli(?, 'UTC') GROUP BY "+group, from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("cihaz sayaçları: %w", err)
	}
	defer rows.Close()
	var out []DeviceHour
	for rows.Next() {
		var d DeviceHour
		if err := rows.Scan(&d.Devid, &d.Hour, &d.Logs, &d.Blocked, &d.Threat); err != nil {
			return nil, err
		}
		d.Hour = d.Hour.UTC()
		out = append(out, d)
	}
	return out, rows.Err()
}

// Upload bir iç IP'nin pencere içinde internete gönderdiği ve geçmişte bir saatte gönderebildiği en çok veridir.
type Upload struct {
	Devid, IP       string
	Bytes, PastPeak uint64
	// Dst en çok veri giden hedef, Share onun payıdır (0-1); Others aynı kuruma son 30 günde veri gönderen başka cihaz.
	Dst, Org, Channel string
	Share             float64
	Others            uint64
}

const tsRange = "ts >= fromUnixTimestamp64Milli(?, 'UTC') AND ts < fromUnixTimestamp64Milli(?, 'UTC')"

// Uploads pencerede internete en az minBytes gönderen yerel cihazları verir. Saatlik özet (ips_1h) iç trafiği de
// saydığı için geçmişin en yükseği, internete gönderimin günlük toplamıyla (uploads_1d, pencere hariç) sınırlanır:
// yoksa yedekleme gibi iç aktarımlar gerçek bir sızıntıyı olağan gösterirdi.
func (r *Reader) Uploads(ctx context.Context, baseFrom, from, to time.Time, minBytes uint64) ([]Upload, error) {
	rows, err := r.conn.Query(ctx, `WITH w AS (SELECT devid, srcip AS ip, sum(sentdelta) AS wb FROM logs WHERE `+uploadLive+` AND `+tsRange+`
			AND `+privateIP("srcip")+` AND `+publicIP("dstip")+` GROUP BY devid, ip HAVING wb >= ? ORDER BY wb DESC LIMIT 100)
		SELECT toString(w.devid), w.ip, w.wb, least(p.peak, greatest(d.old, if(d.today > w.wb, d.today - w.wb, 0))) FROM w
		LEFT JOIN (SELECT devid, ip, max(b) AS peak FROM
			(SELECT devid, ip, hour, sum(sent_bytes) AS b FROM ips_1h
			 WHERE side = 'src' AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC'))
			 GROUP BY devid, ip, hour) GROUP BY devid, ip) AS p ON w.devid = p.devid AND w.ip = p.ip
		LEFT JOIN (SELECT devid, src, maxIf(b, day < toDate(?)) AS old, maxIf(b, day = toDate(?)) AS today FROM
			(SELECT devid, src, day, sum(sent) AS b FROM uploads_1d WHERE day >= toDate(?) AND src IN (SELECT ip FROM w) GROUP BY devid, src, day)
			GROUP BY devid, src) AS d ON w.devid = d.devid AND w.ip = d.src
		ORDER BY w.wb DESC`,
		from.UnixMilli(), to.UnixMilli(), minBytes, baseFrom.UnixMilli(), from.UnixMilli(),
		to.UTC().Format(time.DateOnly), to.UTC().Format(time.DateOnly), baseFrom.UTC().Format(time.DateOnly))
	if err != nil {
		return nil, fmt.Errorf("gönderim sorgusu: %w", err)
	}
	defer rows.Close()
	var out []Upload
	for rows.Next() {
		var u Upload
		var ip netip.Addr
		if err := rows.Scan(&u.Devid, &ip, &u.Bytes, &u.PastPeak); err != nil {
			return nil, err
		}
		u.IP = ipString(ip)
		out = append(out, u)
	}
	if err := rows.Err(); err != nil || len(out) == 0 {
		return out, err
	}
	// Kurum bilgisi yalnız önemi düşürür. IP veritabanı hazır değilse gönderim yine bildirilir.
	if err := r.uploadTargets(ctx, out, from, to, minBytes); err != nil {
		slog.Warn("gönderim hedefi bulunamadı", "error", err)
	}
	return out, nil
}

// Scan bir kaynağın port taraması ya da ağ süpürmesidir. Target: hedef IP (tarama) veya hedef port (süpürme).
// Open: engellenmeyip yanıt veren TCP portu sayısı.
type Scan struct {
	Devid, Src, Target       string
	Distinct, Attempts, Open uint64
}

// PortScans tek hedefte en az min farklı (32768 altı) port deneyen kaynaklardır. Yanıt veren UDP portları
// sayılmaz, yerel cihazın internete giden UDP'sine hiç bakılmaz: telefon ve oyun uygulamaları aynı görüşme
// sunucusunun onlarca UDP portunu yoklar, çoğu yanıtsız kalır. Aynı portun yanıtsız ara kaydı da olabileceği
// için kayıt değil port düşülür.
func (r *Reader) PortScans(ctx context.Context, from, to time.Time, min int) ([]Scan, error) {
	return r.scans(ctx, `SELECT devid, srcip, dstip, toUInt64(uniqExact(proto, dstport) - uniqExactIf(dstport, proto = 17 AND rcvdbyte > 200)) AS n, count(), uniqExactIf(dstport, proto = 6 AND rcvdbyte > 200 AND action NOT IN `+blockedActions+`) FROM logs
		WHERE type = 'traffic' AND (proto = 6 OR proto = 17 AND NOT (`+privateIP("srcip")+` AND `+publicIP("dstip")+`)) AND dstport > 0 AND dstport < 32768 AND `+tsRange+`
		GROUP BY devid, srcip, dstip HAVING n >= ? ORDER BY n DESC LIMIT 50`, from, to, min, true)
}

// HostSweeps aynı hedef portta en az min farklı adrese engellenen bağlantı deneyen kaynaklardır.
func (r *Reader) HostSweeps(ctx context.Context, from, to time.Time, min int) ([]Scan, error) {
	return r.scans(ctx, `SELECT devid, srcip, dstport, uniqExact(dstip) AS n, count(), toUInt64(0) FROM logs
		WHERE type = 'traffic' AND proto IN (6, 17) AND dstport > 0 AND action IN `+blockedActions+` AND `+tsRange+`
		GROUP BY devid, srcip, dstport HAVING n >= ? ORDER BY n DESC LIMIT 50`, from, to, min, false)
}

func (r *Reader) scans(ctx context.Context, sql string, from, to time.Time, min int, targetIP bool) ([]Scan, error) {
	rows, err := r.conn.Query(ctx, sql, from.UnixMilli(), to.UnixMilli(), min)
	if err != nil {
		return nil, fmt.Errorf("tarama sorgusu: %w", err)
	}
	defer rows.Close()
	var out []Scan
	for rows.Next() {
		var s Scan
		var src, dst netip.Addr
		var port uint16
		var target any = &port
		if targetIP {
			target = &dst
		}
		if err := rows.Scan(&s.Devid, &src, target, &s.Distinct, &s.Attempts, &s.Open); err != nil {
			return nil, err
		}
		s.Src, s.Target = ipString(src), fmt.Sprint(port)
		if targetIP {
			s.Target = ipString(dst)
		}
		if s.Src != "" {
			out = append(out, s)
		}
	}
	return out, rows.Err()
}

// loginSource giriş olayının kaynağıdır: srcip, yoksa VPN'in remip'i.
const (
	loginSource = "if(srcip != " + emptyIP + ", replaceOne(toString(srcip), '::ffff:', ''), extra['remip'])"
	loginFail   = "((action IN ('login', 'authentication', 'auth-logon') AND extra['status'] IN ('failed', 'failure')) OR action = 'ssl-login-fail')"
	loginOK     = "((action IN ('login', 'authentication', 'auth-logon') AND extra['status'] = 'success') OR action = 'tunnel-up')"
)

// LoginFail bir kaynağın başarısız giriş özetidir.
type LoginFail struct {
	Devid, Src      string
	Fails           uint64
	Users           []string
	SuccessfulAfter bool      // ilk başarısız denemeden sonra başarılı giriş var
	Last            time.Time // son hatalı deneme
}

// LoginFails en az min başarısız girişi olan kaynaklardır.
func (r *Reader) LoginFails(ctx context.Context, from, to time.Time, min int) ([]LoginFail, error) {
	rows, err := r.conn.Query(ctx, "SELECT devid, "+loginSource+" AS src, countIf("+loginFail+") AS n, groupUniqArrayIf(5)(user, "+loginFail+" AND user != ''), "+
		"maxIf(toUnixTimestamp64Milli(ts), "+loginOK+") > minIf(toUnixTimestamp64Milli(ts), "+loginFail+") AS okAfter, maxIf(ts, "+loginFail+") "+
		"FROM logs WHERE type = 'event' AND "+tsRange+" AND src != '' GROUP BY devid, src HAVING n >= ? ORDER BY n DESC LIMIT 50", from.UnixMilli(), to.UnixMilli(), min)
	if err != nil {
		return nil, fmt.Errorf("giriş sorgusu: %w", err)
	}
	defer rows.Close()
	var out []LoginFail
	for rows.Next() {
		var l LoginFail
		var ok uint8
		if err := rows.Scan(&l.Devid, &l.Src, &l.Fails, &l.Users, &ok, &l.Last); err != nil {
			return nil, err
		}
		l.SuccessfulAfter, l.Last = ok == 1, l.Last.UTC()
		out = append(out, l)
	}
	return out, rows.Err()
}

// Fresh pencerede görülen ama geçmişte olmayan bir değerdir (kaynak, ülke, imza).
type Fresh struct {
	Devid, Value, Extra string
	Count               uint64
	Blocked             bool // yalnız NewThreats: kayıtların hepsi engellendi
}

func (r *Reader) fresh(ctx context.Context, what, sql string, args ...any) ([]Fresh, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []Fresh
	for rows.Next() {
		var f Fresh
		if err := rows.Scan(&f.Devid, &f.Value, &f.Extra, &f.Count); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// NewAdminSources baseFrom'dan beri ilk kez yönetici girişi yapan kaynaklardır (Extra: kullanıcı).
func (r *Reader) NewAdminSources(ctx context.Context, baseFrom, from, to time.Time) ([]Fresh, error) {
	cond := "type = 'event' AND subtype = 'system' AND action = 'login' AND extra['status'] = 'success'"
	return r.fresh(ctx, "yönetici kaynakları", "SELECT devid, "+loginSource+" AS src, any(user), count() FROM logs WHERE "+cond+" AND "+tsRange+
		" AND src != '' AND (devid, src) NOT IN (SELECT devid, "+loginSource+" FROM logs WHERE "+cond+" AND "+tsRange+") GROUP BY devid, src LIMIT 50",
		from.UnixMilli(), to.UnixMilli(), baseFrom.UnixMilli(), from.UnixMilli())
}

// NewCountries izin verilen trafikte ilk kez görülen ülkelerdir (Extra: src | dst).
func (r *Reader) NewCountries(ctx context.Context, baseFrom, from, to time.Time) ([]Fresh, error) {
	return r.fresh(ctx, "ülkeler", `SELECT devid, c.2 AS country, c.1 AS side, count() AS n FROM logs
		ARRAY JOIN [('src', toString(srccountry)), ('dst', toString(dstcountry))] AS c
		WHERE type = 'traffic' AND action NOT IN `+blockedActions+` AND `+tsRange+` AND country NOT IN ('', 'Reserved')
		AND (devid, side, country) NOT IN (
			SELECT devid, h.1, h.2 FROM countries_1h ARRAY JOIN [('src', toString(srccountry)), ('dst', toString(dstcountry))] AS h
			WHERE action NOT IN `+blockedActions+` AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC')))
		GROUP BY devid, country, side HAVING n >= 3 ORDER BY n DESC LIMIT 50`,
		from.UnixMilli(), to.UnixMilli(), baseFrom.UnixMilli(), from.UnixMilli())
}

// NewThreats ilk kez görülen yüksek/kritik önemdeki tehdit imzalarıdır (Extra: önem).
func (r *Reader) NewThreats(ctx context.Context, baseFrom, from, to time.Time) ([]Fresh, error) {
	sig := threatDims["signature"].rawExpr
	list, err := r.fresh(ctx, "yeni tehditler", "SELECT devid, "+sig+" AS s, concat(if(countIf(severity = 'critical') > 0, 'critical', 'high'), if(countIf(action NOT IN "+blockedActions+") = 0, ' blocked', '')), count() AS n FROM logs WHERE type = 'utm' AND severity IN ('high', 'critical') AND "+tsRange+
		" AND s != '' AND (devid, s) NOT IN (SELECT devid, signature FROM threats_1h WHERE hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC')))"+
		" GROUP BY devid, s ORDER BY n DESC LIMIT 50",
		from.UnixMilli(), to.UnixMilli(), baseFrom.UnixMilli(), from.UnixMilli())
	for i := range list {
		list[i].Extra, list[i].Blocked = strings.CutSuffix(list[i].Extra, " blocked")
	}
	return list, err
}

// Resource bir cihazın penceredeki ortalama CPU ve bellek yüzdesidir (perf-stats olayları).
type Resource struct {
	Devid    string
	CPU, Mem float64
}

// Resources pencerede en az 3 performans örneği olan cihazlardır.
func (r *Reader) Resources(ctx context.Context, from, to time.Time) ([]Resource, error) {
	rows, err := r.conn.Query(ctx, "SELECT devid, avg(toFloat64OrZero(extra['cpu'])), avg(toFloat64OrZero(extra['mem'])) FROM logs WHERE type = 'event' AND action = 'perf-stats' AND "+
		tsRange+" GROUP BY devid HAVING count() >= 3", from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("kaynak kullanımı: %w", err)
	}
	defer rows.Close()
	var out []Resource
	for rows.Next() {
		var x Resource
		if err := rows.Scan(&x.Devid, &x.CPU, &x.Mem); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}
