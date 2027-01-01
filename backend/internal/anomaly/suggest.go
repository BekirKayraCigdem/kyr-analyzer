package anomaly

import (
	"context"
	"net/netip"
	"slices"
	"sort"
	"time"

	"kyr-analyzer/backend/internal/store"
)

// Normal davranışı bazı bulgulara benzeyen sunucu rolleri.
const (
	RoleDC      = "dc"      // etki alanı sunucusu: cihazlar ona Kerberos ve LDAP ile bağlanır
	RoleScanner = "scanner" // envanter ya da izleme sunucusu: her gün çok sayıda cihazı yoklar
	RoleDNS     = "dns"     // DNS sunucusu: dışarıda çok sayıda DNS sunucusuna sorar
	RoleRepeat  = "repeat"  // rol değil: yönetici aynı bulguyu tekrar tekrar yanlış alarm saydı
)

const (
	suggestSpan    = 7 * 24 * time.Hour
	suggestHosts   = 50
	traitTTL       = time.Hour
	roleClients    = 5  // rol için en az bu kadar yerel istemci
	scannerTargets = 10 // günde en az bu kadar cihaz yoklanmalı
	scannerDays    = 5  // 7 günün en az bu kadarında
	dcTargets      = 5
	dcDays         = 3

	repeatSpan  = 30 * 24 * time.Hour
	repeatLeast = 2 // bu kadar kez yanlış alarm sayılan bulgu için istisna önerilir
)

// blockers varken öneri yapılmaz: ele geçirilmiş bir sunucu da her gün tarama yapabilir.
var blockers = map[string]bool{Compromised: true, ThreatPassed: true, Beacon: true, DNSTunnel: true, WatchlistHit: true, IntelContact: true, BruteForce: true}

// SuggestKind susturulması önerilen tür ve son günlerdeki kayıt sayısıdır.
type SuggestKind struct {
	Kind  string
	Count int
}

// Suggestion normal görünen bir sunucu için istisna önerisidir. Kendiliğinden uygulanmaz.
type Suggestion struct {
	Entity, Role string
	Kinds        []SuggestKind
	Days         int    // davranışın görüldüğü gün sayısı (son 7 günde)
	Targets      uint64 // bir günde yoklanan en çok cihaz
	Clients      uint64 // role özgü servise bağlanan yerel cihaz
	Last         time.Time
}

type traitEntry struct {
	t  store.HostTraits
	at time.Time
}

// roleOf rolü yalnız ölçülen davranıştan çıkarır; cihaz adı kanıt sayılmaz çünkü taklit edilebilir.
func roleOf(t store.HostTraits) (role string, days int, clients uint64) {
	over := func(min uint64) (n int) {
		for _, x := range t.Targets {
			if x >= min {
				n++
			}
		}
		return n
	}
	if c := min(t.Kerberos, t.LDAP); c >= roleClients && over(dcTargets) >= dcDays {
		return RoleDC, over(dcTargets), c
	}
	if n := over(scannerTargets); n >= scannerDays {
		return RoleScanner, n, 0
	}
	if t.DNS >= roleClients {
		return RoleDNS, 0, t.DNS
	}
	return "", 0, 0
}

// surged son günün önceki günlere göre belirgin arttığını söyler: alışılmış davranış değildir.
func surged(targets []uint64) bool {
	return len(targets) > 1 && targets[0] > 2*max(slices.Max(targets[1:]), dcTargets)
}

func roleCovers(role string, a store.Anomaly) bool {
	switch a.Kind {
	case Lateral:
		return role == RoleDC || role == RoleScanner
	case HostSweep:
		return role == RoleDC || role == RoleScanner || role == RoleDNS && detailText(a, "target") == "53"
	case PortScan:
		return role == RoleScanner
	}
	return false
}

