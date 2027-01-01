package alerts

import (
	"context"
	"fmt"
	"log/slog"
	"net/netip"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// Cooldown etkin bir uyarının yeniden gönderilme aralığıdır.
const Cooldown = 60 * time.Minute

const threatWindow = 5 * time.Minute

// queryTimeout bir kuralın ClickHouse sorguları için üst süredir.
const queryTimeout = 15 * time.Second

// Source değerlendiricinin okuduğu veri kaynağıdır (store.Reader karşılar).
type Source interface {
	Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error)
	System(ctx context.Context, now time.Time) (store.SystemInfo, error)
	ThreatCount(ctx context.Context, since time.Time) (uint64, error)
	UnknownSenders(ctx context.Context) ([]model.UnknownSender, error)
	CountLogs(ctx context.Context, f query.Filter) (uint64, bool, error)
	OpenAnomalies(ctx context.Context) ([]store.Anomaly, error)
}

// searchPrefix arama kuralı anahtarlarının önekidir (search:<id>).
const searchPrefix = "search:"

// active etkin bir koşuldur. title akışta görünür (İngilizce; panel kendi dilinde yazar), msg ve detail
// gönderilen mesajdır.
type active struct {
	title, msg, detail string
	text               func(context.Context) (msg, detail string) // doluysa metin ancak gönderilecekken kurulur
}

type sysResult struct {
	si  store.SystemInfo
	err error
}

// FeedMax uyarı akışında tutulan en fazla olay sayısıdır.
const FeedMax = 100

// FeedEvent uyarı akışındaki tek bir FIRING/RESOLVED olayıdır.
type FeedEvent struct {
	Key   string    `json:"key"`
	Rule  string    `json:"rule"`
	Title string    `json:"title"`
	State string    `json:"state"` // firing | resolved
	At    time.Time `json:"at"`
	// Incident yalnız olay satırlarında doludur; panel başlığı bundan yazar.
	Incident *FeedIncident `json:"incident,omitempty"`
}

// Feed etkin uyarılar ve son olaylardır (en yeni başta).
type Feed struct {
	Active []FeedEvent `json:"active"`
	Events []FeedEvent `json:"events"`
}

type alertState struct {
	title    string
	msg      string
	lastSent time.Time
}

// Evaluator kuralları değerlendirir ve bildirim gönderir.
type Evaluator struct {
	src       Source
	load      func() Config
	notifiers func(Config) []Notifier
	now       func() time.Time
	log       *slog.Logger

	state        map[string]alertState
	lastResolved map[string]time.Time // anahtar -> son RESOLVED zamanı (flap sönümleme)
	sys          *sysResult           // yalnız bir Tick içinde geçerli
	unknownSeen  map[string]bool      // nil: henüz taban çizgisi alınmadı
	lang         string               // yalnız bir Tick içinde geçerli

	// Incidents olay bildirimlerinin kaynağıdır; Run'dan önce atanır (nil: olay bildirimi yok).
	Incidents *Incidents
	covered   map[string]bool // bildirilen bir olaya giren anomaliler: ayrıca bildirilmez
	unsent    map[string]bool // akışa yazılmış ama gönderilememiş olaylar

	feedMu     sync.Mutex
	feedActive map[string]FeedEvent // anahtar -> ilk FIRING olayı
	feedEvents []FeedEvent          // en yeni başta, en çok FeedMax
}

// NewEvaluator değerlendirici kurar.
func NewEvaluator(src Source, load func() Config, notifiers func(Config) []Notifier, now func() time.Time, log *slog.Logger) *Evaluator {
	if log == nil {
		log = slog.Default()
	}
	return &Evaluator{src: src, load: load, notifiers: notifiers, now: now, log: log, state: map[string]alertState{}, lastResolved: map[string]time.Time{}, feedActive: map[string]FeedEvent{}}
}

// Feed uyarı akışının anlık kopyasını döndürür; eşzamanlı çağrılabilir.
func (e *Evaluator) Feed() Feed {
	e.feedMu.Lock()
	defer e.feedMu.Unlock()
	f := Feed{Active: make([]FeedEvent, 0, len(e.feedActive)), Events: append([]FeedEvent{}, e.feedEvents...)}
	for _, ev := range e.feedActive {
		f.Active = append(f.Active, ev)
	}
	sort.Slice(f.Active, func(i, j int) bool {
		if !f.Active[i].At.Equal(f.Active[j].At) {
			return f.Active[i].At.After(f.Active[j].At)
		}
		return f.Active[i].Key < f.Active[j].Key
	})
	return f
}

