package alerts

import (
	"context"
	"maps"
	"os"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/store"
)

const (
	incidentPrefix = RuleIncident + ":"
	incidentKeep   = 30 * 24 * time.Hour // kapanan olayın bildirildiği bu kadar hatırlanır
	incidentEach   = 3                   // tek denetimde bundan çok olay varsa tek mesajda toplanır
	incidentLines  = 10                  // toplu mesajdaki en çok olay
)

// Texts olay ve anomali mesajlarının metnini kurar (report.Service uygular). Başlık tek satırdır.
type Texts interface {
	IncidentNotice(ctx context.Context, x store.Incident, lang string) (title, body string)
	// AnomalyNotice aynı konunun bir ya da birkaç cihazdaki bulgusunu anlatır; list boş değildir.
	AnomalyNotice(ctx context.Context, list []store.Anomaly, lang string) (title, detail string)
}

// Notified hangi olayın hangi önemde bildirildiğidir. Dosyada durur: yeniden başlatma aynı olayı bir
// daha bildirmez.
type Notified struct {
	Ready bool           `json:"ready"` // false: ilk çalışma, var olan olaylar bildirilmez
	Seen  map[string]int `json:"seen"`
}

// Incidents olay bildirimlerinin bağımlılıklarıdır.
type Incidents struct {
	List func(ctx context.Context, from time.Time) ([]store.Incident, error) // kapanmamışlar ve from'dan yeni kapananlar
	Text Texts
	File *conffile.File[Notified]

	mem *Notified
}

// FeedIncident akış satırının olayıdır.
type FeedIncident struct {
	ID       string `json:"id"`
	Number   uint32 `json:"number"`
	Type     string `json:"type"`
	Severity string `json:"severity"`
	Subject  string `json:"subject"`
}

var severityRank = map[string]int{"low": 1, "medium": 2, "high": 3, "critical": 4}

func (s *Incidents) load() (Notified, error) {
	if s.mem != nil {
		return *s.mem, nil
	}
	return s.File.Load()
}

// save dosya yazılamasa da belleği günceller: disk sorunu aynı mesajı dakikada bir göndertmesin.
func (s *Incidents) save(n Notified) error {
	same := s.mem != nil && s.mem.Ready == n.Ready && maps.Equal(s.mem.Seen, n.Seen)
	s.mem = &n
	if same {
		return nil
	}
	_, err := s.File.Update(func(v *Notified) error { *v = n; return nil })
	return err
}

func incidentEvent(x store.Incident, state string, at time.Time) FeedEvent {
	typ := incident.Type(x.Kinds)
	return FeedEvent{Key: incidentPrefix + x.ID, Rule: RuleIncident, Title: "Incident " + typ + ": " + x.Subject, State: state, At: at,
		Incident: &FeedIncident{x.ID, x.Number, typ, x.Severity, x.Subject}}
}

// tickIncidents yeni açılan, ağırlaşan ve yeniden açılan olayları bir kez bildirir. Kural kapalıyken de
// olaylar işaretlenir; böylece kural açılınca eskiler topluca gönderilmez.
func (e *Evaluator) tickIncidents(ctx context.Context, cfg Config, now time.Time, ns []Notifier) {
	s := e.Incidents
	if s == nil {
		return
	}
	rule := cfg.Rules[RuleIncident]
	qctx, cancel := context.WithTimeout(ctx, queryTimeout)
	list, err := s.List(qctx, now.Add(-incidentKeep))
	cancel()
	if err != nil {
		e.log.Warn("olay bildirimleri değerlendirilemedi", "err", err)
		return
	}
	old, err := s.load()
	if err != nil {
		e.log.Warn("bildirilen olaylar okunamadı, var olan olaylar bildirilmeyecek", "err", err)
		old = Notified{}
		_ = os.Remove(s.File.Path) // bozuk dosya yazmayı da engeller
	}

	type news struct {
		x    store.Incident
		rank int
	}
	var fresh []news
	next := Notified{Ready: true, Seen: make(map[string]int, len(list))}
	covered := map[string]bool{}
	active := map[string]FeedEvent{}
	status := map[string]string{}
	for _, x := range list {
		rank, was := severityRank[x.Severity], old.Seen[x.ID]
		status[incidentPrefix+x.ID] = x.Status
		next.Seen[x.ID] = max(rank, was)
		if !rule.Enabled || x.Status == incident.Closed || rank < rule.Threshold {
			continue
		}
		for _, id := range x.Anomalies {
			covered[id] = true
		}
		if x.Status == incident.New {
			at := x.FirstSeen
			if len(x.History) > 0 {
				at = time.UnixMilli(x.History[0].At).UTC()
			}
			active[incidentPrefix+x.ID] = incidentEvent(x, "firing", at)
		}
		if old.Ready && rank > was {
			fresh = append(fresh, news{x, was})
		}
	}
	e.covered = covered

	title := func(n news) (string, string) {
		head, body := s.Text.IncidentNotice(ctx, n.x, e.lang)
		what := e.say("Yeni olay", "New incident")
		if h := n.x.History; len(h) > 0 && h[len(h)-1].Kind == incident.StepReopened {
			what = e.say("Olay yeniden açıldı", "Incident reopened")
		} else if n.rank > 0 {
			what = e.say("Olay ağırlaştı", "Incident got worse")
		}
		if cfg.PanelURL != "" {
			body += "\n" + strings.TrimRight(cfg.PanelURL, "/") + "/incidents/" + n.x.ID
		}
		return what + " " + head, body
	}
	unsent := map[string]bool{}
	var failed []news
	if len(fresh) > incidentEach {
		lines := []string{e.say("🚨 %d güvenlik olayı", "🚨 %d security incidents", len(fresh))}
		for i, n := range fresh {
			if i == incidentLines {
				lines = append(lines, e.say("ve %d olay daha", "and %d more", len(fresh)-i))
				break
			}
			head, _ := title(n)
			lines = append(lines, "• "+head)
		}
		if cfg.PanelURL != "" {
			lines = append(lines, strings.TrimRight(cfg.PanelURL, "/")+"/incidents")
		}
		if !e.send(ctx, ns, strings.Join(lines, "\n")) && len(ns) > 0 {
			failed = fresh
		}
	} else {
		for _, n := range fresh {
			head, body := title(n)
			if !e.send(ctx, ns, "🚨 "+head+"\n"+body) && len(ns) > 0 {
				failed = append(failed, n)
			}
		}
	}
	for _, n := range failed { // sonraki denetimde yeniden denenir
		unsent[n.x.ID] = true
		if n.rank > 0 {
			next.Seen[n.x.ID] = n.rank
		} else {
			delete(next.Seen, n.x.ID)
		}
	}
	for _, n := range fresh {
		if !e.unsent[n.x.ID] {
			e.record(incidentEvent(n.x, "firing", now), false)
		}
	}
	e.unsent = unsent

	// Etkin liste her denetimde yeniden kurulur: biri ilgilenince ya da olay kapanınca satır düşer.
	var done []FeedEvent
	e.feedMu.Lock()
	for k, ev := range e.feedActive {
		if !strings.HasPrefix(k, incidentPrefix) {
			continue
		}
		if _, still := active[k]; !still && status[k] != incident.New {
			ev.State, ev.At = "resolved", now
			done = append(done, ev)
		}
		delete(e.feedActive, k)
	}
	maps.Copy(e.feedActive, active)
	e.feedMu.Unlock()
	for _, ev := range done {
		e.record(ev, false)
	}
	if err := s.save(next); err != nil {
		e.log.Warn("bildirilen olaylar yazılamadı", "err", err)
	}
}
