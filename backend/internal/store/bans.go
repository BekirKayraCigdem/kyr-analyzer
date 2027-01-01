package store

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// Ban engellenen bir adres (ya da ağ) kaydıdır. ExpiresAt sıfırsa kalıcı, ReleasedAt sıfırsa kaldırılmamıştır.
type Ban struct {
	ID, IP, Scope, Source, Kind, Severity, Devid, Note, CreatedBy, ReleasedBy, Incident string
	Level                                                                               uint8
	CreatedAt, ExpiresAt, ReleasedAt                                                    time.Time
}

// Active ban'ın now anında geçerli olup olmadığıdır.
func (b Ban) Active(now time.Time) bool {
	return b.ReleasedAt.IsZero() && (b.ExpiresAt.IsZero() || b.ExpiresAt.After(now))
}

// End ban'ın bittiği andır (sürüyorsa sıfır).
func (b Ban) End(now time.Time) time.Time {
	switch {
	case !b.ReleasedAt.IsZero():
		return b.ReleasedAt
	case !b.ExpiresAt.IsZero() && !b.ExpiresAt.After(now):
		return b.ExpiresAt
	}
	return time.Time{}
}

// BanStore bans tablosunu okur ve yazar.
type BanStore struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

// NewBanStore yazma yetkili bağlantıdan depo üretir.
func NewBanStore(conn driver.Conn) *BanStore { return &BanStore{conn: conn} }

func zeroEpoch(t time.Time) time.Time {
	if t.UnixMilli() == 0 {
		return time.Time{}
	}
	return t.UTC()
}

func epoch(t time.Time) time.Time {
	if t.IsZero() {
		return time.UnixMilli(0).UTC()
	}
	return t
}

// List etkin kayıtların tümünü ve since'ten beri açılan ya da biten geçmişi verir (yeniden eskiye).
func (s *BanStore) List(ctx context.Context, since time.Time) ([]Ban, error) {
	rows, err := s.conn.Query(ctx, `SELECT id, ip, scope, source, kind, severity, devid, note, created_by, released_by, incident, level, created_at, expires_at, released_at FROM bans FINAL
		WHERE created_at >= fromUnixTimestamp64Milli(?, 'UTC') OR (released_at = toDateTime64(0, 3, 'UTC') AND (expires_at = toDateTime64(0, 3, 'UTC') OR expires_at >= fromUnixTimestamp64Milli(?, 'UTC')))
			OR released_at >= fromUnixTimestamp64Milli(?, 'UTC') ORDER BY created_at DESC, id LIMIT 100000`, since.UnixMilli(), since.UnixMilli(), since.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("ban listesi: %w", err)
	}
	defer rows.Close()
	out := []Ban{}
	for rows.Next() {
		var b Ban
		if err := rows.Scan(&b.ID, &b.IP, &b.Scope, &b.Source, &b.Kind, &b.Severity, &b.Devid, &b.Note, &b.CreatedBy, &b.ReleasedBy, &b.Incident, &b.Level, &b.CreatedAt, &b.ExpiresAt, &b.ReleasedAt); err != nil {
			return nil, fmt.Errorf("ban tarama: %w", err)
		}
		b.CreatedAt, b.ExpiresAt, b.ReleasedAt = b.CreatedAt.UTC(), zeroEpoch(b.ExpiresAt), zeroEpoch(b.ReleasedAt)
		out = append(out, b)
	}
	return out, rows.Err()
}

// Put kayıtları yazar.
func (s *BanStore) Put(ctx context.Context, list ...Ban) error {
	if len(list) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO bans (id, ip, scope, source, kind, severity, devid, note, level, created_by, created_at, expires_at, released_by, released_at, incident, updated_at)")
	if err != nil {
		return fmt.Errorf("ban yazma: %w", err)
	}
	for _, x := range list {
		if err := b.Append(x.ID, x.IP, x.Scope, x.Source, x.Kind, x.Severity, x.Devid, x.Note, x.Level, x.CreatedBy, x.CreatedAt, epoch(x.ExpiresAt), x.ReleasedBy, epoch(x.ReleasedAt), x.Incident, t); err != nil {
			_ = b.Abort()
			return fmt.Errorf("ban satırı: %w", err)
		}
	}
	return b.Send()
}

