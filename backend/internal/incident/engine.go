package incident

import (
	"cmp"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"slices"
	"strings"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

// Olay durumları.
const (
	New           = "new"
	Investigating = "investigating"
	Closed        = "closed"
)

// Kapanış sonuçları.
const (
	Handled       = "handled"
	FalsePositive = "false_positive"
	Quiet         = "quiet" // kimse dokunmadan etkinliği durdu; yalnız motor verir
)

// Geçmiş satırı türleri.
const (
	StepCreated  = "created"
	StepReopened = "reopened" // kapanan olay ağırlaştı
	StepStatus   = "status"
	StepAssign   = "assign"
	StepNote     = "note"
)

const (
	lookback   = 7 * 24 * time.Hour
	maxHistory = 500
	// quietAfter ipGap'ten kısa olamaz: daha erken kapanan olay, devamı sayılacak bulguyu alamazdı.
	quietAfter = ipGap
)

var (
	// ErrNotFound bilinmeyen olay kimliğidir.
	ErrNotFound = errors.New("incident not found")
	// ErrFull işlem geçmişinin dolmasıdır.
	ErrFull = errors.New("incident history is full")
)

// Store olay deposudur; *store.IncidentStore uygular.
type Store interface {
	Since(ctx context.Context, from time.Time) ([]store.Incident, error)
	Get(ctx context.Context, id string) (store.Incident, bool, error)
	LastNumber(ctx context.Context) (uint32, error)
	Members(ctx context.Context, ids []string) ([]store.Anomaly, error)
	Recent(ctx context.Context, from time.Time) ([]store.Anomaly, error)
	Put(ctx context.Context, list ...store.Incident) error
}

var _ Store = (*store.IncidentStore)(nil)

// Engine anomalileri olaylara bağlar.
type Engine struct {
	Store Store
	// SetAnomaly olay kapanırken bulguların durumunu değiştirir.
	SetAnomaly func(ctx context.Context, id, status, note, by string) (store.Anomaly, error)
	Now        func() time.Time

	mu sync.Mutex // depo oku-değiştir-yaz
}

type pending struct {
	a               store.Anomaly
	actors, victims []string
}

// Update son anomalileri işler: süren olaylar güncellenir, bağlı bulgular katılır, yeni olaylar açılır.
func (e *Engine) Update(ctx context.Context) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	now := e.Now().UTC()
	from := now.Add(-lookback)
	anoms, err := e.Store.Recent(ctx, from)
	if err != nil {
		return err
	}
	// Kapanmış olayın bulguları hâlâ sürüyor olabilir: sahipliği bilmek için aralık geniş tutulur.
	list, err := e.Store.Since(ctx, from.Add(-30*24*time.Hour))
	if err != nil {
		return err
	}
	byID := make(map[string]store.Anomaly, len(anoms))
	for _, a := range anoms {
		byID[a.ID] = a
	}
	owned := map[string]bool{}
	dirty := map[int]bool{}
	members := make([][]store.Anomaly, len(list))
	for i := range list {
		x := &list[i]
		for _, id := range x.Anomalies {
			owned[id] = true
			if a, ok := byID[id]; ok {
				members[i] = append(members[i], a)
			}
		}
		if e.refresh(x, members[i], now) {
			dirty[i] = true
		}
	}

	var rest []pending
	for _, a := range anoms {
		if owned[a.ID] || a.Status == anomaly.Dismissed {
			continue
		}
		if ac, vi := keys(a); len(ac) > 0 {
			rest = append(rest, pending{a, ac, vi})
		}
	}
	// Katılan bulgu yeni bağ getirebilir; değişiklik bitene dek yinelenir.
	for again := true; again; {
		again = false
		left := rest[:0]
		for _, p := range rest {
			i := slices.IndexFunc(list, func(x store.Incident) bool {
				return x.Status != Closed && len(x.Anomalies) < maxIDs && linked(&x, p.a, p.actors, p.victims)
			})
			if i < 0 {
				left = append(left, p)
				continue
			}
			absorb(&list[i], p.a, p.actors, p.victims)
			members[i] = append(members[i], p.a)
			dirty[i], again = true, true
		}
		rest = left
	}
	var put []store.Incident
	for i := range list {
		if dirty[i] {
			list[i].Severity = settle(list[i], members[i])
			put = append(put, list[i])
		}
	}

	fresh := cluster(rest)
	if len(fresh) > 0 {
		n, err := e.Store.LastNumber(ctx)
		if err != nil {
			return err
		}
		for _, x := range fresh {
			n++
			x.ID, x.Number, x.Status = newID(), n, New
			x.History = []store.IncidentStep{{At: now.UnixMilli(), Kind: StepCreated}}
			put = append(put, x)
		}
	}
	return e.Store.Put(ctx, put...)
}