func (e *Evaluator) feedHas(key string) bool {
	e.feedMu.Lock()
	defer e.feedMu.Unlock()
	_, ok := e.feedActive[key]
	return ok
}

func (e *Evaluator) feedTitle(key string) string {
	e.feedMu.Lock()
	defer e.feedMu.Unlock()
	return e.feedActive[key].Title
}

// resolvable kuralın durumdaki ve akışta etkin anahtarlarını sıralı verir.
func (e *Evaluator) resolvable(id string) []string {
	set := map[string]bool{}
	for _, k := range e.ruleKeys(id) {
		set[k] = true
	}
	e.feedMu.Lock()
	for k := range e.feedActive {
		if k == id || strings.HasPrefix(k, id+":") {
			set[k] = true
		}
	}
	e.feedMu.Unlock()
	ks := make([]string, 0, len(set))
	for k := range set {
		ks = append(ks, k)
	}
	sort.Strings(ks)
	return ks
}

// record gönderilmiş bir FIRING/RESOLVED kararını akışa yazar.
// track true ise anahtar etkin listesine girer (firing) veya çıkar (resolved).
func (e *Evaluator) record(ev FeedEvent, track bool) {
	e.feedMu.Lock()
	defer e.feedMu.Unlock()
	e.feedEvents = append([]FeedEvent{ev}, e.feedEvents...)
	if len(e.feedEvents) > FeedMax {
		e.feedEvents = e.feedEvents[:FeedMax]
	}
	if !track {
		return
	}
	if ev.State == "resolved" {
		delete(e.feedActive, ev.Key)
	} else if _, ok := e.feedActive[ev.Key]; !ok {
		e.feedActive[ev.Key] = ev
	}
}

// Run her every'de bir ready() true ise Tick çalıştırır; ctx bitince döner.
func (e *Evaluator) Run(ctx context.Context, every time.Duration, ready func() bool) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if ready == nil || ready() {
				e.Tick(ctx)
			}
		}
	}
}

// Tick tek bir değerlendirme yapar.
func (e *Evaluator) Tick(ctx context.Context) {
	cfg := e.load()
	now := e.now()
	ns := e.notifiers(cfg)
	e.sys, e.lang = nil, cfg.Lang
	defer func() { e.sys = nil }()
	for k, at := range e.lastResolved {
		if now.Sub(at) >= Cooldown {
			delete(e.lastResolved, k)
		}
	}

	e.tickIncidents(ctx, cfg, now, ns)

	// Kural başına etkin koşullar; sorgusu hata veren kural atlanır (durumu korunur).
	for _, id := range ruleIDs {
		if id == RuleIncident {
			continue // tickIncidents
		}
		rule, ok := cfg.Rules[id]
		if !ok || !rule.Enabled {
			e.dropRule(id)
			if id == RuleUnknownSender {
				e.unknownSeen = nil
			}
			continue
		}
		if id == RuleUnknownSender {
			e.tickUnknown(ctx, now, ns)
			continue
		}
		qctx, cancel := context.WithTimeout(ctx, queryTimeout)
		act, err := e.conditions(qctx, id, rule, now)
		cancel()
		if err != nil {
			e.log.Warn("uyarı kuralı değerlendirilemedi", "rule", id, "err", err)
			continue
		}
		e.apply(ctx, id, act, now, ns)
	}
	e.tickSearch(ctx, cfg, now, ns)
}