func addrTexts(ips []string) []string {
	out := make([]string, 0, len(ips))
	for _, s := range ips {
		if a, err := netip.ParseAddr(s); err == nil {
			out = append(out, toV6(a).String())
		}
	}
	return out
}

// Contacted verilen dış adreslerden, from'dan beri yerel cihazların izinli trafikle eriştiklerini verir.
// Böyle bir adresin "taraması" çoğu zaman geç kalan yanıt paketidir (CDN, DNS).
func (r *Reader) Contacted(ctx context.Context, ips []string, from time.Time) (map[string]bool, error) {
	out := map[string]bool{}
	in := addrTexts(ips)
	if len(in) == 0 {
		return out, nil
	}
	rows, err := r.conn.Query(ctx, "SELECT DISTINCT "+ipText("ip")+" FROM ips_1h WHERE side = 'dst' AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND action NOT IN "+blockedActions+
		" AND action != '' AND ip IN (SELECT toIPv6(arrayJoin(?)))", from.UnixMilli(), in)
	if err != nil {
		return nil, fmt.Errorf("erişilen adresler: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out[s] = true
	}
	return out, rows.Err()
}

// ContactedNets verilen /24 ağlarından, from'dan beri yerel cihazların izinli trafikle eriştiği ya da başarılı giriş
// yapılmış olanlardır.
func (r *Reader) ContactedNets(ctx context.Context, nets []string, from time.Time) (map[string]bool, error) {
	out := map[string]bool{}
	var set []string
	for _, n := range nets {
		if p, err := netip.ParsePrefix(n); err == nil && p.Addr().Is4() && p.Bits() == 24 {
			set = append(set, "toIPv6('::ffff:"+p.Masked().Addr().String()+"')")
		}
	}
	if len(set) == 0 {
		return out, nil
	}
	at := func(col string) string { return "tupleElement(IPv6CIDRToRange(" + col + ", 120), 1)" }
	in := " IN (" + strings.Join(set, ", ") + ")"
	list, err := r.texts(ctx, "erişilen ağlar", "SELECT DISTINCT concat("+ipText(at("ip"))+", '/24') AS s FROM ips_1h WHERE side = 'dst' AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND action NOT IN "+blockedActions+" AND action != '' AND "+at("ip")+in+
		" UNION DISTINCT SELECT DISTINCT concat("+ipText(at("src"))+", '/24') FROM logins_1h WHERE ok + web > 0 AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND "+at("src")+in, from.UnixMilli(), from.Add(-30*24*time.Hour).UnixMilli())
	for _, n := range list {
		out[n] = true
	}
	return out, err
}

// AdminSources from'dan beri başarılı yönetici girişi yapılan yerel adreslerdir.
func (r *Reader) AdminSources(ctx context.Context, from time.Time) ([]string, error) {
	return r.texts(ctx, "yönetici adresleri", "SELECT DISTINCT "+loginSource+" AS s FROM logs WHERE type = 'event' AND subtype = 'system' AND action = 'login' AND extra['status'] = 'success' AND ts >= fromUnixTimestamp64Milli(?, 'UTC') AND "+
		privateIP("srcip")+" LIMIT 1000", from.UnixMilli())
}

// LocalSources from'dan beri kaynak olarak görülen yerel adreslerdir (en etkin önce).
func (r *Reader) LocalSources(ctx context.Context, from time.Time, limit int) ([]string, error) {
	return r.texts(ctx, "yerel adresler", "SELECT "+ipText("ip")+" AS s FROM ips_1h WHERE side = 'src' AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND "+privateIP("ip")+
		" GROUP BY ip ORDER BY sum(cnt) DESC LIMIT ?", from.UnixMilli(), limit)
}

func (r *Reader) texts(ctx context.Context, what, sql string, args ...any) ([]string, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// AttackSource kısa sürede yinelenen ağır saldırıların dış kaynağıdır.
type AttackSource struct {
	IP, Severity, Devid string
	Events              uint64
	Last                time.Time
}

// AttackSources from'dan beri en az least kez yüksek ya da kritik saldırı yapan dış adreslerdir. Kaynağı
// taklit edilebilen DoS (anomaly) kayıtları sayılmaz.
func (r *Reader) AttackSources(ctx context.Context, from time.Time, least, limit int) ([]AttackSource, error) {
	rows, err := r.conn.Query(ctx, "SELECT "+ipText("srcip")+", if(countIf("+threatSev+" = 'critical') > 0, 'critical', 'high'), toString(argMax(devid, ts)), count() AS n, max(ts) FROM logs WHERE "+
		"type = 'utm' AND subtype IN ('ips', 'waf', 'virus') AND ts >= fromUnixTimestamp64Milli(?, 'UTC') AND "+threatSev+" IN ('critical', 'high') AND "+publicIP("srcip")+
		" GROUP BY srcip HAVING n >= ? ORDER BY n DESC, srcip LIMIT ?", from.UnixMilli(), least, limit)
	if err != nil {
		return nil, fmt.Errorf("saldıran adresler: %w", err)
	}
	defer rows.Close()
	var out []AttackSource
	for rows.Next() {
		var a AttackSource
		if err := rows.Scan(&a.IP, &a.Severity, &a.Devid, &a.Events, &a.Last); err != nil {
			return nil, err
		}
		a.Last = a.Last.UTC()
		out = append(out, a)
	}
	return out, rows.Err()
}

// BanEffect bir engelden sonra güvenlik duvarlarının durdurduğu ve geçirdiği kayıtlardır.
type BanEffect struct {
	Blocked, Passed uint64
	Recent          uint64   // geçenlerden son 24 saattekiler; engel şimdi işe yarıyor mu sorusunun yanıtıdır
	Devids          []string // son 24 saatte geçiren güvenlik duvarları
}

const (
	banGrace  = 5 * time.Minute // güvenlik duvarının listeyi alması ve eski oturumların bitmesi
	banDetail = 24 * time.Hour  // bundan genç engellerin ilk saati ham kayıttan sayılır
)

// Measurable engelin etkisi ölçülebilir mi: tek adresler ve IPv4 /24 ağları.
func Measurable(ban string) bool {
	if _, err := netip.ParseAddr(ban); err == nil {
		return true
	}
	p, err := netip.ParsePrefix(ban)
	return err == nil && p.Addr().Is4() && p.Bits() == 24
}

// BanEffects engellerin etkisini engele göre verir. since her adresin ya da /24 ağının engellendiği andır.
func (r *Reader) BanEffects(ctx context.Context, since map[string]time.Time, now time.Time) (map[string]BanEffect, error) {
	hosts, nets := map[string]time.Time{}, map[string]time.Time{}
	var ranges []string
	for ban, at := range since {
		if p, err := netip.ParsePrefix(ban); err == nil && Measurable(ban) {
			base := p.Masked().Addr()
			nets[base.String()] = at
			last := base.As4()
			last[3] = 255
			ranges = append(ranges, "%[1]s BETWEEN toIPv6('::ffff:"+base.String()+"') AND toIPv6('::ffff:"+netip.AddrFrom4(last).String()+"')")
		} else if err != nil {
			hosts[ban] = at
		}
	}
	out, err := r.banEffects(ctx, hosts, now, func(col string) string { return col }, "")
	if err != nil || len(nets) == 0 {
		return out, err
	}
	// Aralık koşulu sıralama anahtarını kullanır; ağ adresi hesabı yalnız kalan satırlarda yapılır.
	got, err := r.banEffects(ctx, nets, now, func(col string) string { return "tupleElement(IPv6CIDRToRange(" + col + ", 120), 1)" }, " AND ("+strings.Join(ranges, " OR ")+")")
	for ip, e := range got {
		out[ip+"/24"] = e
	}
	return out, err
}

// banEffects key(sütun) değeri since'teki bir adrese eşit olan kayıtları sayar; limit sütuna ek koşuldur.
func (r *Reader) banEffects(ctx context.Context, since map[string]time.Time, now time.Time, key func(string) string, limit string) (map[string]BanEffect, error) {
	out := map[string]BanEffect{}
	var ips, young []string
	var hours, from, to []int64
	for ip, at := range since {
		v := addrTexts([]string{ip})
		if len(v) == 0 {
			continue
		}
		at = at.Add(banGrace)
		next := at.Truncate(time.Hour).Add(time.Hour)
		ips, hours = append(ips, v[0]), append(hours, next.Unix())
		if now.Sub(at) < banDetail {
			young, from, to = append(young, v[0]), append(from, at.UnixMilli()), append(to, next.UnixMilli())
		}
	}
	if len(ips) == 0 {
		return out, nil
	}
	read := func(sql string, args ...any) error {
		rows, err := r.conn.Query(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("engel etkisi: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var ip string
			var e BanEffect
			if err := rows.Scan(&ip, &e.Blocked, &e.Passed, &e.Recent, &e.Devids); err != nil {
				return err
			}
			x := out[ip]
			x.Blocked, x.Passed, x.Recent = x.Blocked+e.Blocked, x.Passed+e.Passed, x.Recent+e.Recent
			for _, d := range e.Devids {
				if !slices.Contains(x.Devids, d) {
					x.Devids = append(x.Devids, d)
				}
			}
			out[ip] = x
		}
		return rows.Err()
	}
	in := func(col string) string {
		s := key(col) + " IN (SELECT toIPv6(arrayJoin(?)))"
		if limit != "" {
			s += fmt.Sprintf(limit, col)
		}
		return s
	}
	const passed = "action NOT IN " + blockedActions + " AND action != ''"
	const late = passed + " AND hour >= fromUnixTimestamp(?)"
	recent := now.Add(-banDetail).Unix()
	if err := read("SELECT "+ipText("addr")+", sumIf(cnt, action IN "+blockedActions+"), sumIf(cnt, "+passed+"), sumIf(cnt, "+late+"), groupUniqArrayIf(20)(toString(devid), "+late+") FROM (SELECT "+key("ip")+" AS addr, hour, action, devid, cnt FROM ips_1h WHERE hour >= fromUnixTimestamp(?) AND "+in("ip")+
		") WHERE toInt64(toUnixTimestamp(hour)) >= transform(toString(addr), ?, ?, toInt64(9000000000)) GROUP BY addr", recent, recent, slices.Min(hours), ips, ips, hours); err != nil {
		return nil, err
	}
	if len(young) == 0 {
		return out, nil
	}
	side := func(col string) string {
		return "SELECT " + key(col) + " AS ip, action, devid FROM logs WHERE type != 'unparsed' AND ts >= fromUnixTimestamp64Milli(?, 'UTC') AND " + in(col) +
			" AND toUnixTimestamp64Milli(ts) >= transform(toString(" + key(col) + "), ?, ?, toInt64(9000000000000)) AND toUnixTimestamp64Milli(ts) < transform(toString(" + key(col) + "), ?, ?, toInt64(0))"
	}
	args := []any{slices.Min(from), young, young, from, young, to}
	err := read("SELECT "+ipText("ip")+", countIf(action IN "+blockedActions+"), countIf("+passed+"), countIf("+passed+"), groupUniqArrayIf(20)(toString(devid), "+passed+") FROM ("+side("srcip")+" UNION ALL "+side("dstip")+") GROUP BY ip", slices.Concat(args, args)...)
	return out, err
}
