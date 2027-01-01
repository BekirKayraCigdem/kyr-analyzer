package store

import (
	"context"
	"fmt"
	"net/netip"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/query"
)

const (
	vpnEventLimit = 20000
	vpnStatsFresh = 30 * time.Minute // FortiGate tünel istatistiğini 10 dk'da bir gönderir
	vpnNoStatsMax = 24 * time.Hour   // istatistik göndermeyen cihazda kapanışı gelmeyen oturum en çok bu kadar açık sayılır
)

// VPNLookback aralıktan önce açılıp içine uzanan oturumları bulmak için geriye bakılan süredir.
const VPNLookback = 24 * time.Hour

// VPNEvent bir tünel olayıdır: tunnel-up, tunnel-down ya da tünelin son tunnel-stats kaydı.
type VPNEvent struct {
	Ts                                                            time.Time
	Devid, VD, Action, Type, ID, XAuth, EAP, User, Tunnel, Remote string
	Inner, Reason, CC                                             string
	Duration                                                      uint32
	Sent, Rcvd                                                    uint64
}

// Oturum durumları. Unknown: açılışı görüldü, kapanış kaydı hiç gelmedi.
const (
	VPNActive  = "active"
	VPNClosed  = "closed"
	VPNUnknown = "unknown"
)

// VPNSession bir kullanıcı bağlantısı ya da (User boşsa) siteler arası tüneldir.
type VPNSession struct {
	Devid, VD, Type, User, Tunnel, Remote, Inner, Reason, CC, Status string
	Start, End                                                       time.Time // bilinmiyorsa sıfır; açık oturumda End son görülmedir
	Sent, Rcvd                                                       uint64

	stats bool
}

const vpnCols = "devid, vd, if(extra['pan_type'] = 'globalprotect', 'globalprotect', extra['tunneltype']), extra['tunnelid'], extra['xauthuser'], extra['eapuser'], user, extra['vpntunnel'], extra['remip'], " +
	"if(extra['assignip'] != '', extra['assignip'], extra['tunnelip']), if(extra['reason'] != '', extra['reason'], msg), " +
	"dictGetOrDefault('geo_country_dict','cc', toIPv6OrDefault(extra['remip']), ''), duration, sentbyte, rcvdbyte"