// tickSearch arama kurallarını değerlendirir. Ayrıştırılamayan sorgu, hata veya zaman aşımı
// (ok=false) olan kural atlanır ve durumu korunur; kaldırılan/kapatılan kuralın durumu
// bildirimsiz silinir.
func (e *Evaluator) tickSearch(ctx context.Context, cfg Config, now time.Time, ns []Notifier) {
	live := map[string]bool{}
	for _, r := range cfg.SearchRules {
		if r.Enabled {
			live[searchPrefix+r.ID] = true
		}
	}
	for _, id := range e.searchIDs() {
		if !live[id] {
			e.dropRule(id)
		}
	}
	for _, r := range cfg.SearchRules {
		if !r.Enabled {
			continue
		}
		id := searchPrefix + r.ID
		v, err := url.ParseQuery(r.Query)
		if err != nil {
			e.log.Warn("search rule skipped: query unparsable", "rule", id, "err", err)
			continue
		}
		v.Set("from", strconv.FormatInt(now.Add(-time.Duration(r.WindowMin)*time.Minute).UnixMilli(), 10))
		v.Set("to", strconv.FormatInt(now.UnixMilli(), 10))
		f, err := query.Parse(v, now)
		if err != nil {
			e.log.Warn("search rule skipped: query invalid", "rule", id, "err", err)
			continue
		}
		qctx, cancel := context.WithTimeout(ctx, queryTimeout)
		n, ok, err := e.src.CountLogs(qctx, f)
		cancel()
		if err != nil {
			e.log.Warn("search rule could not be evaluated", "rule", id, "err", err)
			continue
		}
		if !ok {
			e.log.Warn("search rule count timed out, keeping state", "rule", id)
			continue
		}
		act := map[string]active{}
		if n >= uint64(r.Threshold) {
			act[id] = active{
				title:  fmt.Sprintf("Search %q: %d logs in %d min", r.Name, n, r.WindowMin),
				msg:    e.say("Arama %q: %[3]d dk içinde %[2]d log", "Search %q: %d logs in %d min", r.Name, n, r.WindowMin),
				detail: r.Query,
			}
		}
		e.apply(ctx, id, act, now, ns)
	}
}

// searchIDs durumda, akışta veya sönümlemede izlenen arama kuralı kimliklerini verir.
func (e *Evaluator) searchIDs() []string {
	set := map[string]bool{}
	for k := range e.state {
		set[ruleOf(k)] = true
	}
	for k := range e.lastResolved {
		set[ruleOf(k)] = true
	}
	e.feedMu.Lock()
	for k := range e.feedActive {
		set[ruleOf(k)] = true
	}
	e.feedMu.Unlock()
	delete(set, "")
	ids := make([]string, 0, len(set))
	for k := range set {
		ids = append(ids, k)
	}
	sort.Strings(ids)
	return ids
}

// ruleOf search:<id> anahtarı için kural kimliğini, diğerleri için "" verir.
func ruleOf(key string) string {
	if strings.HasPrefix(key, searchPrefix) {
		return key
	}
	return ""
}

// anomalySubject bildirimi birleştiren konudur: aynı dış adresin birkaç cihazdaki aynı bulgusu tek
// uyarıdır. İç adresler şubelerde tekrar edebildiği için her cihazda ayrı kalır.
func anomalySubject(a store.Anomaly) string {
	if ip, err := netip.ParseAddr(a.Entity); err == nil && ip.IsGlobalUnicast() && !ip.IsPrivate() {
		return ip.String()
	}
	return a.ID
}

// system bir Tick içinde System sorgusunu bir kez çalıştırır.
func (e *Evaluator) system(ctx context.Context, now time.Time) (store.SystemInfo, error) {
	if e.sys == nil {
		si, err := e.src.System(ctx, now)
		e.sys = &sysResult{si: si, err: err}
	}
	return e.sys.si, e.sys.err
}

