package anomaly

import (
	"context"
	"math"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// Güvenlik odaklı bulgu türleri.
const (
	Compromised   = "compromised_host"
	ThreatPassed  = "threat_passed"
	Beacon        = "beacon"
	Lateral       = "lateral_movement"
	DNSTunnel     = "dns_tunnel"
	ConfigChange  = "config_change"
	WatchlistHit  = "watchlist_hit"
	IntelContact  = "intel_contact" // yerel cihaz tehdit listesindeki bir adrese bağlandı
	IntelInbound  = "intel_inbound" // tehdit listesindeki bir adres içeri ulaştı
	Outbreak      = "outbreak"      // aynı zararlı birden çok yerel cihazda
	ServiceBrute  = "service_brute" // yayındaki giriş servisine dışarıdan art arda deneme
	NewExposure   = "new_exposure"  // sunucu ya da güvenlik duvarı internetten yeni bir portta yanıt verdi
	beaconWindow  = 3 * time.Hour
	beaconHistory = 72 * time.Hour
)

func signal(kind, sev string, s store.Signal, observed, expected float64, d map[string]any) Finding {
	return Finding{Kind: kind, Devid: s.Devid, Entity: s.Entity, Severity: sev, Score: observed, Observed: observed, Expected: expected, Details: d}
}

func compromised(ctx context.Context, src Source, now time.Time, _ Limits) ([]Finding, error) {
	list, err := src.Compromised(ctx, now.Add(-window), now)
	var out []Finding
	for _, s := range list {
		sev := High
		if s.Value > 0 && s.Passed > 0 {
			sev = Critical
		}
		out = append(out, signal(Compromised, sev, s, float64(s.Count), 0, map[string]any{"target": s.Target, "value": s.Extra, "passed": s.Passed}))
	}
	return out, err
}

func passedThreats(ctx context.Context, src Source, now time.Time, _ Limits) ([]Finding, error) {
	list, err := src.UnblockedThreats(ctx, now.Add(-window), now)
	var out []Finding
	for _, s := range list {
		sev := High
		if s.Value > 0 {
			sev = Critical
		}
		out = append(out, signal(ThreatPassed, sev, s, float64(s.Count), 0, map[string]any{"target": s.Target, "source": s.Extra, "targets": s.Distinct}))
	}
	return out, err
}

const (
	outbreakWindow = 6 * time.Hour
	outbreakHosts  = 3
	serviceDays    = 3 // bu kadar gündür görülen adres (izleme servisi, iş ortağı) saldırgan sayılmaz
)

func outbreaks(ctx context.Context, src Source, now time.Time, _ Limits) ([]Finding, error) {
	list, err := src.Outbreaks(ctx, now.Add(-outbreakWindow), now, outbreakHosts)
	var out []Finding
	for _, s := range list {
		sev := Medium
		switch {
		case s.Passed > 0 && s.Extra == "virus":
			sev = Critical
		case s.Passed > 0, s.Distinct >= 10:
			sev = High
		}
		f := signal(Outbreak, sev, s, float64(s.Distinct), outbreakHosts, map[string]any{"ips": s.Target, "attempts": s.Count, "passed": s.Passed})
		out = append(out, f)
	}
	return out, err
}

func serviceGuesses(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	min := 12 * l.Logins
	list, err := src.ServiceGuesses(ctx, now.Add(-window), now, min)
	seen := map[string]bool{}
	var out []Finding
	for _, g := range list { // en çok denenen hedef önce gelir
		if seen[g.Devid+"|"+g.Src] {
			continue
		}
		seen[g.Devid+"|"+g.Src] = true
		sev := Medium
		switch {
		case g.Days >= serviceDays:
			sev = Low
		case g.Sessions >= uint64(10*min):
			sev = High
		}
		out = append(out, Finding{Kind: ServiceBrute, Devid: g.Devid, Entity: g.Src, Severity: sev, Score: float64(g.Sessions), Observed: float64(g.Sessions), Expected: float64(min),
			Details: map[string]any{"target": g.Dst, "ports": strconv.Itoa(int(g.Port)), "days": g.Days}})
	}
	return out, err
}

func lateral(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	min := max(l.Scan/4, 5)
	list, err := src.LateralMoves(ctx, now.Add(-window), now, min)
	var out []Finding
	for _, s := range list {
		sev := Medium
		if s.Distinct >= uint64(4*min) {
			sev = High
		}
		out = append(out, signal(Lateral, sev, s, float64(s.Distinct), float64(min), map[string]any{"target": s.Target, "ports": s.Extra, "attempts": s.Count, "passed": s.Passed}))
	}
	return out, err
}

func dnsTunnels(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	min := 2 * l.Scan
	list, err := src.DNSTunnels(ctx, now.Add(-window), now, min)
	var out []Finding
	for _, s := range list {
		out = append(out, signal(DNSTunnel, High, s, float64(s.Distinct), float64(min), map[string]any{"domain": s.Target, "value": s.Extra}))
	}
	return out, err
}

func configChanges(ctx context.Context, src Source, now time.Time, _ Limits) ([]Finding, error) {
	list, err := src.ConfigChanges(ctx, now.Add(-window), now)
	var out []Finding
	for _, s := range list {
		sev := Low
		if strings.HasPrefix(s.Entity, "log.") || s.Entity == "system.admin" || s.Entity == "system.api-user" || s.Entity == "system.accprofile" {
			sev = Medium
			if s.Passed > 0 { // yönetici hesabı ya da log ayarı silindi
				sev = High
			}
		}
		out = append(out, signal(ConfigChange, sev, s, float64(s.Count), 0, map[string]any{"users": s.Target, "actions": s.Extra}))
	}
	return out, err
}

// beacons yalnız yeterli geçmişi olan cihazlarda çalışır: yeni kurulumda her hedef "yeni" görünür.
func beacons(ctx context.Context, src Source, now time.Time, _ Limits) ([]Finding, error) {
	start := now.Add(-beaconWindow)
	hist, err := src.DeviceHours(ctx, start.Add(-firstSeen).Truncate(time.Hour), start)
	if err != nil {
		return nil, err
	}
	old := map[string]bool{}
	for _, h := range hist {
		if start.Sub(h.Hour) >= beaconHistory+24*time.Hour {
			old[h.Devid] = true
		}
	}
	if len(old) == 0 {
		return nil, nil
	}
	list, err := src.Beacons(ctx, start, now, start.Add(-beaconHistory))
	var out []Finding
	for _, s := range list {
		if old[s.Devid] {
			out = append(out, signal(Beacon, Medium, s, float64(s.Count), 0, map[string]any{"target": s.Target, "ports": s.Extra, "interval": math.Round(s.Value), "passed": s.Passed}))
		}
	}
	return out, err
}

func watchHits(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	if len(l.watch.nets)+len(l.watch.domains) == 0 {
		return nil, nil
	}
	list, err := src.WatchHits(ctx, now.Add(-window), now, l.watch.nets, l.watch.domains)
	var out []Finding
	for _, s := range list {
		sev := Medium
		if s.Passed > 0 {
			sev = High
			if s.Extra == "out" {
				sev = Critical
			}
		}
		out = append(out, signal(WatchlistHit, sev, s, float64(s.Count), 0, map[string]any{"peer": s.Target, "direction": s.Extra, "passed": s.Passed}))
	}
	return out, err
}

// intelSeverity listenin türüne ve bağlantının yönüne göre önem verir.
func intelSeverity(kind, list string, passed uint64) string {
	loose := list == intel.Attacker || list == intel.Tor
	switch {
	case kind == IntelInbound && loose:
		return Low
	case kind == IntelInbound:
		return Medium
	case loose && passed == 0:
		return Low
	case loose:
		return Medium
	case list == intel.Botnet && passed > 0, list == intel.Criminal && passed > 0:
		return Critical
	case list == intel.Botnet, passed > 0:
		return High
	}
	return Medium
}

const intelPeers = 5 // ayrıntıda gösterilen en çok karşı adres

// intelHits tehdit listesi eşleşmelerini yerel adres başına tek bulguda toplar: yayındaki bir sunucuya
// ulaşan yüzlerce listeli adres yüzlerce anomali üretmez.
func intelHits(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	set := l.intel
	if set.Empty() {
		return nil, nil
	}
	var host func(string) bool
	if set.HasDomains() {
		host = func(h string) bool { _, ok := set.Host(h); return ok }
	}
	list, err := src.IntelContacts(ctx, query.Filter{From: now.Add(-window), To: now}, set.Nets(), host, true)
	if err != nil {
		return nil, err
	}
	type group struct {
		f      Finding
		peers  []string
		names  []string
		ports  []string
		passed uint64
	}
	by := map[string]*group{}
	var order []string
	for _, s := range list {
		kind := IntelContact
		if !s.Out {
			kind = IntelInbound
		}
		var m intel.Match
		var ok bool
		if s.Domain {
			m, ok = set.Host(s.Value)
		} else if a, err := netip.ParseAddr(s.Value); err == nil {
			m, ok = set.IP(a)
		}
		if !ok || s.Weak() || l.skip != nil && l.skip(kind, s.Devid, s.Value) {
			continue // zayıf temaslar yalnız tehdit istihbaratı sayfasında görünür
		}
		sev := intelSeverity(kind, m.Kind, s.Passed)
		k := kind + "|" + s.Devid + "|" + s.Host
		g := by[k]
		if g == nil {
			g = &group{f: Finding{Kind: kind, Devid: s.Devid, Entity: s.Host, Severity: sev, Details: map[string]any{"direction": map[bool]string{true: "out", false: "in"}[s.Out]}}}
			by[k] = g
			order = append(order, k)
		}
		if !slices.Contains(g.peers, s.Value) {
			if sevRank[sev] > sevRank[g.f.Severity] { // en önemli eşleşme başa geçer
				g.f.Severity = sev
				g.peers = slices.Insert(g.peers, 0, s.Value)
			} else {
				g.peers = append(g.peers, s.Value)
			}
		}
		for _, n := range m.Lists {
			if !slices.Contains(g.names, n) {
				g.names = append(g.names, n)
			}
		}
		g.f.Observed += float64(s.Sessions)
		for _, p := range strings.Split(s.Services, ", ") {
			if p != "" && !slices.Contains(g.ports, p) && len(g.ports) < 6 {
				g.ports = append(g.ports, p)
			}
		}
		g.passed += s.Passed
	}
	out := make([]Finding, 0, len(order))
	for _, k := range order {
		g := by[k]
		slices.Sort(g.names)
		d := g.f.Details
		d["peer"], d["targets"], d["passed"], d["lists"] = g.peers[0], len(g.peers), g.passed, strings.Join(g.names, ", ")
		if len(g.ports) > 0 {
			d["ports"] = strings.Join(g.ports, ", ")
		}
		if len(g.peers) > 1 {
			d["peers"] = strings.Join(g.peers[1:min(len(g.peers), intelPeers+1)], ", ")
		}
		g.f.Score = g.f.Observed
		out = append(out, g.f)
	}
	return out, nil
}

// HostPart "adres:port" biçimindeki konunun adresidir; port yoksa konunun kendisi.
func HostPart(entity string) string {
	if h, _, err := net.SplitHostPort(strings.TrimSuffix(entity, "/udp")); err == nil {
		return h
	}
	return entity
}

// collapse aynı olayı iki kez anlatan bulgulardan daha açıklayıcı olanı bırakır.
func collapse(found []Finding) []Finding {
	has := map[string]bool{}
	for _, f := range found {
		has[f.key()] = true
	}
	out := found[:0]
	for _, f := range found {
		at := "|" + f.Devid + "|" + f.Entity
		if f.Kind == HostSweep && has[Lateral+at] || f.Kind == NewThreat && has[ThreatPassed+at] {
			continue
		}
		out = append(out, f)
	}
	return out
}

// EntityRisk bir adresin etkin bulgular ve saldırı kayıtlarından çıkan riskidir.
type EntityRisk struct {
	IP        string
	Internal  bool
	Score     int
	Anomalies []store.Anomaly
	Threats   store.ThreatIP
	Last      time.Time
}

// Entities adresleri risk puanına göre sıralar.
func Entities(list []store.Anomaly, threats []store.ThreatIP, limit int) []EntityRisk {
	by := map[string]*EntityRisk{}
	sum := map[string]float64{}
	at := func(ip string) *EntityRisk {
		a, err := netip.ParseAddr(ip)
		if err != nil {
			return nil
		}
		ip = a.Unmap().String()
		if by[ip] == nil {
			by[ip] = &EntityRisk{IP: ip, Internal: isPrivate(ip)}
		}
		return by[ip]
	}
	for _, a := range list {
		if a.Status != Open && a.Status != Ack {
			continue
		}
		seen := map[string]bool{}
		ips := []string{a.Entity, detail(a, "peer")}
		if a.Kind == UploadSpike && a.Severity == Low {
			ips = ips[:1] // herkesin kullandığı kurum riskli adres değildir
		}
		for _, ip := range ips {
			e := at(ip)
			if e == nil || seen[e.IP] {
				continue
			}
			seen[e.IP] = true
			e.Anomalies = append(e.Anomalies, a)
			sum[e.IP] += sevWeight[a.Severity]
			if a.LastSeen.After(e.Last) {
				e.Last = a.LastSeen
			}
		}
	}
	for _, t := range threats {
		e := at(t.IP)
		if e == nil {
			continue
		}
		e.Threats = t
		p := 2 * math.Log2(1+4*float64(t.Critical)+2*float64(t.High)+0.25*float64(t.Other))
		if t.AsSrc == 0 {
			p /= 2 // yalnız hedef alınan adres, saldırandan az risklidir
		}
		if t.Passed > 0 {
			p += 10
		}
		sum[e.IP] += min(p, 40)
		if t.Last.After(e.Last) {
			e.Last = t.Last
		}
	}
	out := make([]EntityRisk, 0, len(by))
	for ip, e := range by {
		e.Score = score(sum[ip])
		if e.Score > 0 {
			out = append(out, *e)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Score != out[j].Score {
			return out[i].Score > out[j].Score
		}
		return out[i].IP < out[j].IP
	})
	return out[:min(len(out), limit)]
}
