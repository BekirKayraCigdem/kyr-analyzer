package api

import (
	"context"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// PolicyMarks incelenen kuralların deposudur; *store.PolicyMarkStore uygular.
type PolicyMarks interface {
	List(ctx context.Context) ([]store.PolicyMark, error)
	Put(ctx context.Context, m store.PolicyMark) error
}

var _ PolicyMarks = (*store.PolicyMarkStore)(nil)

const day = 24 * time.Hour

var policyPeriods = []int{30, 60, 90, 180, 365}

type policyJSON struct {
	Devid    string   `json:"devid"`
	VD       string   `json:"vd"`
	Key      string   `json:"key"`
	ID       uint32   `json:"id"`
	Name     string   `json:"name"`
	Finding  string   `json:"finding"`
	Sessions uint64   `json:"sessions"`
	Blocked  uint64   `json:"blocked"`
	Bytes    uint64   `json:"bytes"`
	Days     uint64   `json:"days"`
	Srcs     uint64   `json:"srcs"`
	Dsts     uint64   `json:"dsts"`
	Ports    uint64   `json:"ports"`
	Services []string `json:"services"`
	SrcIfs   []string `json:"srcifs"`
	DstIfs   []string `json:"dstifs"`
	First    int64    `json:"first"`
	Last     int64    `json:"last"`
	Idle     int64    `json:"idle"` // cihazın son kaydından geriye, kaç gündür kayıt yok
	Done     int64    `json:"done"` // incelendi işareti; yoksa 0
	DoneBy   string   `json:"done_by"`
}

type policyDeviceJSON struct {
	Devid string `json:"devid"`
	Since int64  `json:"since"`
	Last  int64  `json:"last"`
	Days  int64  `json:"days"` // kural kaydı bulunan süre; dönemden kısaysa kullanılmayan kural söylenemez
}

// policies kuralları bulgularıyla verir; kullanım sayıları son `days` gün içindir.
func (s *server) policies(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	days := policyPeriods[0]
	if x := v.Get("days"); x != "" {
		n, err := strconv.Atoi(x)
		if err != nil || !slices.Contains(policyPeriods, n) {
			s.fail(w, r, &query.Error{Msg: "days must be 30, 60, 90, 180 or 365"})
			return
		}
		days = n
	}
	now := s.Now()
	period := time.Duration(days) * day
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.Policies(ctx, now.Add(-period), now, v["devid"])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type key struct{ dev, vd, k string }
	marks := map[key]store.PolicyMark{}
	if s.PolicyMarks != nil {
		l, err := s.PolicyMarks.List(ctx)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, m := range l {
			marks[key{m.Devid, m.VD, m.Key}] = m
		}
	}
	spans := posture.PolicySpans(list)
	out := make([]policyJSON, 0, len(list))
	for _, p := range list {
		d := spans[p.Devid]
		j := policyJSON{Devid: p.Devid, VD: p.VD, Key: p.Key, ID: p.ID, Name: p.Name, Finding: posture.PolicyFinding(p, d, period), Sessions: p.Sessions, Blocked: p.Blocked,
			Bytes: p.Sent + p.Rcvd, Days: p.Days, Srcs: p.Srcs, Dsts: p.Dsts, Ports: p.Ports, Services: orEmpty(p.Services), SrcIfs: orEmpty(p.SrcIfs), DstIfs: orEmpty(p.DstIfs),
			First: ms(p.First), Last: ms(p.Last), Idle: int64(d.Last.Sub(p.Last) / day)}
		// İşaretten sonra yeniden kullanılıp yine duran kural yeni bir bulgudur.
		if m, ok := marks[key{p.Devid, p.VD, p.Key}]; ok && j.Finding != "" && m.Finding == j.Finding && (j.Finding != posture.PolicyUnused || !p.Last.After(m.At)) {
			j.Done, j.DoneBy = ms(m.At), m.By
		}
		out = append(out, j)
	}
	devs := make([]policyDeviceJSON, 0, len(spans))
	for id, d := range spans {
		devs = append(devs, policyDeviceJSON{id, ms(d.First), ms(d.Last), int64(d.Last.Sub(d.First) / day)})
	}
	slices.SortFunc(devs, func(a, b policyDeviceJSON) int { return strings.Compare(a.Devid, b.Devid) })
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": days, "devices": devs, "policies": out}})
}

func orEmpty(l []string) []string {
	if l == nil {
		return []string{}
	}
	return l
}

// policyMark bir bulguyu incelendi diye işaretler ya da işareti kaldırır.
func (s *server) policyMark(w http.ResponseWriter, r *http.Request) {
	if s.PolicyMarks == nil {
		writeError(w, http.StatusServiceUnavailable, "Policy marks unavailable")
		return
	}
	var body struct {
		Devid   string `json:"devid"`
		VD      string `json:"vd"`
		Key     string `json:"key"`
		Finding string `json:"finding"`
		Done    bool   `json:"done"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if !slices.Contains([]string{posture.PolicyUnused, posture.PolicyBroad, posture.PolicyLow}, body.Finding) {
		writeError(w, http.StatusBadRequest, "unknown policy finding")
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	now := s.Now()
	list, err := s.Store.Policies(ctx, now, now, []string{body.Devid})
	if err != nil {
		s.fail(w, r, err)
		return
	}
	i := slices.IndexFunc(list, func(p store.Policy) bool {
		return p.Devid == body.Devid && p.VD == body.VD && p.Key == body.Key
	})
	if i < 0 {
		writeError(w, http.StatusNotFound, "policy not found")
		return
	}
	u, _ := auth.FromContext(r.Context())
	m := store.PolicyMark{Devid: body.Devid, VD: body.VD, Key: body.Key, Finding: body.Finding, By: u.Username}
	if body.Done {
		m.At = now
	}
	n := note(r)
	n.target = body.Key
	if name := list[i].Name; name != "" && name != body.Key {
		n.target = name + " (" + body.Key + ")"
	}
	n.set("devid", body.Devid)
	n.set("finding", body.Finding)
	n.set("done", strconv.FormatBool(body.Done))
	if err := s.PolicyMarks.Put(ctx, m); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
