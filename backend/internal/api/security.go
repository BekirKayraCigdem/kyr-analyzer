package api

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"net/http"
	"net/netip"
	"strings"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// SecurityList izleme listesi ve istisna deposudur; *store.SecurityListStore uygular.
type SecurityList interface {
	List(ctx context.Context) ([]store.SecurityItem, error)
	Put(ctx context.Context, items ...store.SecurityItem) error
	Delete(ctx context.Context, item store.SecurityItem) error
}

var _ SecurityList = (*store.SecurityListStore)(nil)

const (
	flowLimit     = 15
	entityLimit   = 50
	threatIPLimit = 500
)

type totalsJSON struct {
	Events  uint64 `json:"events"`
	Passed  uint64 `json:"passed"`
	Sources uint64 `json:"sources"`
	Targets uint64 `json:"targets"`
}

type flowJSON struct {
	Src        string `json:"src"`
	Dst        string `json:"dst"`
	Signature  string `json:"signature"`
	Signatures uint64 `json:"signatures"`
	Severity   string `json:"severity"`
	Events     uint64 `json:"events"`
	Passed     uint64 `json:"passed"`
	Last       int64  `json:"last"`
}

func toFlows(l []store.ThreatFlow) []flowJSON {
	out := make([]flowJSON, 0, len(l))
	for _, x := range l {
		out = append(out, flowJSON{x.Src, x.Dst, x.Signature, x.Signatures, x.Severity, x.Events, x.Passed, ms(x.Last)})
	}
	return out
}

