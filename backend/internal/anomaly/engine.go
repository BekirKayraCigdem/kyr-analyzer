package anomaly

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
	"net/netip"
	"slices"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/store"
)

// Kayıt durumları.
const (
	Open      = "open"
	Ack       = "ack"
	Dismissed = "dismissed"
	Resolved  = "resolved"
)

const (
	// Every tarama aralığıdır.
	Every        = 5 * time.Minute
	resolveAfter = 30 * time.Minute // koşul kaybolduktan sonra kapanma süresi
	freshTTL     = 24 * time.Hour   // anlık bulgular (new_*, config_change) bu süre açık kalır
	muteFor      = 7 * 24 * time.Hour
	reopenFor    = 24 * time.Hour // bu sürede yinelenen bulgu yeni kayıt açmaz, kapanan kaydı sürdürür
	backfillSpan = 72 * time.Hour
	queryTimeout = 20 * time.Second
	scanTimeout  = 2 * time.Minute
)

// ErrNotFound bilinmeyen anomali kimliğidir.
var ErrNotFound = errors.New("anomaly not found")

// ErrBusy tarama sürerken yeni tarama istenmesidir.
var ErrBusy = errors.New("scan already running")

// Store motorun kayıt deposudur; *store.AnomalyStore uygular.
type Store interface {
	Live(ctx context.Context, muted, resolved time.Time) ([]store.Anomaly, error)
	Get(ctx context.Context, id string) (store.Anomaly, bool, error)
	Empty(ctx context.Context) (bool, error)
	Put(ctx context.Context, list ...store.Anomaly) error
}

var _ Store = (*store.AnomalyStore)(nil)

// Options çalışma anı ayarlarıdır.
type Options struct {
	Enabled     bool
	Sensitivity string
}

// Status motorun son durumudur.
type Status struct {
	Enabled  bool
	LastScan time.Time
	LastErr  string
}

// Engine dedektörleri çalıştırır ve sonuçları depoya işler.
type Engine struct {
	TZ   string // DEVICE_DEFAULT_TZ; boşsa UTC
	src  Source
	st   Store
	opts func(context.Context) Options
	now  func() time.Time
	log  *slog.Logger

	// Banned engel listesindeki ağlardır (nil: bilinmiyor). Run'dan önce atanır.
	Banned func(context.Context) ([]netip.Prefix, error)
	// Rules izleme listesi ve istisnaları okur (nil: yok). Run'dan önce atanır.
	Rules func(context.Context) ([]store.SecurityItem, error)

	// Intel güncel tehdit listesi kümesini verir (nil: yok). Run'dan önce atanır.
	Intel func() *intel.Set

	// After her taramadan sonra, hata olsa da çağrılır (nil: yok). Run'dan önce atanır.
	After func(context.Context) error

	traitMu sync.Mutex
	traits  map[string]traitEntry // öneriler için adres başına davranış önbelleği

	scanMu sync.Mutex // aynı anda tek tarama
	mu     sync.Mutex // depo oku-değiştir-yaz (tarama ve kullanıcı işlemleri)

	stMu   sync.Mutex
	status Status
}

// NewEngine motoru kurar.
func NewEngine(src Source, st Store, opts func(context.Context) Options, now func() time.Time, log *slog.Logger) *Engine {
	if log == nil {
		log = slog.Default()
	}
	return &Engine{src: src, st: st, opts: opts, now: now, log: log}
}

// Status son tarama bilgisini verir.
func (e *Engine) Status(ctx context.Context) Status {
	e.stMu.Lock()
	defer e.stMu.Unlock()
	s := e.status
	s.Enabled = e.opts(ctx).Enabled
	return s
}

