package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// AnomalyEngine anomali motorudur; *anomaly.Engine uygular.
type AnomalyEngine interface {
	Scan(ctx context.Context) error
	Status(ctx context.Context) anomaly.Status
	Suggest(ctx context.Context) ([]anomaly.Suggestion, error)
	Habits(ctx context.Context, ips []string, list []store.Anomaly) ([]anomaly.Habit, error)
	SetStatus(ctx context.Context, id, status, note, by string) (store.Anomaly, error)
}

const (
	anomalyLimit   = 500
	maxAnomalyNote = 500
)

type anomalyJSON struct {
	ID        string          `json:"id"`
	Kind      string          `json:"kind"`
	Devid     string          `json:"devid"`
	Entity    string          `json:"entity"`
	Severity  string          `json:"severity"`
	Status    string          `json:"status"`
	Score     float64         `json:"score"`
	Observed  float64         `json:"observed"`
	Expected  float64         `json:"expected"`
	Details   json.RawMessage `json:"details"`
	Note      string          `json:"note"`
	UpdatedBy string          `json:"updated_by"`
	FirstSeen int64           `json:"first_seen"`
	LastSeen  int64           `json:"last_seen"`
}

func toAnomaly(a store.Anomaly) anomalyJSON {
	d := json.RawMessage(a.Details)
	if !json.Valid(d) {
		d = json.RawMessage("{}")
	}
	return anomalyJSON{a.ID, a.Kind, a.Devid, a.Entity, a.Severity, a.Status, a.Score, a.Observed, a.Expected, d, a.Note, a.UpdatedBy, ms(a.FirstSeen), ms(a.LastSeen)}
}

// anomaliesList seçili aralıkla kesişen kayıtları ve motorun durumunu verir. Risk puanı aralıktan
// bağımsız değildir: yalnız listedeki etkin kayıtlardan hesaplanır.
func (s *server) anomaliesList(w http.ResponseWriter, r *http.Request) {
	f, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.Anomalies(ctx, f.From, f.To, f.Devids, anomalyLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	items := make([]anomalyJSON, 0, len(list))
	for _, a := range list {
		items = append(items, toAnomaly(a))
	}
	out := map[string]any{"items": items, "risk": anomaly.RiskScore(list), "enabled": false, "last_scan": int64(0), "failed": false}
	if s.Anomalies != nil {
		st := s.Anomalies.Status(ctx)
		out["enabled"], out["last_scan"], out["failed"] = st.Enabled, ms(st.LastScan), st.LastErr != ""
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

func (s *server) anomalyReady(w http.ResponseWriter) bool {
	if s.Anomalies == nil {
		writeError(w, http.StatusServiceUnavailable, "Anomaly engine unavailable")
		return false
	}
	return true
}

type suggestKindJSON struct {
	Kind  string `json:"kind"`
	Count int    `json:"count"`
}

type suggestionJSON struct {
	Entity  string            `json:"entity"`
	Role    string            `json:"role"`
	Kinds   []suggestKindJSON `json:"kinds"`
	Days    int               `json:"days"`
	Targets uint64            `json:"targets"`
	Clients uint64            `json:"clients"`
	Last    int64             `json:"last"`
}

// anomalySuggestions normal işini yaptığı anlaşılan sunucular için istisna önerilerini verir.
func (s *server) anomalySuggestions(w http.ResponseWriter, r *http.Request) {
	if !s.anomalyReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Anomalies.Suggest(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]suggestionJSON, 0, len(list))
	for _, x := range list {
		k := make([]suggestKindJSON, 0, len(x.Kinds))
		for _, y := range x.Kinds {
			k = append(k, suggestKindJSON(y))
		}
		out = append(out, suggestionJSON{x.Entity, x.Role, k, x.Days, x.Targets, x.Clients, ms(x.Last)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

const qualityDays = 30

type qualityJSON struct {
	Kind       string    `json:"kind"`
	Verdict    string    `json:"verdict"`
	Total      uint64    `json:"total"`
	Active     uint64    `json:"active"`
	FalseAlarm uint64    `json:"false_alarm"`
	Handled    uint64    `json:"handled"`
	Closed     uint64    `json:"closed"`
	Repeats    uint64    `json:"repeats"`
	Subjects   uint64    `json:"subjects"`
	TopEntity  string    `json:"top_entity"`
	TopCount   uint64    `json:"top_count"`
	Exceptions int       `json:"exceptions"`
	Last       int64     `json:"last"`
	Daily      [7]uint64 `json:"daily"` // 0: son 24 saat
}

// anomalyQuality her tespit kuralının son 30 gündeki sonucunu ve karnesini verir; seçili zaman aralığına bağlı değildir.
func (s *server) anomalyQuality(w http.ResponseWriter, r *http.Request) {
	f, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	stats, err := s.Store.RuleStats(ctx, s.Now().Add(-qualityDays*24*time.Hour), s.Now(), f.Devids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	var rules []store.SecurityItem
	if s.SecurityList != nil {
		if rules, err = s.SecurityList.List(ctx); err != nil {
			s.fail(w, r, err)
			return
		}
	}
	list := anomaly.Quality(stats, rules)
	out := make([]qualityJSON, 0, len(list))
	for _, q := range list {
		last := int64(0)
		if q.Total > 0 {
			last = ms(q.Last)
		}
		out = append(out, qualityJSON{q.Kind, q.Verdict, q.Total, q.Active, q.FalseAlarm, q.Handled, q.Closed, q.Repeats, q.Subjects, q.TopEntity, q.TopCount, q.Exceptions, last, q.Days})
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": qualityDays, "rules": out}})
}

func (s *server) anomaliesScan(w http.ResponseWriter, r *http.Request) {
	if !s.anomalyReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 50*time.Second)
	defer cancel()
	switch err := s.Anomalies.Scan(ctx); {
	case errors.Is(err, anomaly.ErrBusy):
		writeError(w, http.StatusConflict, "scan already running")
	case err != nil:
		s.fail(w, r, err)
	default:
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) anomalyPatch(w http.ResponseWriter, r *http.Request) {
	if !s.anomalyReady(w) {
		return
	}
	var body struct {
		Status string `json:"status"`
		Note   string `json:"note"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	switch body.Status {
	case anomaly.Open, anomaly.Ack, anomaly.Dismissed, anomaly.Resolved:
	default:
		writeError(w, http.StatusBadRequest, "status must be open, ack, dismissed or resolved")
		return
	}
	if utf8.RuneCountInString(body.Note) > maxAnomalyNote {
		writeError(w, http.StatusBadRequest, "note must be at most 500 characters")
		return
	}
	u, _ := auth.FromContext(r.Context())
	ctx, cancel := s.ctx(r)
	defer cancel()
	a, err := s.Anomalies.SetStatus(ctx, r.PathValue("id"), body.Status, body.Note, u.Username)
	if errors.Is(err, anomaly.ErrNotFound) {
		writeError(w, http.StatusNotFound, "anomaly not found")
		return
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	n := note(r)
	n.target = a.Entity
	n.diff(nil, map[string]string{"kind": a.Kind, "devid": a.Devid, "status": body.Status, "note": body.Note})
	writeJSON(w, http.StatusOK, envelope{Data: toAnomaly(a)})
}
