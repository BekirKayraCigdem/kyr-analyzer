package anomaly

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"log/slog"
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
	Live(ctx context.Context, since time.Time) ([]store.Anomaly, error)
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
	if err := e.apply(ctx, at, collapse(found), failed, rules); err != nil {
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
	live, err := e.st.Live(ctx, at.Add(-muteFor))
	if err != nil {
		return err
	}
	active, muted := map[string]store.Anomaly{}, map[string]bool{}
	for _, a := range live {
		if a.Status == Dismissed {
			muted[anomalyKey(a)] = true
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
			if rf, ra := sevRank[f.Severity], sevRank[a.Severity]; rf > ra || rf == ra && f.Score >= a.Score {
				a.Score, a.Observed, a.Expected, a.Details = f.Score, f.Observed, f.Expected, f.detailsJSON()
			}
			if f.Kind == PasswordSpray {
				a.Details = mergeAttackers(a.Details, old, f.detailsJSON(), at)
			}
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
		put = append(put, store.Anomaly{ID: newID(), Kind: f.Kind, Devid: f.Devid, Entity: f.Entity, Severity: f.Severity, Status: Open,
			Score: f.Score, Observed: f.Observed, Expected: f.Expected, Details: f.detailsJSON(), FirstSeen: at, LastSeen: at})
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