func (e *Evaluator) conditions(ctx context.Context, id string, rule Rule, now time.Time) (map[string]active, error) {
	out := map[string]active{}
	switch id {
	case RuleDeviceSilent:
		devs, err := e.src.Devices(ctx, now)
		if err != nil {
			return nil, err
		}
		limit := time.Duration(rule.Threshold) * time.Minute
		for _, d := range devs {
			if d.Status == "blocked" || d.LastSeen.Unix() <= 0 {
				continue
			}
			if age := now.Sub(d.LastSeen); age > limit {
				name := d.Devname
				if name == "" {
					name = d.Devid
				}
				out[id+":"+d.Devid] = active{
					title:  fmt.Sprintf("Device %s silent for %d min", name, int(age.Minutes())),
					msg:    e.say("%s cihazından %d dakikadır log gelmiyor", "Device %s silent for %d min", name, int(age.Minutes())),
					detail: e.say("Son log %s UTC (kaynak %s).", "Last log at %s UTC (source %s).", d.LastSeen.UTC().Format("2006-01-02 15:04:05"), d.SourceIP),
				}
			}
		}
	case RuleCollectorDown:
		si, err := e.system(ctx, now)
		if err != nil {
			return nil, err
		}
		if !si.CollectorAlive {
			detail := e.say("Log toplayıcıdan hiç yanıt alınmadı.", "No collector heartbeat recorded.")
			if !si.CollectorLast.IsZero() {
				detail = e.say("Son yanıt %s UTC.", "Last heartbeat at %s UTC.", si.CollectorLast.UTC().Format("2006-01-02 15:04:05"))
			}
			out[id] = active{title: "Collector is down", msg: e.say("Log toplayıcı durdu", "Collector is down"), detail: detail}
		}
	case RuleDiskLow:
		si, err := e.system(ctx, now)
		if err != nil {
			return nil, err
		}
		if si.DaysLeft > 0 && si.DaysLeft < float64(rule.Threshold) {
			out[id] = active{
				title:  fmt.Sprintf("Disk full in ~%.1f days", si.DaysLeft),
				msg:    e.say("Disk yaklaşık %.1f günde dolacak", "Disk full in ~%.1f days", si.DaysLeft),
				detail: e.say("Boş alan %d / %d bayt; eşik %d gün.", "Free %d of %d bytes; threshold %d days.", si.DiskFree, si.DiskTotal, rule.Threshold),
			}
		}
	case RuleAnomaly:
		list, err := e.src.OpenAnomalies(ctx)
		if err != nil {
			return nil, err
		}
		groups := map[string][]store.Anomaly{}
		for _, a := range list {
			key := id + ":" + a.Kind + ":" + anomalySubject(a)
			if e.covered[a.ID] {
				if _, ok := groups[key]; !ok {
					groups[key] = nil
				}
				continue
			}
			groups[key] = append(groups[key], a)
		}
		for key, g := range groups {
			if len(g) == 0 { // hepsi bildirilen bir olayda: "düzeldi" denmeden bırakılır
				e.forget(key)
				continue
			}
			a := g[0]
			on := a.Entity
			if on == "" {
				on = a.Devid
			}
			// Panel anahtardaki türü çevirir: anomaly:<tür>:<konu>.
			c := active{
				title:  fmt.Sprintf("Anomaly %s: %s", a.Kind, on),
				detail: fmt.Sprintf("Severity %s, observed %.0f, expected %.0f, device %s, since %s UTC.", a.Severity, a.Observed, a.Expected, a.Devid, a.FirstSeen.UTC().Format("2006-01-02 15:04")),
			}
			c.msg = c.title
			if e.Incidents != nil {
				c.text = func(ctx context.Context) (string, string) { return e.Incidents.Text.AnomalyNotice(ctx, g, e.lang) }
			}
			out[key] = c
		}
	case RuleThreatSpike:
		n, err := e.src.ThreatCount(ctx, now.Add(-threatWindow))
		if err != nil {
			return nil, err
		}
		if n > uint64(rule.Threshold) {
			out[id] = active{
				title:  fmt.Sprintf("Attack spike: %d in 5 min", n),
				msg:    e.say("Saldırı artışı: 5 dakikada %d", "Attack spike: %d in 5 min", n),
				detail: e.say("IPS, antivirüs, anomali ve WAF olayları 5 dakikada %d eşiğini aştı.", "IPS, antivirus, anomaly and WAF events exceed the threshold of %d per 5 min.", rule.Threshold),
			}
		}
	}
	return out, nil
}

// apply bir kuralın etkin koşullarını duruma uygular: firing, cooldown, resolved.
func (e *Evaluator) apply(ctx context.Context, id string, act map[string]active, now time.Time, ns []Notifier) {
	rule := id // akışta görünen kural adı
	if strings.HasPrefix(id, searchPrefix) {
		rule = "search"
	}
	for key, a := range act {
		st, firing := e.state[key]
		// Akış güncel durumu gösterir: bildirim cooldown'ı akışı engellemez.
		// Yeniden denenen (gönderilemeyen) anahtar zaten etkindir; tekrar yazılmaz.
		if !firing && !e.feedHas(key) {
			e.record(FeedEvent{Key: key, Rule: rule, Title: a.title, State: "firing", At: now}, true)
		}
		if firing && now.Sub(st.lastSent) < Cooldown {
			continue
		}
		if at, ok := e.lastResolved[key]; !firing && ok && now.Sub(at) < Cooldown {
			continue // RESOLVED sonrası cooldown: salınan koşul fırtına yaratmasın
		}
		if a.text != nil {
			a.msg, a.detail = a.text(ctx)
		}
		title, msg := a.title, a.msg
		if firing {
			title, msg = st.title, st.msg // çözüldü mesajı için ilk başlık korunur
		}
		sent := e.send(ctx, ns, e.firing()+a.msg+"\n"+a.detail)
		if sent || len(ns) == 0 { // bildirici yoksa yeniden deneme fırtınası olmasın
			e.state[key] = alertState{title: title, msg: msg, lastSent: now}
			if firing {
				e.record(FeedEvent{Key: key, Rule: rule, Title: a.title, State: "firing", At: now}, true)
			}
		}
	}
	for _, key := range e.resolvable(id) {
		if _, still := act[key]; still {
			continue
		}
		st, sentFiring := e.state[key]
		if !sentFiring {
			// Hiç gönderilemeden kapanan bölüm: yalnız akışta kapanır.
			e.record(FeedEvent{Key: key, Rule: rule, Title: e.feedTitle(key), State: "resolved", At: now}, true)
			continue
		}
		delete(e.state, key)
		e.lastResolved[key] = now
		e.send(ctx, ns, e.say("🟢 DÜZELDİ · ", "🟢 RESOLVED · ")+st.msg)
		e.record(FeedEvent{Key: key, Rule: rule, Title: st.title, State: "resolved", At: now}, true)
	}
}