// VPNEvents from'dan bugüne tünel açılış/kapanışlarını ve her tünelin son istatistiğini verir
// (en çok vpnEventLimit olay; aşılırsa truncated ve en yeniler kalır).
func (r *Reader) VPNEvents(ctx context.Context, from, now time.Time, devids []string) (events []VPNEvent, truncated bool, err error) {
	where, args := "type = 'event' AND subtype = 'vpn' AND "+tsRange, []any{from.UnixMilli(), now.UnixMilli()}
	if len(devids) > 0 {
		where, args = where+" AND devid IN (?)", append(args, devids)
	}
	scan := func(sql string) error {
		rows, err := r.conn.Query(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("vpn olayları: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			var e VPNEvent
			if err := rows.Scan(&e.Ts, &e.Action, &e.Devid, &e.VD, &e.Type, &e.ID, &e.XAuth, &e.EAP, &e.User, &e.Tunnel, &e.Remote, &e.Inner, &e.Reason, &e.CC, &e.Duration, &e.Sent, &e.Rcvd); err != nil {
				return err
			}
			events = append(events, e)
		}
		return rows.Err()
	}
	if err = scan(fmt.Sprintf("SELECT ts, action, %s FROM logs WHERE %s AND action IN ('tunnel-up', 'tunnel-down') ORDER BY ts DESC LIMIT %d", vpnCols, where, vpnEventLimit+1)); err != nil {
		return nil, false, err
	}
	if truncated = len(events) > vpnEventLimit; truncated {
		events = events[:vpnEventLimit]
	}
	if err = scan(fmt.Sprintf("SELECT ts, action, %s FROM logs WHERE %s AND action = 'tunnel-stats' ORDER BY ts DESC LIMIT 1 BY devid, vd, extra['tunnelid'], extra['vpntunnel'], extra['remip'], user LIMIT %d", vpnCols, where, vpnEventLimit)); err != nil {
		return nil, false, err
	}
	slices.SortStableFunc(events, func(a, b VPNEvent) int { return a.Ts.Compare(b.Ts) })
	return events, truncated, nil
}

func (e VPNEvent) ssl() bool { return strings.HasPrefix(strings.ToLower(e.Type), "ssl") }

// who bağlanan kişidir; siteler arası tünelde boştur. FortiGate boş alanlara "N/A" yazar, IPsec'te
// user karşı ucun kimliği (IP adresi) de olabilir.
func (e VPNEvent) who() string {
	for _, v := range []string{e.XAuth, e.EAP, e.User} {
		if v == "" || strings.EqualFold(v, "N/A") || v == e.Tunnel {
			continue
		}
		if _, err := netip.ParseAddr(v); err == nil {
			continue
		}
		return v
	}
	return ""
}

func (e VPNEvent) key(user string) string {
	id := e.ID
	if id == "" || id == "0" {
		id = strings.ToLower(user) + "|" + e.Remote + "|" + e.Tunnel
	}
	return e.Devid + "|" + e.VD + "|" + id
}

// VPNSessions zaman sıralı olaylardan oturumları kurar. Açılışı kaçırılan oturumun başlangıcı kapanış ya da
// istatistik kaydındaki süreden bulunur; kapanışı kaçırılan oturum son istatistiğine göre değerlendirilir.
func VPNSessions(events []VPNEvent, now time.Time) []VPNSession {
	var all []*VPNSession
	open, last := map[string]*VPNSession{}, map[string]*VPNSession{}
	for _, e := range events {
		user := e.who()
		k := e.key(user)
		var began time.Time
		if e.Duration > 0 {
			began = e.Ts.Add(-time.Duration(e.Duration) * time.Second)
		}
		s := open[k]
		if s != nil && !s.stats && e.Action == "tunnel-up" && e.Ts.Sub(s.End) > vpnNoStatsMax {
			s = nil // eski oturumun kapanışı gelmemiş, bu yeni bir bağlantı
		}
		if s == nil && e.Action != "tunnel-up" {
			// Aynı bağlantının ikinci kapanışı (ssl-web + ssl-tunnel) ayrı oturum değildir.
			if p := last[k]; p != nil && p.Status == VPNClosed && (began.IsZero() || began.Before(p.End)) {
				s = p
			}
		}
		if s == nil {
			s = &VPNSession{Devid: e.Devid, VD: e.VD, Start: began, Status: VPNUnknown}
			if e.Action == "tunnel-up" {
				s.Start = e.Ts
			}
			all = append(all, s)
			last[k] = s
		}
		if s.User == "" {
			s.User = user
		}
		if s.Type == "" || strings.EqualFold(s.Type, "ssl-web") {
			s.Type = e.Type
		}
		for _, p := range []struct {
			dst *string
			v   string
		}{{&s.Tunnel, e.Tunnel}, {&s.Remote, e.Remote}, {&s.Inner, e.Inner}, {&s.CC, e.CC}} {
			if p.v != "" && !strings.EqualFold(p.v, "N/A") {
				*p.dst = p.v
			}
		}
		if e.Ts.After(s.End) {
			s.End = e.Ts
		}
		s.Sent, s.Rcvd = max(s.Sent, e.Sent), max(s.Rcvd, e.Rcvd)
		switch e.Action {
		case "tunnel-down":
			s.Status, s.Reason = VPNClosed, e.Reason
			delete(open, k)
		case "tunnel-stats":
			s.stats = true
			if s.Status != VPNClosed {
				open[k] = s
			}
		default:
			open[k] = s
		}
	}
	for _, s := range open {
		// İstatistik göndermeyen cihazda siteler arası tünel, kapanana dek açıktır; kullanıcı bağlantısı günlerce sürmez.
		if age := now.Sub(s.End); (s.stats && age <= vpnStatsFresh) || (!s.stats && (s.User == "" || age <= vpnNoStatsMax)) {
			s.Status = VPNActive
		}
	}
	// Güvenlik duvarı aynı iç adresi yeniden dağıttıysa önceki oturum bitmiştir; yalnız kapanış kaydı gelmemiştir.
	holder := map[string]*VPNSession{}
	for _, s := range all { // başlangıç sırasıyla
		if s.Status != VPNActive || s.User == "" || s.Inner == "" {
			continue
		}
		k := s.Devid + "|" + s.VD + "|" + s.Inner
		if p := holder[k]; p != nil && !(strings.EqualFold(p.User, s.User) && p.Remote == s.Remote) {
			if p.Start.After(s.Start) {
				p, s = s, p
			}
			p.Status = VPNUnknown
		}
		holder[k] = s
	}
	// Tek SSL girişi iki kayıt açar (ssl-web ve ssl-tunnel); numaraları farklıysa web olanı atılır.
	end := func(s *VPNSession) time.Time {
		if s.Status == VPNActive {
			return now
		}
		return s.End.Add(2 * time.Minute)
	}
	same := func(a, b *VPNSession) bool {
		return a.Devid == b.Devid && strings.EqualFold(a.User, b.User) && a.Remote == b.Remote && !a.Start.After(end(b)) && !b.Start.After(end(a))
	}
	tunnels := map[string][]*VPNSession{}
	for _, s := range all {
		if strings.EqualFold(s.Type, "ssl-tunnel") {
			tunnels[s.Remote] = append(tunnels[s.Remote], s)
		}
	}
	out := make([]VPNSession, 0, len(all))
	for _, s := range all {
		if strings.EqualFold(s.Type, "ssl-web") && slices.ContainsFunc(tunnels[s.Remote], func(t *VPNSession) bool { return same(s, t) }) {
			continue
		}
		out = append(out, *s)
	}
	return out
}

// VPNFail başarısız girişlerin bir kullanıcı adına, adrese ya da ülkeye göre özetidir. Other: kullanıcı adında
// farklı adres, diğerlerinde farklı kullanıcı adı sayısı.
type VPNFail struct {
	Key, CC      string
	Count, Other uint64
	Last         time.Time
}

// VPNFailTotals başarısız girişlerin toplamı ve zaman dağılımıdır.
type VPNFailTotals struct {
	Count, Users, IPs uint64
	Series            []WebPoint
}

const vpnFailWhere = "type = 'event' AND subtype = 'vpn' AND " + loginFail + " AND " + tsRange

func vpnFailCond(f query.Filter) (string, []any) {
	w, args := vpnFailWhere, []any{f.From.UnixMilli(), f.To.UnixMilli()}
	if len(f.Devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, f.Devids)
	}
	return w, args
}