// settle olayın önemini verir: bulguların bir kısmı artık okunmuyorsa eski değer düşürülmez.
func settle(x store.Incident, list []store.Anomaly) string {
	s := severity(list)
	if s == "" || len(list) < len(x.Anomalies) && sevRank[s] < sevRank[x.Severity] {
		return x.Severity
	}
	return s
}

// refresh olayı bulgularının son durumuna getirir; değiştiyse true döner.
func (e *Engine) refresh(x *store.Incident, list []store.Anomaly, now time.Time) bool {
	step := func(kind, text string) {
		x.History = append(x.History, store.IncidentStep{At: now.UnixMilli(), Kind: kind, Text: text})
	}
	if x.Status == Closed {
		// Kapanan olay yalnız ağırlaşırsa yeniden açılır. Yanlış alarm olarak kapananın bulguları susturulmuştur.
		if s := severity(list); sevRank[s] > sevRank[x.Severity] && slices.ContainsFunc(list, func(a store.Anomaly) bool { return a.Status == anomaly.Open }) {
			x.Status, x.Resolution, x.Severity = New, "", s
			step(StepReopened, "")
			return true
		}
		return false
	}
	before := *x
	for _, a := range list {
		ac, vi := keys(a)
		absorb(x, a, ac, vi)
	}
	x.Severity = settle(*x, list)
	if len(list) > 0 && len(list) == len(x.Anomalies) && severity(list) == "" { // hepsi yanlış alarm
		x.Status, x.Resolution = Closed, FalsePositive
		step(StepStatus, Closed+":"+FalsePositive)
	}
	if idle(x, list, now) {
		x.Status, x.Resolution = Closed, Quiet
		step(StepStatus, Closed+":"+Quiet)
	}
	return x.Status != before.Status || x.Severity != before.Severity || !x.LastSeen.Equal(before.LastSeen) || !x.FirstSeen.Equal(before.FirstSeen) ||
		len(x.Actors) != len(before.Actors) || len(x.Victims) != len(before.Victims)
}

// idle olay kendi hâline bırakılabilir mi: en çok orta önemde, kimse dokunmamış, bütün bulguları bitmiş ve
// quietAfter boyunca sessiz. Yüksek ve kritik olayı yalnız kullanıcı kapatır. Tarama durmuşsa bulgular açık
// kalır, olay da kapanmaz.
func idle(x *store.Incident, list []store.Anomaly, now time.Time) bool {
	return x.Status == New && x.Assignee == "" && sevRank[x.Severity] <= sevRank[anomaly.Medium] && now.Sub(x.LastSeen) > quietAfter &&
		!slices.ContainsFunc(x.History, func(s store.IncidentStep) bool { return s.By != "" }) &&
		!slices.ContainsFunc(list, func(a store.Anomaly) bool { return a.Status == anomaly.Open || a.Status == anomaly.Ack })
}

// Previous aynı adres ya da kullanıcının öbür olaylarını en yeniden eskiye verir (en çok n).
func Previous(x store.Incident, all []store.Incident, n int) []store.Incident {
	var out []store.Incident
	for _, o := range all {
		if o.ID != x.ID && slices.ContainsFunc(o.Actors, func(k string) bool { return slices.Contains(x.Actors, k) }) {
			out = append(out, o)
		}
	}
	slices.SortFunc(out, func(a, b store.Incident) int {
		return cmp.Or(b.LastSeen.Compare(a.LastSeen), int(b.Number)-int(a.Number))
	})
	return out[:min(n, len(out))]
}