func (e *Evaluator) tickUnknown(ctx context.Context, now time.Time, ns []Notifier) {
	qctx, cancel := context.WithTimeout(ctx, queryTimeout)
	list, err := e.src.UnknownSenders(qctx)
	cancel()
	if err != nil {
		e.log.Warn("uyarı kuralı değerlendirilemedi", "rule", RuleUnknownSender, "err", err)
		return
	}
	cur := map[string]model.UnknownSender{}
	for _, u := range list {
		ip := u.SourceIP.String()
		if old, ok := cur[ip]; !ok || u.LastSeen.After(old.LastSeen) {
			cur[ip] = u
		}
	}
	prev := e.unknownSeen
	seen := make(map[string]bool, len(cur))
	ips := make([]string, 0, len(cur))
	for ip := range cur {
		ips = append(ips, ip)
	}
	sort.Strings(ips)
	for _, ip := range ips {
		if prev != nil && !prev[ip] {
			u := cur[ip]
			detail := e.say("%d log, ilk görülme %s UTC.", "%d logs, first seen %s UTC.", u.Count, u.FirstSeen.UTC().Format("2006-01-02 15:04:05"))
			sent := e.send(ctx, ns, e.firing()+e.say("Yeni kayıtsız gönderici ", "New unknown sender ")+ip+"\n"+detail)
			if !sent && len(ns) > 0 {
				continue // gönderilemedi: bir sonraki tick'te yeniden denenir
			}
			e.record(FeedEvent{Key: RuleUnknownSender + ":" + ip, Rule: RuleUnknownSender, Title: "New unknown sender " + ip, State: "firing", At: now}, false)
		}
		seen[ip] = true
	}
	e.unknownSeen = seen
}

// send tüm bildiricilere gönderir; en az biri başarılıysa true döner.
func (e *Evaluator) send(ctx context.Context, ns []Notifier, text string) bool {
	ok := false
	for _, n := range ns {
		if err := n.Send(ctx, text); err != nil {
			e.log.Warn("uyarı gönderilemedi", "err", err)
			continue
		}
		ok = true
	}
	return ok
}

func (e *Evaluator) ruleKeys(id string) []string {
	var ks []string
	for k := range e.state {
		if k == id || (len(k) > len(id) && k[:len(id)+1] == id+":") {
			ks = append(ks, k)
		}
	}
	sort.Strings(ks)
	return ks
}

// say mesajı seçili dilde kurar.
func (e *Evaluator) say(tr, en string, args ...any) string {
	s := en
	if e.lang == "tr" {
		s = tr
	}
	if len(args) == 0 {
		return s
	}
	return fmt.Sprintf(s, args...)
}

func (e *Evaluator) firing() string { return e.say("🔴 UYARI · ", "🔴 FIRING · ") }

// forget tek anahtarın durumunu sessizce siler.
func (e *Evaluator) forget(key string) {
	delete(e.state, key)
	delete(e.lastResolved, key)
	e.feedMu.Lock()
	delete(e.feedActive, key)
	e.feedMu.Unlock()
}

// dropRule devre dışı kalan kuralın durumunu sessizce siler.
func (e *Evaluator) dropRule(id string) {
	for _, k := range e.ruleKeys(id) {
		delete(e.state, k)
	}
	e.feedMu.Lock()
	for k := range e.feedActive {
		if k == id || strings.HasPrefix(k, id+":") {
			delete(e.feedActive, k)
		}
	}
	e.feedMu.Unlock()
	for k := range e.lastResolved {
		if k == id || strings.HasPrefix(k, id+":") {
			delete(e.lastResolved, k)
		}
	}
}

var _ Source = (*store.Reader)(nil)