// threatsOverview saldırı toplamlarını (önceki eşit uzunluktaki dönemle), engellenmeyenleri ve
// saldırgan → hedef eşleşmelerini verir.
func (s *server) threatsOverview(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	src := query.ChooseTop(f, now, false)
	f = query.Snap(f, src)
	prev := f
	prev.From, prev.To = f.From.Add(-f.To.Sub(f.From)), f.From
	ctx, cancel := s.ctx(r)
	defer cancel()
	var t [2]totalsJSON
	for i, x := range []query.Filter{f, prev} {
		v, err := s.Store.ThreatTotals(ctx, x, src)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		t[i] = totalsJSON(v)
	}
	flows, err := s.Store.ThreatFlows(ctx, f, src, false, flowLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	passed, err := s.Store.ThreatFlows(ctx, f, src, true, flowLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, analytic(f, src, 0, map[string]any{"current": t[0], "previous": t[1], "flows": toFlows(flows), "passed": toFlows(passed)}))
}

type entityJSON struct {
	IP        string        `json:"ip"`
	Host      string        `json:"host"`
	Internal  bool          `json:"internal"`
	Score     int           `json:"score"`
	Anomalies []anomalyJSON `json:"anomalies"`
	Threats   uint64        `json:"threats"`
	Severe    uint64        `json:"severe"`
	Passed    uint64        `json:"passed"`
	Last      int64         `json:"last"`
}

// riskEntities adresleri etkin anomali ve saldırı kayıtlarından çıkan riske göre sıralar.
func (s *server) riskEntities(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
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
	src := query.ChooseTop(f, now, false)
	ips, err := s.Store.ThreatIPs(ctx, query.Snap(f, src), src, threatIPLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := []entityJSON{}
	for _, e := range anomaly.Entities(list, ips, entityLimit) {
		a := make([]anomalyJSON, 0, len(e.Anomalies))
		for _, x := range e.Anomalies {
			a = append(a, toAnomaly(x))
		}
		t := e.Threats
		out = append(out, entityJSON{e.IP, s.Directory.Host(e.IP), e.Internal, e.Score, a, t.Critical + t.High + t.Other, t.Critical + t.High, t.Passed, ms(e.Last)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

type securityJSON struct {
	ID        string `json:"id"`
	Type      string `json:"type"`
	Kind      string `json:"kind"`
	Devid     string `json:"devid"`
	Value     string `json:"value"`
	Note      string `json:"note"`
	CreatedBy string `json:"created_by"`
	CreatedAt int64  `json:"created_at"`
}

func (s *server) securityReady(w http.ResponseWriter) bool {
	if s.SecurityList == nil {
		writeError(w, http.StatusServiceUnavailable, "Security list unavailable")
		return false
	}
	return true
}

func (s *server) securityList(w http.ResponseWriter, r *http.Request) {
	if !s.securityReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.SecurityList.List(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]securityJSON, 0, len(list))
	for _, i := range list {
		out = append(out, securityJSON{i.ID, i.Type, i.Kind, i.Devid, i.Value, i.Note, i.CreatedBy, ms(i.CreatedAt)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

// securityAdd bir ya da daha çok değeri ekler; zaten kayıtlı olanlar atlanır.
func (s *server) securityAdd(w http.ResponseWriter, r *http.Request) {
	if !s.securityReady(w) {
		return
	}
	var body struct {
		Type   string   `json:"type"`
		Kind   string   `json:"kind"`
		Devid  string   `json:"devid"`
		Values []string `json:"values"`
		Note   string   `json:"note"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	bad := func(msg string) { writeError(w, http.StatusBadRequest, msg) }
	if utf8.RuneCountInString(body.Note) > 200 {
		bad("note must be at most 200 characters")
		return
	}
	if len(body.Values) == 0 {
		body.Values = []string{""}
	}
	switch body.Type {
	case anomaly.Watch:
		body.Kind, body.Devid = "", ""
		for i, v := range body.Values {
			n, err := anomaly.NormalizeWatch(v)
			if err != nil {
				bad(err.Error())
				return
			}
			body.Values[i] = n
		}
	case anomaly.Exception:
		if body.Kind != "" && !anomaly.Kinds[body.Kind] {
			bad("unknown anomaly kind")
			return
		}
		for i, v := range body.Values {
			v = strings.TrimSpace(v)
			if v == "" && body.Kind == "" {
				bad("an exception needs a kind or a value")
				return
			}
			if utf8.RuneCountInString(v) > 200 || len(body.Devid) > 128 {
				bad("value is too long")
				return
			}
			body.Values[i] = v
		}
	case anomaly.NoSuggest:
		body.Kind, body.Devid = "", ""
		for i, v := range body.Values {
			v = strings.TrimSpace(v)
			if a, err := netip.ParseAddr(v); err == nil {
				v = a.Unmap().String()
			} else if _, err := netip.ParsePrefix(v); err == nil || v == "" || utf8.RuneCountInString(v) > 200 {
				bad("value must be an address or a name")
				return
			}
			body.Values[i] = v
		}
	default:
		bad("type must be watch, exception or no_suggest")
		return
	}
	u, _ := auth.FromContext(r.Context())
	ctx, cancel := s.ctx(r)
	defer cancel()
	s.secMu.Lock()
	defer s.secMu.Unlock()
	list, err := s.SecurityList.List(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	n := note(r)
	n.target = strings.Join(body.Values, ", ")
	n.diff(nil, map[string]string{"type": body.Type, "kind": body.Kind, "devid": body.Devid, "note": strings.TrimSpace(body.Note)})
	key := func(i store.SecurityItem) string {
		return strings.Join([]string{i.Type, i.Kind, i.Devid, i.Value}, "\x00")
	}
	have := map[string]bool{}
	for _, i := range list {
		have[key(i)] = true
	}
	var add []store.SecurityItem
	for _, v := range body.Values {
		b := make([]byte, 8)
		_, _ = rand.Read(b)
		it := store.SecurityItem{ID: hex.EncodeToString(b), Type: body.Type, Kind: body.Kind, Devid: body.Devid, Value: v, Note: strings.TrimSpace(body.Note), CreatedBy: u.Username, CreatedAt: s.Now().UTC()}
		if !have[key(it)] {
			have[key(it)] = true
			add = append(add, it)
		}
	}
	if err := anomaly.CheckLimits(append(list, add...)); err != nil {
		writeError(w, http.StatusConflict, err.Error())
		return
	}
	if err := s.SecurityList.Put(ctx, add...); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, envelope{Data: map[string]int{"added": len(add)}})
}

func (s *server) securityDelete(w http.ResponseWriter, r *http.Request) {
	if !s.securityReady(w) {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	s.secMu.Lock()
	defer s.secMu.Unlock()
	list, err := s.SecurityList.List(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	for _, i := range list {
		if i.ID == r.PathValue("id") {
			note(r).target = i.Value
			note(r).diff(nil, map[string]string{"type": i.Type, "kind": i.Kind, "devid": i.Devid})
			if err := s.SecurityList.Delete(ctx, i); err != nil {
				s.fail(w, r, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
			return
		}
	}
	writeError(w, http.StatusNotFound, "list entry not found")
}
