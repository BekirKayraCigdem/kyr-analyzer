package api

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	exposedNew  = 14 * day // bundan kısa süre önce ilk kez görülen servis yenidir
	exposedBase = 7 * day  // cihazın geçmişi, servis açılmadan en az bu kadar önce başlamalı
)

var exposedPeriods = []int{7, 30, 90}

type exposedPolicy struct {
	ID   uint32 `json:"id"`
	Name string `json:"name"`
}

type exposedJSON struct {
	Devid         string          `json:"devid"`
	VD            string          `json:"vd"`
	Local         bool            `json:"local"`
	IP            string          `json:"ip"`
	Port          uint16          `json:"port"`
	Proto         string          `json:"proto"`
	Ports         int             `json:"ports"`
	Public        []string        `json:"public"`
	Services      []string        `json:"services"`
	Apps          []string        `json:"apps"`
	Policies      []exposedPolicy `json:"policies"`
	Countries     []string        `json:"countries"`
	Sessions      uint64          `json:"sessions"`
	Answered      uint64          `json:"answered"`
	Bytes         uint64          `json:"bytes"`
	Srcs          uint64          `json:"srcs"`
	Attacks       uint64          `json:"attacks"`
	AttacksPassed uint64          `json:"attacks_passed"`
	Signatures    []string        `json:"signatures"`
	Group         string          `json:"group"` // hassas servis grubu; boş: değil
	Risk          string          `json:"risk"`
	New           bool            `json:"new"`
	First         int64           `json:"first"`
	Last          int64           `json:"last"`
}

// exposedRisk: yanıt veren hassas servis ya da engellenmeyen saldırı yüksek; yalnız biri eksikse orta.
func exposedRisk(s store.ExposedService, group string) string {
	switch {
	case s.AttacksPassed > 0 || group != "" && s.Answered > 0:
		return "high"
	case s.Attacks > 0 || group != "":
		return "medium"
	}
	return "low"
}

// exposed internetten ulaşılabilen servisleri verir; sayılar son `days` gün içindir.
func (s *server) exposed(w http.ResponseWriter, r *http.Request) {
	v := r.URL.Query()
	days := 30
	if x := v.Get("days"); x != "" {
		n, err := strconv.Atoi(x)
		if err != nil || !slices.Contains(exposedPeriods, n) {
			s.fail(w, r, &query.Error{Msg: "days must be 7, 30 or 90"})
			return
		}
		days = n
	}
	now := s.Now()
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, since, err := s.Store.Exposed(ctx, now.Add(-time.Duration(days)*day), now, v["devid"])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]exposedJSON, 0, len(list))
	for _, x := range list {
		group := store.PortRisk(x.Port)
		j := exposedJSON{Devid: x.Devid, VD: x.VD, Local: x.Local, IP: x.IP, Port: x.Port, Proto: map[uint8]string{6: "tcp", 17: "udp"}[x.Proto], Ports: x.Ports, Public: orEmpty(x.Public), Services: orEmpty(x.Services),
			Apps: orEmpty(x.Apps), Policies: []exposedPolicy{}, Countries: orEmpty(x.Countries), Sessions: x.Sessions, Answered: x.Answered, Bytes: x.Sent + x.Rcvd, Srcs: x.Srcs, Attacks: x.Attacks, AttacksPassed: x.AttacksPassed,
			Signatures: orEmpty(x.Signatures), Group: group, Risk: exposedRisk(x, group), First: ms(x.First), Last: ms(x.Last)}
		for _, p := range x.Policies {
			id, name, _ := strings.Cut(p, "|")
			n, _ := strconv.ParseUint(id, 10, 32)
			j.Policies = append(j.Policies, exposedPolicy{uint32(n), name})
		}
		start, ok := since[x.Devid]
		j.New = ok && now.Sub(x.First) < exposedNew && x.First.Sub(start) >= exposedBase
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": days, "services": out}})
}