// Run hazır olunca (gerekirse geçmişi tarayarak) başlar ve her Every'de bir tarar.
func (e *Engine) Run(ctx context.Context, ready func() bool) {
	for !ready() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(2 * time.Second):
		}
	}
	e.backfill(ctx)
	t := time.NewTicker(Every)
	defer t.Stop()
	for {
		if e.opts(ctx).Enabled {
			if err := e.Scan(ctx); err != nil && !errors.Is(err, ErrBusy) {
				e.log.Warn("anomali taraması tamamlanamadı", "err", err)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// backfill tablo boşsa son backfillSpan'i saatlik adımlarla tarar: kurulumdan hemen sonra geçmiş görünür.
func (e *Engine) backfill(ctx context.Context) {
	if !e.opts(ctx).Enabled {
		return
	}
	if empty, err := e.st.Empty(ctx); err != nil || !empty {
		return
	}
	e.scanMu.Lock()
	defer e.scanMu.Unlock()
	end := e.now().UTC()
	bctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	for at := end.Add(-backfillSpan).Truncate(time.Hour); at.Before(end) && bctx.Err() == nil; at = at.Add(time.Hour) {
		if err := e.scanAt(bctx, at); err != nil {
			e.log.Warn("geçmiş anomali taraması", "at", at, "err", err)
		}
	}
	e.log.Info("geçmiş anomali taraması bitti")
}

// Scan şimdiki pencereyi tarar.
func (e *Engine) Scan(ctx context.Context) error {
	if !e.scanMu.TryLock() {
		return ErrBusy
	}
	defer e.scanMu.Unlock()
	ctx, cancel := context.WithTimeout(ctx, scanTimeout)
	defer cancel()
	err := e.scanAt(ctx, e.now().UTC())
	if e.After != nil {
		if aerr := e.After(ctx); aerr != nil {
			e.log.Warn("olaylar güncellenemedi", "err", aerr)
			err = errors.Join(err, aerr)
		}
	}
	e.stMu.Lock()
	defer e.stMu.Unlock()
	e.status.LastErr = ""
	if err != nil {
		e.status.LastErr = err.Error()
	}
	e.status.LastScan = e.now().UTC()
	return err
}

func (e *Engine) scanAt(ctx context.Context, at time.Time) error {
	l := LimitsFor(e.opts(ctx).Sensitivity)
	var rules []store.SecurityItem
	if e.Rules != nil {
		var err error
		if rules, err = e.Rules(ctx); err != nil {
			return err // istisnalar bilinmeden tarama yanlış alarm üretir
		}
	}
	l.watch = watchOf(rules)
	l.tz = e.TZ
	l.skip = func(kind, devid, value string) bool { return exceptedValue(rules, kind, devid, value) }
	if e.Intel != nil {
		l.intel = e.Intel()
	}
	if e.Banned != nil {
		nets, err := e.Banned(ctx)
		if err != nil {
			e.log.Warn("engel listesi okunamadı, taramalar süzülmedi", "err", err)
		}
		l.banned = func(ip string) bool {
			a, err := netip.ParseAddr(ip)
			return err == nil && slices.ContainsFunc(nets, func(p netip.Prefix) bool { return p.Contains(a.Unmap()) })
		}
	}
	var found []Finding
	failed := map[string]bool{}
	var errs []error
	for _, d := range detectors {
		qctx, cancel := context.WithTimeout(ctx, queryTimeout)
		f, err := d.run(qctx, e.src, at, l)
		cancel()
		if err != nil {
			errs = append(errs, err)
			for _, k := range d.kinds {
				failed[k] = true
			}
			continue
		}
		found = append(found, f...)
	}
	found = collapse(found)
	if e.now().Sub(at) < window { // geçmiş taramasında bugünün davranışı ölçü olmaz
		if err := e.soften(ctx, found); err != nil {
			e.log.Warn("alışılmış davranış okunamadı, önem düşürülmedi", "err", err)
		}
	}
	if err := e.apply(ctx, at, found, failed, rules); err != nil {
		errs = append(errs, err)
	}
	return errors.Join(errs...)
}

func isFresh(kind string) bool {
	return kind == NewAdminSource || kind == NewCountry || kind == NewThreat || kind == ConfigChange || kind == NewExposure || kind == ImpossibleTravel || kind == LoginCountry || kind == OddHour || kind == NewUploadDest || kind == SlowUpload
}

func anomalyKey(a store.Anomaly) string { return a.Kind + "|" + a.Devid + "|" + a.Entity }

// apply bulguları kayıtlarla birleştirir: süren kayıt güncellenir, susturulan atlanır, yeni bulgu açılır,
// bulgusu kalmayan kayıt kapanır.
func (e *Engine) apply(ctx context.Context, at time.Time, found []Finding, failed map[string]bool, rules []store.SecurityItem) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	live, err := e.st.Live(ctx, at.Add(-muteFor), at.Add(-reopenFor))
	if err != nil {
		return err
	}
	active, past, muted := map[string]store.Anomaly{}, map[string]store.Anomaly{}, map[string]bool{}
	for _, a := range live {
		if a.Status == Dismissed {
			muted[anomalyKey(a)] = true
		} else if a.Status == Resolved {
			if p, ok := past[anomalyKey(a)]; !isFresh(a.Kind) && (!ok || a.LastSeen.After(p.LastSeen)) {
				past[anomalyKey(a)] = a
			}
		} else {
			active[anomalyKey(a)] = a
		}
	}
	var put []store.Anomaly
	seen := map[string]bool{}
	for _, f := range found {
		k := f.key()
		if seen[k] || excepted(rules, f.Kind, f.Devid, f.Entity) {
			continue
		}
		seen[k] = true
		if a, ok := active[k]; ok {
			a.LastSeen = at
			old := a.Details
			// En kötü an saklanır: önem artınca ayrıntı da yenilenir, daha hafif bulgu ağırın ayrıntısını silemez.
			rf, ra := sevRank[f.Severity], sevRank[a.Severity]
			worst := rf > ra || rf == ra && f.Score >= a.Score
			if worst {
				a.Score, a.Observed, a.Expected, a.Details = f.Score, f.Observed, f.Expected, withRepeats(f.detailsJSON(), repeatsOf(old))
			}
			if f.Kind == PasswordSpray {
				a.Details = mergeAttackers(a.Details, old, f.detailsJSON(), at)
			}
			a.Details = withNow(a.Details, old, f, at, worst)
			if sevRank[f.Severity] > sevRank[a.Severity] {
				a.Severity = f.Severity
				a.Status = Open // kötüleşen kayıt yeniden dikkat ister
			}
			put = append(put, a)
			continue
		}
		if muted[k] {
			continue
		}
		// Ağır bulgu yinelenirse yeni kayıt açılır: gereği yapılıp kapatılmış olayın içinde sessiz kalmamalıdır.
		if a, ok := past[k]; ok && sevRank[f.Severity] <= sevRank[Medium] && sevRank[a.Severity] <= sevRank[Medium] { // ilk görülme ve not korunur
			a.Status, a.LastSeen, a.Severity = Open, at, f.Severity
			a.Score, a.Observed, a.Expected, a.Details = f.Score, f.Observed, f.Expected, withRepeats(f.detailsJSON(), repeatsOf(a.Details)+1)
			a.Details = withNow(a.Details, "", f, at, true)
			put = append(put, a)
			continue
		}
		put = append(put, store.Anomaly{ID: newID(), Kind: f.Kind, Devid: f.Devid, Entity: f.Entity, Severity: f.Severity, Status: Open,
			Score: f.Score, Observed: f.Observed, Expected: f.Expected, Details: withNow(f.detailsJSON(), "", f, at, true), FirstSeen: at, LastSeen: at})
	}
	for k, a := range active {
		ttl := resolveAfter
		if isFresh(a.Kind) {
			ttl = freshTTL
		} else if a.Kind == PasswordSpray {
			ttl = sprayTTL
		}
		// İstisnaya giren kayıt beklemeden kapanır.
		if !excepted(rules, a.Kind, a.Devid, a.Entity) && (seen[k] || failed[a.Kind] || at.Sub(a.LastSeen) < ttl) {
			continue
		}
		a.Status, a.UpdatedBy = Resolved, ""
		put = append(put, a)
	}
	return e.st.Put(ctx, put...)
}

// withNow kaydın ölçüsü en kötü anı tuttuğu için son taramada ölçüleni (now, now_severity) ve en kötü anın
// saatini (peak_at) ayrıntıya ekler. Saati bilinmeyen eski kayıtta peak_at yazılmaz.
func withNow(details, old string, f Finding, at time.Time, worst bool) string {
	var d map[string]any
	if json.Unmarshal([]byte(details), &d) != nil || d == nil {
		return details
	}
	d["now"], d["now_severity"] = f.Observed, f.Severity
	if worst {
		d["peak_at"] = at.UnixMilli()
	} else {
		var o struct {
			PeakAt int64 `json:"peak_at"`
		}
		if json.Unmarshal([]byte(old), &o) == nil && o.PeakAt > 0 {
			d["peak_at"] = o.PeakAt
		}
	}
	b, err := json.Marshal(d)
	if err != nil {
		return details
	}
	return string(b)
}

// repeatsOf kaydın kapandıktan sonra kaç kez yeniden başladığıdır.
func repeatsOf(details string) int {
	var d struct {
		Repeats int `json:"repeats"`
	}
	_ = json.Unmarshal([]byte(details), &d)
	return d.Repeats
}

func withRepeats(details string, n int) string {
	var d map[string]any
	if n == 0 || json.Unmarshal([]byte(details), &d) != nil || d == nil {
		return details
	}
	d["repeats"] = n
	b, err := json.Marshal(d)
	if err != nil {
		return details
	}
	return string(b)
}

// SetStatus kullanıcının durum ve not değişikliğini yazar.
func (e *Engine) SetStatus(ctx context.Context, id, status, note, by string) (store.Anomaly, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	a, ok, err := e.st.Get(ctx, id)
	if err != nil {
		return a, err
	}
	if !ok {
		return a, ErrNotFound
	}
	a.Status, a.Note, a.UpdatedBy = status, note, by
	return a, e.st.Put(ctx, a)
}

func detailText(a store.Anomaly, key string) string {
	var d map[string]any
	if json.Unmarshal([]byte(a.Details), &d) != nil {
		return ""
	}
	v, _ := d[key].(string)
	return v
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
