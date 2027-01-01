package api

import (
	"context"
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/report"
	"kyr-analyzer/backend/internal/store"
)

const (
	maxIncidentNote = 1000
	incidentAttacks = 50
	maxHabits       = 5                  // davranışı okunan en çok yerel adres
	incidentSpan    = 7 * 24 * time.Hour // saldırı kayıtlarında geriye en çok bu kadar bakılır
)

type incidentJSON struct {
	ID         string   `json:"id"`
	Number     uint32   `json:"number"`
	Type       string   `json:"type"`
	Subject    string   `json:"subject"`
	Severity   string   `json:"severity"`
	Status     string   `json:"status"`
	Resolution string   `json:"resolution"`
	Assignee   string   `json:"assignee"`
	Kinds      []string `json:"kinds"`
	Devids     []string `json:"devids"`
	Findings   int      `json:"findings"`
	FirstSeen  int64    `json:"first_seen"`
	LastSeen   int64    `json:"last_seen"`
}

type incidentDetailJSON struct {
	incidentJSON
	Previous  []incidentJSON       `json:"previous"` // aynı adres ya da kullanıcının öbür olayları
	Actors    []string             `json:"actors"`
	Victims   []string             `json:"victims"`
	Anomalies []anomalyJSON        `json:"anomalies"`
	History   []store.IncidentStep `json:"history"`
}

type attackJSON struct {
	Src       string `json:"src"`
	Dst       string `json:"dst"`
	Signature string `json:"signature"`
	Severity  string `json:"severity"`
	Events    uint64 `json:"events"`
	Passed    uint64 `json:"passed"`
	First     int64  `json:"first"`
	Last      int64  `json:"last"`
}

func some(v []string) []string {
	if v == nil {
		return []string{}
	}
	return v
}

func toIncident(x store.Incident) incidentJSON {
	return incidentJSON{x.ID, x.Number, incident.Type(x.Kinds), x.Subject, x.Severity, x.Status, x.Resolution, x.Assignee, some(x.Kinds), some(x.Devids), len(x.Anomalies), ms(x.FirstSeen), ms(x.LastSeen)}
}

func (s *server) incidentsReady(w http.ResponseWriter) bool {
	if s.Incidents == nil {
		writeError(w, http.StatusServiceUnavailable, "Incidents unavailable")
		return false
	}
	return true
}