// VPNFails başarısız girişlerdir; dim: user | ip | country.
func (r *Reader) VPNFails(ctx context.Context, f query.Filter, dim string, limit int) ([]VPNFail, error) {
	const cc = "dictGetOrDefault('geo_country_dict','cc', toIPv6OrDefault(" + loginSource + "), '')"
	d, ok := map[string][3]string{
		"user":    {"user", "''", "uniqExact(" + loginSource + ")"},
		"ip":      {loginSource, "any(" + cc + ")", "uniqExact(user)"},
		"country": {cc, "''", "uniqExact(user)"},
	}[dim]
	if !ok {
		return nil, &query.Error{Msg: "unknown dimension"}
	}
	w, args := vpnFailCond(f)
	rows, err := r.conn.Query(ctx, fmt.Sprintf("SELECT %s AS k, %s, count() AS n, %s, max(ts) FROM logs WHERE %s GROUP BY k ORDER BY n DESC, k LIMIT %d", d[0], d[1], d[2], w, limit), args...)
	if err != nil {
		return nil, fmt.Errorf("vpn başarısız girişleri: %w", err)
	}
	defer rows.Close()
	var out []VPNFail
	for rows.Next() {
		var x VPNFail
		if err := rows.Scan(&x.Key, &x.CC, &x.Count, &x.Other, &x.Last); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// VPNFailTotals toplam, farklı kullanıcı adı/adres sayısı ve step aralıklı seridir.
func (r *Reader) VPNFailTotals(ctx context.Context, f query.Filter, step time.Duration) (VPNFailTotals, error) {
	var t VPNFailTotals
	w, args := vpnFailCond(f)
	if err := r.conn.QueryRow(ctx, "SELECT count(), uniqExactIf(user, user != ''), uniqExact("+loginSource+") FROM logs WHERE "+w, args...).Scan(&t.Count, &t.Users, &t.IPs); err != nil {
		return t, fmt.Errorf("vpn giriş toplamı: %w", err)
	}
	rows, err := r.conn.Query(ctx, "SELECT toStartOfInterval(ts, INTERVAL "+seconds(step)+" SECOND) AS t, count() FROM logs WHERE "+w+" GROUP BY t ORDER BY t", args...)
	if err != nil {
		return t, fmt.Errorf("vpn giriş serisi: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var p WebPoint
		if err := rows.Scan(&p.T, &p.Count); err != nil {
			return t, err
		}
		t.Series = append(t.Series, p)
	}
	return t, rows.Err()
}