// soften, her gün aynı işi yapan sunucunun (envanter, izleme, etki alanı) tarama bulgularını düşük öneme indirir.
// Son gün belirgin arttıysa ya da cihazda ele geçirilme belirtisi varsa dokunmaz. Bulgu silinmez, listede kalır.
func (e *Engine) soften(ctx context.Context, found []Finding) error {
	now := e.now().UTC()
	quiet := func(f Finding) bool {
		return (f.Kind == Lateral || f.Kind == HostSweep || f.Kind == PortScan) && f.Severity != Low && isPrivate(f.Entity)
	}
	var hosts []string
	for _, f := range found {
		if quiet(f) && !slices.Contains(hosts, f.Entity) {
			hosts = append(hosts, f.Entity)
		}
	}
	if len(hosts) == 0 {
		return nil
	}
	recent, err := e.src.Anomalies(ctx, now.Add(-suggestSpan), now.Add(time.Minute), nil, 5000)
	if err != nil {
		return err
	}
	bad := map[string]bool{}
	for _, a := range recent {
		if blockers[a.Kind] && a.Status != Dismissed && a.Severity != Low {
			bad[a.Entity], bad[detailText(a, "source")], bad[detailText(a, "peer")] = true, true, true
		}
	}
	for _, f := range found {
		if blockers[f.Kind] && f.Severity != Low {
			bad[f.Entity] = true
			for _, k := range []string{"source", "peer"} {
				if v, _ := f.Details[k].(string); v != "" {
					bad[v] = true
				}
			}
		}
	}
	hosts = slices.DeleteFunc(hosts, func(h string) bool { return bad[h] })
	traits, err := e.traitsOf(ctx, hosts[:min(len(hosts), suggestHosts)], now)
	if err != nil {
		return err
	}
	for i, f := range found {
		t, ok := traits[f.Entity]
		if !ok || !quiet(f) || surged(t.Targets) {
			continue
		}
		if role, _, _ := roleOf(t); role != "" && roleCovers(role, store.Anomaly{Kind: f.Kind, Details: f.detailsJSON()}) {
			found[i].Severity = Low
			found[i].Details["role"] = role
		}
	}
	return nil
}

// Suggest son günlerin kayıtlarından, normal işini yaptığı anlaşılan sunucular için istisna önerir.
func (e *Engine) Suggest(ctx context.Context) ([]Suggestion, error) {
	now := e.now().UTC()
	var rules []store.SecurityItem
	if e.Rules != nil {
		var err error
		if rules, err = e.Rules(ctx); err != nil {
			return nil, err
		}
	}
	quiet := map[string]bool{}
	for _, r := range rules {
		if r.Type == NoSuggest {
			quiet[r.Value] = true
		}
	}
	list, err := e.src.Anomalies(ctx, now.Add(-suggestSpan), now.Add(time.Minute), nil, 5000)
	if err != nil {
		return nil, err
	}
	by := map[string][]store.Anomaly{}
	var hosts []string
	for _, a := range list {
		if blockers[a.Kind] && a.Status != Dismissed && !(a.Kind == IntelContact && a.Severity == Low) {
			// Dış kaynaklı bulguda konu saldırgan, hedef ise yerel cihaz olabilir: ikisi de işaretlenir.
			for _, v := range []string{a.Entity, detailText(a, "source"), detailText(a, "peer")} {
				quiet[v] = true
			}
			continue
		}
		if a.Kind != Lateral && a.Kind != HostSweep && a.Kind != PortScan || a.Status == Dismissed || excepted(rules, a.Kind, a.Devid, a.Entity) {
			continue
		}
		if ip, err := netip.ParseAddr(a.Entity); err != nil || !ip.Unmap().IsPrivate() {
			continue
		}
		if by[a.Entity] == nil {
			hosts = append(hosts, a.Entity)
		}
		by[a.Entity] = append(by[a.Entity], a)
	}
	hosts = slices.DeleteFunc(hosts, func(h string) bool { return quiet[h] })
	sort.SliceStable(hosts, func(i, j int) bool { return len(by[hosts[i]]) > len(by[hosts[j]]) })
	hosts = hosts[:min(len(hosts), suggestHosts)]
	traits, err := e.traitsOf(ctx, hosts, now)
	if err != nil {
		return nil, err
	}
	out := []Suggestion{}
	for _, h := range hosts {
		t := traits[h]
		role, days, clients := roleOf(t)
		if role == "" || surged(t.Targets) {
			continue
		}
		s := Suggestion{Entity: h, Role: role, Days: days, Clients: clients}
		if len(t.Targets) > 0 {
			s.Targets = slices.Max(t.Targets)
		}
		n := map[string]int{}
		for _, a := range by[h] {
			if roleCovers(role, a) {
				n[a.Kind]++
				if a.LastSeen.After(s.Last) {
					s.Last = a.LastSeen
				}
			}
		}
		for _, k := range []string{Lateral, HostSweep, PortScan} {
			if n[k] > 0 {
				s.Kinds = append(s.Kinds, SuggestKind{k, n[k]})
			}
		}
		if len(s.Kinds) > 0 {
			out = append(out, s)
		}
	}
	again, err := e.repeats(ctx, rules, now)
	return append(out, again...), err
}