// incidentsList kapanmamış olayların tümünü ve seçili aralıkla kesişen kapanmış olayları verir: açık iş,
// zaman aralığı dar diye gözden kaçmaz.
func (s *server) incidentsList(w http.ResponseWriter, r *http.Request) {
	f, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !s.incidentsReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Incidents.Store.Since(ctx, f.From)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]incidentJSON, 0, len(list))
	for _, x := range list {
		if x.Status == incident.Closed && !x.FirstSeen.Before(f.To) {
			continue
		}
		if len(f.Devids) > 0 && !slices.ContainsFunc(x.Devids, func(d string) bool { return slices.Contains(f.Devids, d) }) {
			continue
		}
		out = append(out, toIncident(x))
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

// incidentOf yoldaki olayı ve bulgularını okur; bulunamazsa yanıtı yazar.
func (s *server) incidentOf(ctx context.Context, w http.ResponseWriter, r *http.Request) (store.Incident, []store.Anomaly, bool) {
	x, ok, err := s.Incidents.Store.Get(ctx, r.PathValue("id"))
	if err == nil && !ok {
		writeError(w, http.StatusNotFound, incident.ErrNotFound.Error())
		return x, nil, false
	}
	var list []store.Anomaly
	if err == nil {
		list, err = s.Incidents.Store.Members(ctx, x.Anomalies)
	}
	if err != nil {
		s.fail(w, r, err)
		return x, nil, false
	}
	return x, list, true
}

func incidentDetail(x store.Incident, list []store.Anomaly) incidentDetailJSON {
	out := incidentDetailJSON{incidentJSON: toIncident(x), Actors: some(x.Actors), Victims: some(x.Victims), History: x.History, Previous: []incidentJSON{}, Anomalies: make([]anomalyJSON, 0, len(list))}
	if out.History == nil {
		out.History = []store.IncidentStep{}
	}
	for _, a := range list {
		out.Anomalies = append(out.Anomalies, toAnomaly(a))
	}
	return out
}

func (s *server) incidentGet(w http.ResponseWriter, r *http.Request) {
	if !s.incidentsReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if x, list, ok := s.incidentOf(ctx, w, r); ok {
		all, err := s.Incidents.Store.Since(ctx, s.Now().Add(-180*24*time.Hour))
		if err != nil {
			s.fail(w, r, err)
			return
		}
		out := incidentDetail(x, list)
		for _, o := range incident.Previous(x, all, 10) {
			out.Previous = append(out.Previous, toIncident(o))
		}
		writeJSON(w, http.StatusOK, envelope{Data: out})
	}
}

// attacksOf olayın adreslerine ait saldırı kayıtlarını özetler. Bulgular bir saat geriye bakan pencereyle
// üretildiği için aralık bir saat önceden başlar.
func (s *server) attacksOf(ctx context.Context, x store.Incident) ([]store.Attack, error) {
	var ips []string
	for _, k := range slices.Concat(x.Actors, x.Victims) {
		if !strings.HasPrefix(k, "user:") && !slices.Contains(ips, k) {
			ips = append(ips, k)
		}
	}
	to := x.LastSeen.Add(time.Millisecond)
	from := x.FirstSeen.Add(-time.Hour)
	if m := to.Add(-incidentSpan); from.Before(m) {
		from = m
	}
	return s.Store.AttacksOf(ctx, ips, x.Devids, from, to, incidentAttacks)
}

func (s *server) incidentAttacks(w http.ResponseWriter, r *http.Request) {
	if !s.incidentsReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	x, ok, err := s.Incidents.Store.Get(ctx, r.PathValue("id"))
	if err == nil && !ok {
		writeError(w, http.StatusNotFound, incident.ErrNotFound.Error())
		return
	}
	var list []store.Attack
	if err == nil {
		list, err = s.attacksOf(ctx, x)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]attackJSON, 0, len(list))
	for _, a := range list {
		out = append(out, attackJSON{a.Src, a.Dst, a.Signature, a.Severity, a.Events, a.Passed, ms(a.First), ms(a.Last)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

type habitJSON struct {
	IP      string   `json:"ip"`
	Role    string   `json:"role"`
	Days    int      `json:"days"`
	Targets uint64   `json:"targets"`
	Today   uint64   `json:"today"`
	Clients uint64   `json:"clients"`
	Surged  bool     `json:"surged"`
	Covered []string `json:"covered"`
	Open    []string `json:"open"`
}

// incidentHabits olaydaki yerel cihazların alışılmış davranışını verir: her gün tarama yapan bir
// envanter sunucusu ile bugün taramaya başlayan bir cihaz aynı görünmesin.
func (s *server) incidentHabits(w http.ResponseWriter, r *http.Request) {
	if !s.incidentsReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	x, list, ok := s.incidentOf(ctx, w, r)
	if !ok {
		return
	}
	out := []habitJSON{}
	var ips []string
	for _, k := range x.Actors {
		if a, err := netip.ParseAddr(k); err == nil && a.IsPrivate() && len(ips) < maxHabits {
			ips = append(ips, k)
		}
	}
	if s.Anomalies != nil && len(ips) > 0 {
		got, err := s.Anomalies.Habits(ctx, ips, list)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, h := range got {
			out = append(out, habitJSON{h.Entity, h.Role, h.Days, h.Targets, h.Today, h.Clients, h.Surged, h.Covered, h.Open})
		}
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

func (s *server) incidentPatch(w http.ResponseWriter, r *http.Request) {
	if !s.incidentsReady(w) {
		return
	}
	var body struct {
		Status     string  `json:"status"`
		Resolution string  `json:"resolution"`
		Assignee   *string `json:"assignee"`
		Note       string  `json:"note"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	switch {
	case !slices.Contains([]string{"", incident.New, incident.Investigating, incident.Closed}, body.Status):
		writeError(w, http.StatusBadRequest, "status must be new, investigating or closed")
		return
	case body.Status == incident.Closed && body.Resolution != incident.Handled && body.Resolution != incident.FalsePositive,
		body.Status != incident.Closed && body.Resolution != "":
		writeError(w, http.StatusBadRequest, "resolution must be handled or false_positive when closing")
		return
	case utf8.RuneCountInString(body.Note) > maxIncidentNote:
		writeError(w, http.StatusBadRequest, "note must be at most 1000 characters")
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if body.Assignee != nil && *body.Assignee != "" {
		users, err := s.Users.ListUsers(ctx)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if !slices.ContainsFunc(users, func(u auth.User) bool { return u.Username == *body.Assignee && !u.Disabled }) {
			writeError(w, http.StatusBadRequest, "assignee is not an active user")
			return
		}
	}
	u, _ := auth.FromContext(r.Context())
	x, err := s.Incidents.Apply(ctx, r.PathValue("id"), incident.Change{Status: body.Status, Resolution: body.Resolution, Assignee: body.Assignee, Note: body.Note}, u.Username)
	switch {
	case errors.Is(err, incident.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
		return
	case errors.Is(err, incident.ErrFull):
		writeError(w, http.StatusConflict, err.Error())
		return
	case err != nil:
		s.fail(w, r, err)
		return
	}
	n := note(r)
	n.target = "#" + strconv.FormatUint(uint64(x.Number), 10)
	n.diff(nil, map[string]string{"status": body.Status, "resolution": body.Resolution, "note": body.Note})
	if body.Assignee != nil {
		n.changes = append(n.changes, store.AuditChange{Key: "assignee", New: *body.Assignee})
	}
	list, err := s.Incidents.Store.Members(ctx, x.Anomalies)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: incidentDetail(x, list)})
}

func (s *server) incidentPDF(w http.ResponseWriter, r *http.Request) {
	if !s.incidentsReady(w) || !s.reportsReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	x, list, ok := s.incidentOf(ctx, w, r)
	if !ok {
		return
	}
	note(r).target = "#" + strconv.FormatUint(uint64(x.Number), 10)
	attacks, err := s.attacksOf(ctx, x)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, _ := auth.FromContext(r.Context())
	b, err := s.Reports.Incident(ctx, report.IncidentDoc{Incident: x, Type: incident.Type(x.Kinds), Anomalies: list, Attacks: attacks}, r.URL.Query().Get("lang"), u.Username)
	if err != nil {
		s.reportFail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", `attachment; filename="kyr-olay-`+strconv.FormatUint(uint64(x.Number), 10)+`.pdf"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}
