package api

import (
	"errors"
	"net/http"
	"slices"
	"sync"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/hostrisk"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	riskHostLimit    = 1000
	riskHostFindings = 5000 // dış tarayıcıların bulguları iç cihazlarınkini liste dışına itmesin
	riskHostThreats  = 5000
	riskHostItems    = 20 // cihaz başına listelenen servis
)

type riskReasonJSON struct {
	Type     string `json:"type"` // incident | anomaly | exposed | threats
	Key      string `json:"key"`
	Severity string `json:"severity"`
	Count    uint64 `json:"count"`
	Points   int    `json:"points"`
	Past     bool   `json:"past"`
}

// riskFindingJSON cihazın aynı türden bulgularıdır: önem en ağırın, durum (sürüyorsa) sürenin, yoksa en yeninindir.
type riskFindingJSON struct {
	Kind     string `json:"kind"`
	Severity string `json:"severity"`
	Status   string `json:"status"`
	Count    int    `json:"count"`
	Last     int64  `json:"last"`
}

// groupFindings en yeniden eskiye sıralı bulguları türe göre toplar.
func groupFindings(list []store.Anomaly) []riskFindingJSON {
	rank := []string{anomaly.Low, anomaly.Medium, anomaly.High, anomaly.Critical}
	out := []riskFindingJSON{}
	for _, a := range list {
		i := slices.IndexFunc(out, func(x riskFindingJSON) bool { return x.Kind == a.Kind })
		if i < 0 {
			out = append(out, riskFindingJSON{a.Kind, a.Severity, a.Status, 1, ms(a.LastSeen)})
			continue
		}
		x := &out[i]
		x.Count++
		if slices.Index(rank, a.Severity) > slices.Index(rank, x.Severity) {
			x.Severity = a.Severity
		}
		if x.Status == anomaly.Resolved {
			x.Status = a.Status
		}
	}
	return out
}

type riskServiceJSON struct {
	Port     uint16 `json:"port"`
	Proto    string `json:"proto"`
	Ports    int    `json:"ports"`
	Service  string `json:"service"`
	Risk     string `json:"risk"`
	Answered bool   `json:"answered"`
	Last     int64  `json:"last"`
}

type riskHostJSON struct {
	IP        string            `json:"ip"`
	Name      string            `json:"name"`
	Users     []string          `json:"users"`
	Devids    []string          `json:"devids"`
	Score     int               `json:"score"`
	Level     string            `json:"level"`
	Reasons   []riskReasonJSON  `json:"reasons"`
	Incidents []incidentJSON    `json:"incidents"`
	Anomalies []riskFindingJSON `json:"anomalies"`
	Services  []riskServiceJSON `json:"services"`
	Attacks   uint64            `json:"attacks"` // cihazdan çıkan kayıtlar
	Passed    uint64            `json:"passed"`
	Handled   int               `json:"handled"`
	Sent      uint64            `json:"sent"`
	Prev      uint64            `json:"prev"`
	Last      int64             `json:"last"`
}

// riskCounts listelenmeyenler dahil bütün cihazların sayılarıdır.
type riskCounts struct {
	High     int `json:"high"`
	Medium   int `json:"medium"`
	Incident int `json:"incident"`
	Exposed  int `json:"exposed"`
}

// riskHosts yerel cihazları olay, bulgu, dışa açık servis ve saldırı kayıtlarından çıkan riske göre verir.
func (s *server) riskHosts(w http.ResponseWriter, r *http.Request) {
	days, from, now, err := s.accountPeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	devids := r.URL.Query()["devid"]
	ctx, cancel := s.ctx(r)
	defer cancel()
	var (
		in   hostrisk.Input
		rep  store.UploadReport
		errs [5]error
		wg   sync.WaitGroup
	)
	f := query.Filter{From: from, To: now, Devids: devids}
	wg.Go(func() { in.Anomalies, errs[0] = s.Store.Anomalies(ctx, from, now, devids, riskHostFindings) })
	wg.Go(func() { in.Services, _, errs[1] = s.Store.Exposed(ctx, from, now, devids) })
	wg.Go(func() {
		src := query.ChooseTop(f, now, false)
		in.Threats, errs[2] = s.Store.ThreatIPs(ctx, query.Snap(f, src), src, riskHostThreats)
	})
	wg.Go(func() { rep, errs[3] = s.Store.UploadReport(ctx, from, now, devids) })
	wg.Go(func() {
		if s.Incidents == nil {
			return
		}
		list, err := s.Incidents.Store.Since(ctx, from)
		for _, x := range list {
			if len(devids) == 0 || slices.ContainsFunc(x.Devids, func(d string) bool { return slices.Contains(devids, d) }) {
				in.Incidents = append(in.Incidents, x)
			}
		}
		errs[4] = err
	})
	wg.Wait()
	if err := errors.Join(errs[:]...); err != nil {
		s.fail(w, r, err)
		return
	}
	sent := make(map[string]store.UploadHost, len(rep.Hosts))
	for _, h := range rep.Hosts {
		sent[h.IP] = h
	}
	list := hostrisk.Build(in)
	var counts riskCounts
	out := make([]riskHostJSON, 0, min(len(list), riskHostLimit))
	for _, h := range list {
		level := hostrisk.Level(h.Score)
		switch level {
		case "high":
			counts.High++
		case "medium":
			counts.Medium++
		}
		if len(h.Incidents) > 0 {
			counts.Incident++
		}
		if len(h.Services) > 0 {
			counts.Exposed++
		}
		if len(out) == riskHostLimit {
			continue
		}
		u := sent[h.IP]
		j := riskHostJSON{IP: h.IP, Name: s.Directory.Host(h.IP), Users: orEmpty(u.Users), Devids: h.Devids, Score: h.Score, Level: level, Reasons: []riskReasonJSON{}, Incidents: []incidentJSON{},
			Anomalies: groupFindings(h.Anomalies), Services: []riskServiceJSON{}, Attacks: h.Threats.AsSrc, Passed: h.Threats.Passed, Handled: h.Handled, Sent: u.Bytes, Prev: u.Prev, Last: ms(h.Last)}
		for _, d := range u.Devids {
			if !slices.Contains(j.Devids, d) {
				j.Devids = append(j.Devids, d)
			}
		}
		if len(j.Devids) == 0 && len(h.Incidents) > 0 { // bulguları dönem dışında kalan eski açık olay
			j.Devids = h.Incidents[0].Devids
		}
		j.Devids = orEmpty(j.Devids)
		for _, x := range h.Reasons {
			j.Reasons = append(j.Reasons, riskReasonJSON(x))
		}
		for _, x := range h.Incidents {
			j.Incidents = append(j.Incidents, toIncident(x))
		}
		for _, x := range h.Services[:min(len(h.Services), riskHostItems)] {
			name := ""
			if len(x.Services) > 0 {
				name = x.Services[0]
			}
			j.Services = append(j.Services, riskServiceJSON{x.Port, map[uint8]string{6: "tcp", 17: "udp"}[x.Proto], x.Ports, name, posture.ExposedRisk(x, store.PortRisk(x.Port)), x.Answered > 0, ms(x.Last)})
		}
		out = append(out, j)
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": days, "hosts": out, "total": len(list), "counts": counts, "has_prev": rep.HasPrev(from, days)}})
}
