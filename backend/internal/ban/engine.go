package ban

import (
	"cmp"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net"
	"net/netip"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/store"
)

const (
	every     = time.Minute
	lookback  = 2 * time.Hour       // bu süre içinde görülmüş bulgular değerlendirilir
	memory    = 90 * 24 * time.Hour // önceki banlar bu süre boyunca sayılır (artan süre)
	restAfter = 24 * time.Hour      // elle kaldırılan adres bu süre otomatik engellenmez
	contacted = 7 * 24 * time.Hour  // yerel cihazların bu süre içinde eriştiği dış adres korunur
	adminSeen = 30 * 24 * time.Hour // yönetici girişi yapılan yerel adres korunur
	knownFrom = 30 * 24 * time.Hour // bu süre içinde başarılı giriş yapılmış adres (ör. şube) parola saldırısından engellenmez
	knownTo   = 24 * time.Hour      // son günün girişi sayılmaz: saldırganın kendi girişi olabilir
	timeout   = 30 * time.Second

	attackLeast = 3                  // lookback içinde bu kadar ağır saldırı yineleme sayılır
	listedFails = 3                  // tehdit listesindeki adresin bu kadar hatalı girişi yeter
	netLeast    = 3                  // aynı /24 ağından bu kadar saldırgan çıkınca ağ engellenir
	netSpan     = 7 * 24 * time.Hour // ağın saldırganları bu süre içinde sayılır
	maxEffects  = 2000               // etkisi hesaplanan en çok engel (en yeniler)
)

// Adresin otomatik engellenmeme nedenleri.
const (
	WhyOff       = "off"       // kapsam kapalı
	WhyKind      = "kind"      // tür kapalı
	WhySeverity  = "severity"  // önem eşiğin altında
	WhyProtected = "protected" // asla engellenmeyecekler listesinde
	WhyContacted = "contacted" // yerel cihazlar bu adresle konuşuyor
	WhyKnown     = "known"     // adresten daha önce başarılı giriş yapılmış
	WhyReleased  = "released"  // yakın zamanda elle kaldırıldı
	WhyLimit     = "limit"     // sınır doldu
	WhyAsk       = "ask"       // karar yöneticinindir: iç cihaz ya da saldırgan olduğu kesin olmayan adres
)

// Hatalar API katmanında duruma eşlenir.
var (
	ErrNotFound  = errors.New("ban not found")
	ErrProtected = errors.New("address is on the never-ban list")
	ErrFull      = errors.New("ban list is full")
)

// Invalid geçersiz kullanıcı girdisidir.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// Store ban kayıtlarının deposudur; *store.BanStore uygular.
type Store interface {
	List(ctx context.Context, since time.Time) ([]store.Ban, error)
	Put(ctx context.Context, list ...store.Ban) error
}

// Source kararın dayandığı veridir; *store.Reader uygular.
type Source interface {
	Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]store.Anomaly, error)
	Contacted(ctx context.Context, ips []string, from time.Time) (map[string]bool, error)
	LoginSources(ctx context.Context, ips []string, from, to time.Time) (map[string]bool, error)
	AdminSources(ctx context.Context, from time.Time) ([]string, error)
	Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error)
	LoginFails(ctx context.Context, from, to time.Time, min int) ([]store.LoginFail, error)
	ContactedNets(ctx context.Context, nets []string, from time.Time) (map[string]bool, error)
	AttackSources(ctx context.Context, from time.Time, least, limit int) ([]store.AttackSource, error)
	BanEffects(ctx context.Context, since map[string]time.Time, now time.Time) (map[string]store.BanEffect, error)
}

// Candidate otomatik engellenmeyen, yöneticinin karar verebileceği adrestir.
type Candidate struct {
	IP, Scope, Kind, Severity, Devid, Incident, Why string
	Last                                            time.Time
}

// Pull FortiGate'in bir listeyi son çekişidir.
type Pull struct {
	At time.Time
	IP string
}