// repeats aynı konuda aynı türden bulguyu birkaç kez yanlış alarm sayan yöneticiye kalıcı istisna önerir.
func (e *Engine) repeats(ctx context.Context, rules []store.SecurityItem, now time.Time) ([]Suggestion, error) {
	list, err := e.src.Anomalies(ctx, now.Add(-repeatSpan), now.Add(time.Minute), nil, 5000)
	if err != nil {
		return nil, err
	}
	out := []Suggestion{}
	for _, a := range list {
		// Parola saldırısının konusu giriş noktasıdır: istisnası bütün saldırıları gizlerdi.
		if a.Status != Dismissed || a.Entity == "" || a.Kind == PasswordSpray || excepted(rules, a.Kind, a.Devid, a.Entity) ||
			slices.ContainsFunc(rules, func(r store.SecurityItem) bool { return r.Type == NoSuggest && r.Value == a.Entity }) {
			continue
		}
		i := slices.IndexFunc(out, func(s Suggestion) bool { return s.Entity == a.Entity && s.Kinds[0].Kind == a.Kind })
		if i < 0 {
			out = append(out, Suggestion{Entity: a.Entity, Role: RoleRepeat, Kinds: []SuggestKind{{Kind: a.Kind}}})
			i = len(out) - 1
		}
		out[i].Kinds[0].Count++
		if a.LastSeen.After(out[i].Last) {
			out[i].Last = a.LastSeen
		}
	}
	return slices.DeleteFunc(out, func(s Suggestion) bool { return s.Kinds[0].Count < repeatLeast }), nil
}

// traitsOf günlük davranışı okur. Ham log taraması pahalıdır, sonuç adres başına bir saat saklanır.
func (e *Engine) traitsOf(ctx context.Context, hosts []string, now time.Time) (map[string]store.HostTraits, error) {
	e.traitMu.Lock()
	defer e.traitMu.Unlock()
	out := map[string]store.HostTraits{}
	var ask []string
	for h, c := range e.traits {
		if now.Sub(c.at) >= traitTTL {
			delete(e.traits, h)
		}
	}
	for _, h := range hosts {
		if c, ok := e.traits[h]; ok {
			out[h] = c.t
		} else {
			ask = append(ask, h)
		}
	}
	if len(ask) == 0 {
		return out, nil
	}
	got, err := e.src.HostTraits(ctx, ask, now)
	if err != nil {
		return nil, err
	}
	if e.traits == nil {
		e.traits = map[string]traitEntry{}
	}
	for _, h := range ask {
		out[h] = got[h]
		e.traits[h] = traitEntry{got[h], now}
	}
	return out, nil
}

// Habit yerel bir cihazın son 7 gündeki alışılmış davranışıdır. Yalnız bilgidir, hiçbir bulguyu susturmaz.
type Habit struct {
	Entity, Role  string // Role boş: bilinen bir sunucu gibi davranmıyor
	Days          int
	Targets       uint64 // önceki günler dahil bir günde yoklanan en çok cihaz
	Today         uint64 // son 24 saatte yoklanan cihaz
	Clients       uint64
	Surged        bool     // son gün önceki günlerden belirgin yüksek
	Covered, Open []string // rolün açıklayabildiği ve açıklayamadığı bulgu türleri
}

// Habits adreslerin davranışını okur ve verilen bulguların hangilerini açıkladığını söyler. Son gün
// belirgin artmışsa rol hiçbir bulguyu açıklamaz. Anlatacak davranışı olmayan adres dönmez.
func (e *Engine) Habits(ctx context.Context, ips []string, list []store.Anomaly) ([]Habit, error) {
	traits, err := e.traitsOf(ctx, ips, e.now().UTC())
	if err != nil {
		return nil, err
	}
	out := []Habit{}
	for _, ip := range ips {
		t := traits[ip]
		h := Habit{Entity: ip, Surged: surged(t.Targets), Covered: []string{}, Open: []string{}}
		h.Role, h.Days, h.Clients = roleOf(t)
		if len(t.Targets) > 0 {
			h.Targets, h.Today = slices.Max(t.Targets), t.Targets[0]
		}
		if h.Role == "" && h.Targets == 0 {
			continue
		}
		for _, a := range list {
			if a.Entity == ip && (h.Role == "" || h.Surged || !roleCovers(h.Role, a)) && !slices.Contains(h.Open, a.Kind) {
				h.Open = append(h.Open, a.Kind)
			}
		}
		for _, a := range list { // bir türün tek bulgusu bile açıkta kaldıysa tür açıklanmış sayılmaz
			if a.Entity == ip && !slices.Contains(h.Open, a.Kind) && !slices.Contains(h.Covered, a.Kind) {
				h.Covered = append(h.Covered, a.Kind)
			}
		}
		out = append(out, h)
	}
	return out, nil
}