// cluster birbirine bağlı bulguları kümeler ve olay açmaya değenleri verir.
func cluster(rest []pending) []store.Incident {
	type group struct {
		x    store.Incident
		list []pending
	}
	var groups []*group
	for _, p := range rest {
		g := &group{}
		absorb(&g.x, p.a, p.actors, p.victims)
		g.list = []pending{p}
		// Yeni bulgu birden çok kümeyi birbirine bağlayabilir.
		keep := groups[:0]
		for _, o := range groups {
			if !linked(&o.x, p.a, p.actors, p.victims) {
				keep = append(keep, o)
				continue
			}
			for _, q := range g.list {
				absorb(&o.x, q.a, q.actors, q.victims)
			}
			o.list = append(o.list, g.list...)
			g = o
		}
		groups = append(keep, g)
	}
	var out []store.Incident
	for _, g := range groups {
		list := make([]store.Anomaly, len(g.list))
		for i, p := range g.list {
			list[i] = p.a
		}
		if !worthy(list) {
			continue
		}
		g.x.Severity, g.x.Subject = severity(list), subject(list)
		out = append(out, g.x)
	}
	slices.SortStableFunc(out, func(a, b store.Incident) int { return a.FirstSeen.Compare(b.FirstSeen) })
	return out
}

// Change kullanıcının olaydaki değişikliğidir; nil alan değişmez.
type Change struct {
	Status, Resolution string // boş: durum değişmez
	Assignee           *string
	Note               string
}

// Apply değişikliği yazar. Kapanışta açık bulgular da işlenir: sonuç yanlış alarmsa susturulur, değilse
// "inceleniyor" yapılır; süren durum böylece aynı kayıtta kalır ve hemen yeni bir olay açmaz.
func (e *Engine) Apply(ctx context.Context, id string, c Change, by string) (store.Incident, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	x, ok, err := e.Store.Get(ctx, id)
	if err != nil {
		return x, err
	}
	if !ok {
		return x, ErrNotFound
	}
	now := e.Now().UTC()
	step := func(kind, text string) {
		x.History = append(x.History, store.IncidentStep{At: now.UnixMilli(), By: by, Kind: kind, Text: text})
	}
	if c.Assignee != nil && *c.Assignee != x.Assignee {
		x.Assignee = *c.Assignee
		step(StepAssign, x.Assignee)
	}
	if n := strings.TrimSpace(c.Note); n != "" {
		step(StepNote, n)
	}
	was, closing := x, false
	if c.Status != "" && (c.Status != x.Status || c.Resolution != x.Resolution) {
		x.Status, x.Resolution = c.Status, c.Resolution
		text := c.Status
		if closing = c.Status == Closed; closing {
			text += ":" + c.Resolution
		}
		step(StepStatus, text)
	}
	if len(x.History) > maxHistory {
		return x, ErrFull
	}
	undo := was.Resolution == FalsePositive && x.Resolution != FalsePositive // susturulan bulgular geri açılır
	if (closing || undo) && e.SetAnomaly != nil {
		list, err := e.Store.Members(ctx, x.Anomalies)
		if err != nil {
			return x, err
		}
		for _, a := range list {
			live := a.Status == anomaly.Open || a.Status == anomaly.Ack
			var to string
			switch {
			case undo && a.Status == anomaly.Dismissed:
				to = anomaly.Open
			case live && x.Resolution == FalsePositive:
				to = anomaly.Dismissed
			case live && closing:
				to = anomaly.Ack
			}
			if to == "" || to == a.Status {
				continue
			}
			if _, err := e.SetAnomaly(ctx, a.ID, to, a.Note, by); err != nil {
				return x, err
			}
		}
	}
	return x, e.Store.Put(ctx, x)
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