// Engine kuralları uygular ve listeleri üretir.
type Engine struct {
	Cfg   *conffile.File[Config]
	Store Store
	Src   Source
	Watch func(context.Context) ([]store.SecurityItem, error)
	// Incidents son günlerin ve sürenlerin olaylarıdır; boşsa olaylara bakılmaz.
	Incidents func(context.Context) ([]store.Incident, error)
	Intel     func() *intel.Set // tehdit listeleri; boşsa bakılmaz
	Extra     func() []string   // ek korunan adresler (AD ve DNS sunucuları)
	Now       func() time.Time
	Log       *slog.Logger

	mu     sync.Mutex // oku-değiştir-yaz
	pullMu sync.Mutex
	pulls  map[string]Pull
}

// Run hazır olunca her dakika kuralları uygular.
func (e *Engine) Run(ctx context.Context, ready func() bool) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		if ready() {
			if n, err := e.Apply(ctx); err != nil {
				e.Log.Warn("otomatik engelleme tamamlanamadı", "err", err)
			} else if n > 0 {
				e.Log.Info("adresler engel listesine alındı", "count", n)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func detail(a store.Anomaly, key string) string {
	var d map[string]any
	if json.Unmarshal([]byte(a.Details), &d) != nil {
		return ""
	}
	v, _ := d[key].(string)
	return v
}

type suspect struct {
	ip   netip.Addr
	last time.Time // son ihlal
}

// suspects bulgunun suçladığı adreslerdir. compromised_host hedefi alınmaz: DNS kayıtlarında hedef,
// zararlı sunucu değil kurumun DNS sunucusudur.
func suspects(a store.Anomaly) []suspect {
	in := []string{a.Entity}
	switch a.Kind {
	case anomaly.IntelInbound:
		return nil // konu, hedef alınan yerel sunucudur; suçlu değildir
	case anomaly.PasswordSpray:
		// Saldırı sürerken bırakmış adres yeniden engellenmesin diye her adresin kendi zamanı kullanılır.
		var out []suspect
		for s, t := range anomaly.Attackers(a.Details) {
			if ip, err := netip.ParseAddr(s); err == nil {
				out = append(out, suspect{ip.Unmap(), time.Unix(t, 0).UTC()})
			}
		}
		slices.SortFunc(out, func(a, b suspect) int { return cmp.Or(b.last.Compare(a.last), a.ip.Compare(b.ip)) })
		return out
	case anomaly.ThreatPassed:
		in = []string{detail(a, "source")}
	case anomaly.Beacon:
		in = append(in, detail(a, "target"))
	case anomaly.WatchlistHit:
		if detail(a, "direction") == "out" {
			in = append(in, detail(a, "peer"))
		}
	}
	var out []suspect
	for _, s := range in {
		if ip, err := netip.ParseAddr(s); err == nil {
			out = append(out, suspect{ip.Unmap(), a.LastSeen})
		}
	}
	return out
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// protected asla engellenmeyecek ağlardır: yöneticinin listesi, FortiGate'ler, bu sunucu,
// AD/DNS sunucuları ve yönetici girişi yapılan yerel adresler.
func (e *Engine) protected(ctx context.Context, c Config, now time.Time) ([]netip.Prefix, error) {
	list := slices.Clone(c.Allow)
	devs, err := e.Src.Devices(ctx, now)
	if err != nil {
		return nil, err
	}
	for _, d := range devs {
		list = append(list, d.SourceIP)
		// Bu sunucunun cihaza bakan adresi: bağlantı kurulmaz, yalnız yönlendirme tablosuna bakılır.
		if conn, err := net.Dial("udp", net.JoinHostPort(d.SourceIP, "9")); err == nil {
			if u, ok := conn.LocalAddr().(*net.UDPAddr); ok {
				list = append(list, u.IP.String())
			}
			_ = conn.Close()
		}
	}
	admins, err := e.Src.AdminSources(ctx, now.Add(-adminSeen))
	if err != nil {
		return nil, err
	}
	list = append(list, admins...)
	if e.Extra != nil {
		list = append(list, e.Extra()...)
	}
	var out []netip.Prefix
	for _, v := range list {
		if p, err := ParseNet(v); err == nil {
			out = append(out, p)
		}
	}
	return out, nil
}

func overlaps(list []netip.Prefix, p netip.Prefix) bool {
	return slices.ContainsFunc(list, func(x netip.Prefix) bool { return x.Overlaps(p) })
}

func covering(bans []store.Ban, now time.Time) []netip.Prefix {
	var out []netip.Prefix
	for _, b := range bans {
		if b.Active(now) {
			if p, err := ParseNet(b.IP); err == nil {
				out = append(out, p)
			}
		}
	}
	return out
}

// lead bir adresi engellemenin gerekçesidir.
type lead struct {
	suspect
	kind, severity, devid, incident string
	why                             string // doluysa kendiliğinden engellenmez
}

// banSeverity engel eşiğiyle karşılaştırılan önemdir. Yanıt alamayan dış tarama uyarı olarak düşük önemdedir, ama
// kaynağı kesin saldırgandır: engelleme eskisi gibi orta önemde değerlendirir.
func (x lead) banSeverity() string {
	if x.severity == anomaly.Low && scopeOf(x.ip) == Public && (x.kind == anomaly.PortScan || x.kind == anomaly.HostSweep) {
		return anomaly.Medium
	}
	return x.severity
}

// hostile: olayın dış adresi kesin olarak saldırgandır. Giriş bulgularındaki dış adres gezgin bir çalışanın,
// gönderim ve tehdit listesi bulgularındaki ise paylaşılan bir servisin olabilir; onlar yöneticiye sorulur.
var hostile = []string{anomaly.PortScan, anomaly.HostSweep, anomaly.BruteForce, anomaly.PasswordSpray, anomaly.ServiceBrute, anomaly.ThreatPassed, anomaly.IntelInbound, anomaly.WatchlistHit, anomaly.Beacon}

// leads son bulgular, açık olaylar ve yinelenen saldırılardan gerekçeleri çıkarır. Aynı adresin önce gelen
// gerekçesi gösterilir: iç cihazda olay, dış adreste bulgu öndedir.
func (e *Engine) leads(ctx context.Context, c Config, now time.Time) ([]lead, error) {
	list, err := e.Src.Anomalies(ctx, now.Add(-lookback), now.Add(time.Minute), nil, 500)
	if err != nil {
		return nil, err
	}
	list = slices.DeleteFunc(list, func(a store.Anomaly) bool { return a.Status != anomaly.Open && a.Status != anomaly.Ack })
	sort.SliceStable(list, func(i, j int) bool { return rank(list[i].Severity) > rank(list[j].Severity) })
	var open []store.Incident
	if c.Incidents && e.Incidents != nil {
		if open, err = e.Incidents(ctx); err != nil {
			return nil, err
		}
		open = slices.DeleteFunc(open, func(x store.Incident) bool { return x.Status == incident.Closed })
		sort.SliceStable(open, func(i, j int) bool { return rank(open[i].Severity) > rank(open[j].Severity) })
	}
	var listed func(netip.Addr) bool
	if e.Intel != nil {
		if set := e.Intel(); !set.Empty() {
			listed = func(ip netip.Addr) bool { _, ok := set.IP(ip); return ok }
		}
	}
	var local, out []lead
	for _, a := range list {
		for _, x := range suspects(a) {
			if x.last.Before(now.Add(-lookback)) {
				continue
			}
			if scope := scopeOf(x.ip); scope != "" && slices.Contains(Kinds[scope], a.Kind) {
				why := ""
				// Düzenli bağlantı tek başına kanıt değildir: hedef meşru bir bulut servisi olabilir. Listede
				// değilse yöneticiye sorulur; ağır bir olayın parçasıysa olay kuralı engeller.
				if a.Kind == anomaly.Beacon && scope == Public && (listed == nil || !listed(x.ip)) {
					why = WhyAsk
				}
				out = append(out, lead{suspect: x, kind: a.Kind, severity: a.Severity, devid: a.Devid, why: why})
			}
		}
	}
	for _, x := range open {
		devid := ""
		if len(x.Devids) > 0 {
			devid = x.Devids[0]
		}
		if rank(x.Severity) >= rank(c.Local.MinSeverity) {
			for _, k := range x.Actors {
				if ip, err := netip.ParseAddr(k); err == nil && scopeOf(ip.Unmap()) == Local {
					local = append(local, lead{suspect{ip.Unmap(), x.LastSeen}, ByIncident, x.Severity, devid, x.ID, WhyAsk})
				}
			}
		}
		if rank(x.Severity) < rank(anomaly.High) {
			continue
		}
		for _, a := range list { // olayın eski saldırganları değil, şu an görülenler
			if !slices.Contains(x.Anomalies, a.ID) {
				continue
			}
			for _, k := range incident.Addresses(a) {
				ip, err := netip.ParseAddr(k)
				if err != nil || scopeOf(ip.Unmap()) != Public {
					continue
				}
				why := ""
				if !slices.Contains(hostile, a.Kind) {
					why = WhyAsk
				}
				out = append(out, lead{suspect{ip.Unmap(), a.LastSeen}, ByIncident, x.Severity, a.Devid, x.ID, why})
			}
		}
	}
	if c.Attacks {
		src, err := e.Src.AttackSources(ctx, now.Add(-lookback), attackLeast, maxPerRun)
		if err != nil {
			return nil, err
		}
		for _, a := range src {
			if ip, err := netip.ParseAddr(a.IP); err == nil && scopeOf(ip.Unmap()) == Public {
				out = append(out, lead{suspect: suspect{ip.Unmap(), a.Last}, kind: ByAttacks, severity: a.Severity, devid: a.Devid})
			}
		}
	}
	if c.Intel && listed != nil {
		src, err := e.Src.AttackSources(ctx, now.Add(-lookback), 1, 5*maxPerRun)
		if err != nil {
			return nil, err
		}
		for _, a := range src {
			if ip, err := netip.ParseAddr(a.IP); err == nil && scopeOf(ip.Unmap()) == Public && listed(ip.Unmap()) {
				out = append(out, lead{suspect: suspect{ip.Unmap(), a.Last}, kind: ByIntel, severity: a.Severity, devid: a.Devid})
			}
		}
		fails, err := e.Src.LoginFails(ctx, now.Add(-lookback), now, listedFails)
		if err != nil {
			return nil, err
		}
		for _, f := range fails {
			if ip, err := netip.ParseAddr(f.Src); err == nil && scopeOf(ip.Unmap()) == Public && listed(ip.Unmap()) {
				out = append(out, lead{suspect: suspect{ip.Unmap(), f.Last}, kind: ByIntel, severity: anomaly.Medium, devid: f.Devid})
			}
		}
	}
	return append(local, out...), nil
}

// evaluate gerekçelerden açılacak banları ve elle karar bekleyen adresleri çıkarır.
func (e *Engine) evaluate(ctx context.Context, c Config, bans []store.Ban, now time.Time) ([]store.Ban, []Candidate, error) {
	list, err := e.leads(ctx, c, now)
	if err != nil {
		return nil, nil, err
	}
	guard, err := e.protected(ctx, c, now)
	if err != nil {
		return nil, nil, err
	}
	// Parola saldırısının, olayın ya da yinelenen saldırının adresi kurumun şubesi ya da çalışanı olabilir.
	guess := []string{anomaly.PasswordSpray, anomaly.BruteForce, anomaly.ServiceBrute, ByIncident, ByAttacks, ByIntel}
	var outside, guessed []string
	for _, x := range list {
		if scopeOf(x.ip) == Public {
			outside = append(outside, x.ip.String())
			if slices.Contains(guess, x.kind) {
				guessed = append(guessed, x.ip.String())
			}
		}
	}
	talks, err := e.Src.Contacted(ctx, outside, now.Add(-contacted))
	if err != nil {
		return nil, nil, err
	}
	known, err := e.Src.LoginSources(ctx, guessed, now.Add(-knownFrom), now.Add(-knownTo))
	if err != nil {
		return nil, nil, err
	}
	covered, active := covering(bans, now), 0
	past := map[string][]store.Ban{}
	for _, b := range bans {
		if b.Active(now) {
			active++
		}
		past[b.IP] = append(past[b.IP], b)
	}
	var add []store.Ban
	wait := map[string]Candidate{}
	done := map[string]bool{}
	for _, x := range list {
		scope, key := scopeOf(x.ip), x.ip.String()
		p := netip.PrefixFrom(x.ip, x.ip.BitLen())
		if done[key] || overlaps(covered, p) {
			continue
		}
		rule := c.Public
		if scope == Local {
			rule = c.Local
		}
		byKind := x.kind != ByIncident && x.kind != ByAttacks && x.kind != ByIntel
		level, ended, released := 1, time.Time{}, time.Time{}
		for _, b := range past[key] {
			if b.Source == "auto" && b.CreatedAt.After(now.Add(-memory)) {
				level++
			}
			if t := b.End(now); t.After(ended) {
				ended = t
			}
			if b.ReleasedAt.After(released) {
				released = b.ReleasedAt
			}
		}
		why := ""
		switch {
		case overlaps(guard, p):
			why = WhyProtected
		case x.why != "":
			if !released.IsZero() && now.Sub(released) < restAfter {
				continue // yönetici az önce kaldırdı, yeniden sorulmaz
			}
			why = x.why
		case !rule.Enabled:
			why = WhyOff
		case byKind && !slices.Contains(rule.Kinds, x.kind):
			why = WhyKind
		case byKind && rank(x.banSeverity()) < rank(rule.MinSeverity):
			why = WhySeverity
		case talks[key] && x.kind != anomaly.Beacon && x.kind != anomaly.WatchlistHit && x.kind != anomaly.ThreatPassed:
			why = WhyContacted
		case known[key] && slices.Contains(guess, x.kind):
			why = WhyKnown
		case !released.IsZero() && now.Sub(released) < restAfter:
			why = WhyReleased
		case !ended.IsZero() && !x.last.After(ended):
			continue // ban bittikten sonra yeni bir ihlal yok
		case active+len(add) >= maxActive || len(add) >= maxPerRun:
			why = WhyLimit
		}
		if why != "" {
			if _, ok := wait[key]; !ok {
				wait[key] = Candidate{IP: key, Scope: scope, Kind: x.kind, Severity: x.severity, Devid: x.devid, Incident: x.incident, Why: why, Last: x.last}
			}
			continue
		}
		done[key] = true
		delete(wait, key)
		b := store.Ban{ID: newID(), IP: key, Scope: scope, Source: "auto", Kind: x.kind, Severity: x.severity, Devid: x.devid, Incident: x.incident, Level: uint8(min(level, 255)), CreatedAt: now}
		if h := c.Steps[min(level, len(c.Steps))-1]; h > 0 {
			b.ExpiresAt = now.Add(time.Duration(h) * time.Hour)
		}
		add = append(add, b)
	}
	if c.Networks && c.Public.Enabled {
		if add, err = e.networks(ctx, c, bans, add, guard, now); err != nil {
			return nil, nil, err
		}
	}
	out := slices.Collect(maps.Values(wait))
	slices.SortFunc(out, func(a, b Candidate) int {
		return cmp.Or(rank(b.Severity)-rank(a.Severity), b.Last.Compare(a.Last), cmp.Compare(a.IP, b.IP))
	})
	return add, out, nil
}

// networks aynı /24 ağından son günlerde en az netLeast saldırgan çıktıysa, yeni saldırganların yerine ağı engeller:
// saldırgan adres değiştirerek engelden kaçar. Yerel cihazların konuştuğu, giriş yapılmış ya da korunan ağa dokunulmaz.
func (e *Engine) networks(ctx context.Context, c Config, bans, add []store.Ban, guard []netip.Prefix, now time.Time) ([]store.Ban, error) {
	netOf := func(ip string) string {
		if a, err := netip.ParseAddr(ip); err == nil && a.Is4() && scopeOf(a) == Public {
			return netip.PrefixFrom(a, 24).Masked().String()
		}
		return ""
	}
	seen, calm, past := map[string]map[string]bool{}, map[string]bool{}, map[string][]store.Ban{}
	for _, b := range slices.Concat(bans, add) {
		if strings.HasSuffix(b.IP, "/24") {
			past[b.IP] = append(past[b.IP], b)
			if b.Active(now) || !b.ReleasedAt.IsZero() && now.Sub(b.ReleasedAt) < netSpan {
				calm[b.IP] = true // zaten engelli ya da yönetici kaldırdı
			}
			continue
		}
		n := netOf(b.IP)
		if n != "" && !b.ReleasedAt.IsZero() && now.Sub(b.ReleasedAt) < netSpan {
			calm[n] = true // yöneticinin izin verdiği adres ağ engeliyle geri gelmemelidir
		}
		if n != "" && b.Source == "auto" && b.ReleasedAt.IsZero() && b.CreatedAt.After(now.Add(-netSpan)) {
			if seen[n] == nil {
				seen[n] = map[string]bool{}
			}
			seen[n][b.IP] = true
		}
	}
	var nets []string
	for _, b := range add { // ağ, ancak şu an yeni bir saldırgan çıkarınca değerlendirilir
		n := netOf(b.IP)
		if n == "" || calm[n] || len(seen[n]) < netLeast || slices.Contains(nets, n) || overlaps(guard, netip.MustParsePrefix(n)) {
			continue
		}
		nets = append(nets, n)
	}
	if len(nets) == 0 {
		return add, nil
	}
	used, err := e.Src.ContactedNets(ctx, nets, now.Add(-contacted))
	if err != nil {
		return nil, err
	}
	for _, n := range nets {
		if used[n] {
			continue
		}
		level := 1
		for _, b := range past[n] {
			if b.Source == "auto" && b.CreatedAt.After(now.Add(-memory)) {
				level++
			}
		}
		x := store.Ban{ID: newID(), IP: n, Scope: Public, Source: "auto", Kind: ByNetwork, CreatedAt: now}
		add = slices.DeleteFunc(add, func(b store.Ban) bool {
			if netOf(b.IP) != n {
				return false
			}
			if rank(b.Severity) > rank(x.Severity) {
				x.Severity = b.Severity
			}
			x.Devid, level = b.Devid, max(level, int(b.Level)) // ağ, en inatçı adresinin süresiyle başlar
			return true
		})
		x.Level = uint8(min(level, 255))
		if h := c.Steps[min(level, len(c.Steps))-1]; h > 0 {
			x.ExpiresAt = now.Add(time.Duration(h) * time.Hour)
		}
		add = append(add, x)
	}
	return add, nil
}

// Banned şu an engelli ağlardır.
func (e *Engine) Banned(ctx context.Context) ([]netip.Prefix, error) {
	now := e.now()
	bans, err := e.Store.List(ctx, now)
	return covering(bans, now), err
}

func (e *Engine) now() time.Time { return e.Now().UTC().Truncate(time.Millisecond) }

// Apply kuralları bir kez uygular ve açılan ban sayısını verir.
func (e *Engine) Apply(ctx context.Context) (int, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	c, err := e.Cfg.Load()
	if err != nil {
		return 0, err
	}
	if !c.Public.Enabled && !c.Local.Enabled {
		return 0, nil
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	bans, err := e.Store.List(ctx, now.Add(-memory))
	if err != nil {
		return 0, err
	}
	add, _, err := e.evaluate(ctx, c, bans, now)
	if err != nil {
		return 0, err
	}
	return len(add), e.Store.Put(ctx, add...)
}

// State etkin ve geçmiş banlarla karar bekleyen adresleri verir.
func (e *Engine) State(ctx context.Context) ([]store.Ban, []Candidate, error) {
	c, err := e.Cfg.Load()
	if err != nil {
		return nil, nil, err
	}
	now := e.now()
	bans, err := e.Store.List(ctx, now.Add(-memory))
	if err != nil {
		return nil, nil, err
	}
	_, wait, err := e.evaluate(ctx, c, bans, now)
	return bans, wait, err
}

// Add adresleri elle engeller; hours 0 kalıcıdır. Zaten engelli adresin süresi yeni süreyle değişir.
func (e *Engine) Add(ctx context.Context, ips []string, hours int, note, by string) (int, error) {
	if len(ips) == 0 || len(ips) > maxPerPost {
		return 0, Invalid(fmt.Sprintf("send 1-%d addresses", maxPerPost))
	}
	if hours < 0 || hours > maxHours {
		return 0, Invalid("duration must be 0-8760 hours")
	}
	c, err := e.Cfg.Load()
	if err != nil {
		return 0, err
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	guard, err := e.protected(ctx, c, now)
	if err != nil {
		return 0, err
	}
	bans, err := e.Store.List(ctx, now.Add(-memory))
	if err != nil {
		return 0, err
	}
	active := 0
	cur := map[string]store.Ban{}
	for _, b := range bans {
		if b.Active(now) {
			active++
			cur[b.IP] = b
		}
	}
	var put []store.Ban
	seen := map[string]bool{}
	for _, v := range ips {
		p, err := ParseNet(v)
		if err != nil {
			return 0, err
		}
		scope := scopeOf(p.Addr())
		if scope == "" || p.Addr().Is4() && p.Bits() < 16 || p.Addr().Is6() && p.Bits() < 32 {
			return 0, Invalid("network is too large or cannot be banned")
		}
		if overlaps(guard, p) {
			return 0, fmt.Errorf("%w: %s", ErrProtected, text(p))
		}
		ip := text(p)
		if seen[ip] {
			continue
		}
		seen[ip] = true
		b, ok := cur[ip]
		if !ok {
			b = store.Ban{ID: newID(), IP: ip, Scope: scope, CreatedAt: now}
			active++
		}
		b.Source, b.Note, b.CreatedBy, b.ExpiresAt = "manual", note, by, time.Time{}
		if hours > 0 {
			b.ExpiresAt = now.Add(time.Duration(hours) * time.Hour)
		}
		put = append(put, b)
	}
	if active > maxActive {
		return 0, ErrFull
	}
	return len(put), e.Store.Put(ctx, put...)
}

// Release banı kaldırır; adres restAfter boyunca otomatik engellenmez.
func (e *Engine) Release(ctx context.Context, id, by string) (store.Ban, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.now()
	bans, err := e.Store.List(ctx, now.Add(-memory))
	if err != nil {
		return store.Ban{}, err
	}
	for _, b := range bans {
		if b.ID == id && b.Active(now) {
			b.ReleasedAt, b.ReleasedBy = now, by
			return b, e.Store.Put(ctx, b)
		}
	}
	return store.Ban{}, ErrNotFound
}

// Feeds sunulan liste adlarıdır.
var Feeds = []string{"public", "local", "domains"}

// Feed FortiGate'in okuyacağı satırlardır. Hata, boş liste sanılmamalıdır: FortiGate boş listeyi
// geçerli sayıp bütün engelleri kaldırır, hatada ise son listeyi korur.
func (e *Engine) Feed(ctx context.Context, name string) ([]string, error) {
	c, err := e.Cfg.Load()
	if err != nil {
		return nil, err
	}
	now := e.now()
	var watch []store.SecurityItem
	if e.Watch != nil && (c.IncludeWatch || name == "domains") {
		if watch, err = e.Watch(ctx); err != nil {
			return nil, err
		}
	}
	set := map[string]bool{}
	if name == "domains" {
		for _, w := range watch {
			if _, err := ParseNet(w.Value); w.Type == anomaly.Watch && err != nil {
				set[w.Value], set["*."+w.Value] = true, true
			}
		}
	} else {
		guard, err := e.protected(ctx, c, now)
		if err != nil {
			return nil, err
		}
		bans, err := e.Store.List(ctx, now.Add(-memory))
		if err != nil {
			return nil, err
		}
		for _, b := range bans {
			// Sonradan korunan adres listeden hemen düşer.
			if p, err := ParseNet(b.IP); err == nil && b.Scope == name && b.Active(now) && !overlaps(guard, p) {
				set[b.IP] = true
			}
		}
		for _, w := range watch {
			if p, err := ParseNet(w.Value); err == nil && w.Type == anomaly.Watch && scopeOf(p.Addr()) == name && !overlaps(guard, p) {
				set[text(p)] = true
			}
		}
	}
	out := make([]string, 0, len(set))
	for v := range set {
		out = append(out, v)
	}
	sort.Strings(out)
	return out, nil
}

func hash(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// NewToken FortiGate'in kullanacağı parolayı üretir; yalnız özeti saklanır, eskisi geçersiz olur.
func (e *Engine) NewToken() (string, error) {
	b := make([]byte, 16)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	tok := hex.EncodeToString(b)
	_, err := e.Cfg.Update(func(c *Config) error { c.FeedHash = hash(tok); return nil })
	return tok, err
}

// FeedUser listeyi çeken FortiGate'in kullanıcı adıdır.
const FeedUser = "fortigate"

// Allowed liste isteğinin kimliğini denetler.
func (e *Engine) Allowed(user, token string) bool {
	c, err := e.Cfg.Load()
	return err == nil && c.FeedHash != "" && user == FeedUser && subtle.ConstantTimeCompare([]byte(hash(token)), []byte(c.FeedHash)) == 1
}

// Pulled başarılı bir liste çekişini kaydeder.
func (e *Engine) Pulled(feed, ip string) {
	e.pullMu.Lock()
	defer e.pullMu.Unlock()
	if e.pulls == nil {
		e.pulls = map[string]Pull{}
	}
	e.pulls[feed] = Pull{e.Now().UTC(), strings.TrimSpace(ip)}
}

// Pulls listelerin son çekilişleridir (API açılışından beri).
func (e *Engine) Pulls() map[string]Pull {
	e.pullMu.Lock()
	defer e.pullMu.Unlock()
	out := map[string]Pull{}
	for k, v := range e.pulls {
		out[k] = v
	}
	return out
}

// Guard asla engellenmeyecek ağları ve şu an engelli olanları verir.
func (e *Engine) Guard(ctx context.Context) (safe, banned []netip.Prefix, err error) {
	c, err := e.Cfg.Load()
	if err != nil {
		return nil, nil, err
	}
	now := e.now()
	if safe, err = e.protected(ctx, c, now); err != nil {
		return nil, nil, err
	}
	bans, err := e.Store.List(ctx, now)
	return safe, covering(bans, now), err
}

// Suspects bulgunun suçladığı adreslerdir.
func Suspects(a store.Anomaly) []netip.Addr {
	var out []netip.Addr
	for _, s := range suspects(a) {
		out = append(out, s.ip)
	}
	return out
}

// Effects etkin engellerin açıldıktan sonraki etkisini ban kimliğine göre verir. Ağ (CIDR) engelleri yoktur.
func (e *Engine) Effects(ctx context.Context) (map[string]store.BanEffect, error) {
	now := e.now()
	bans, err := e.Store.List(ctx, now)
	if err != nil {
		return nil, err
	}
	since, ids := map[string]time.Time{}, map[string]string{}
	for _, b := range bans {
		if _, err := netip.ParseAddr(b.IP); err == nil && b.Active(now) && len(since) < maxEffects {
			since[b.IP], ids[b.IP] = b.CreatedAt, b.ID
		}
	}
	got, err := e.Src.BanEffects(ctx, since, now)
	if err != nil {
		return nil, err
	}
	out := make(map[string]store.BanEffect, len(ids))
	for ip, id := range ids {
		out[id] = got[ip] // kaydı olmayan adres de listelenir: engelden sonra hiç görülmedi
	}
	return out, nil
}
