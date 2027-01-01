// Package hostrisk yerel cihazları olay, bulgu, dışa açıklık ve saldırı kayıtlarından çıkan riske göre sıralar.
package hostrisk

import (
	"cmp"
	"math"
	"net/netip"
	"slices"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/store"
)

// Neden türleri.
const (
	ByIncident = "incident"
	ByAnomaly  = "anomaly"
	ByExposed  = "exposed"
	ByThreats  = "threats"
)

// Risk düzeylerinin en düşük puanları.
const (
	HighScore   = 60
	MediumScore = 25
)

// Puanlar 0-100 arasıdır ve Score ile birleşir: çok sayıda küçük neden tek ağır nedeni geçemez.
var (
	incidentPoints = map[string]int{anomaly.Low: 12, anomaly.Medium: 28, anomaly.High: 60, anomaly.Critical: 80}
	anomalyPoints  = map[string]int{anomaly.Low: 8, anomaly.Medium: 20, anomaly.High: 40, anomaly.Critical: 65}
	exposedPoints  = map[string]int{"low": 5, "medium": 15, "high": 30}
)

const (
	passedPoints = 20  // engellenmeyen saldırının hedefi
	threatMax    = 25  // cihazdan çıkan saldırı ve zararlı kayıtları
	pastFactor   = 0.4 // kendiliğinden biten bulgu
)

// Reason puanın bir nedenidir. Key olayın kimliği, bulgunun türü ya da boştur.
type Reason struct {
	Type, Key, Severity string
	Count               uint64
	Points              int
	Past                bool // bulgu artık sürmüyor
}

// Host yerel bir cihazın risk durumudur.
type Host struct {
	IP        string
	Devids    []string
	Score     int
	Reasons   []Reason // ağırdan hafife
	Incidents []store.Incident
	Anomalies []store.Anomaly
	Services  []store.ExposedService
	Threats   store.ThreatIP
	Handled   int // gereği yapılıp kapatılan olaylardaki bulgular; puana girmez
	Last      time.Time
}

// Input hesabın girdisidir.
type Input struct {
	Incidents []store.Incident // kapananlar dahil
	Anomalies []store.Anomaly
	Services  []store.ExposedService
	Threats   []store.ThreatIP
}

// Level puanın düzeyidir.
func Level(score int) string {
	switch {
	case score >= HighScore:
		return anomaly.High
	case score >= MediumScore:
		return anomaly.Medium
	}
	return anomaly.Low
}

func private(s string) (string, bool) {
	a, err := netip.ParseAddr(s)
	if err != nil {
		return "", false
	}
	a = a.Unmap()
	return a.String(), a.IsPrivate()
}

// total bağımsız olasılıklar gibi toplar.
func total(list []Reason) int {
	rest := 1.0
	for _, r := range list {
		rest *= 1 - float64(r.Points)/100
	}
	return int(math.Round(100 * (1 - rest)))
}

// Build cihazları en riskliden başlayarak verir; nedeni olmayan cihaz listelenmez.
func Build(in Input) []Host {
	by := map[string]*Host{}
	at := func(ip string, devids ...string) *Host {
		h := by[ip]
		if h == nil {
			h = &Host{IP: ip}
			by[ip] = h
		}
		for _, d := range devids {
			if d != "" && !slices.Contains(h.Devids, d) {
				h.Devids = append(h.Devids, d)
			}
		}
		return h
	}
	seen := func(h *Host, t time.Time) {
		if t.After(h.Last) {
			h.Last = t
		}
	}

	// Açık olaydaki bulgular olayla birlikte sayılır, kullanıcının kapattığı olaydakiler hiç sayılmaz.
	// Kendiliğinden kapanan olaya kimse bakmamıştır: bulguları tek başına sayılmayı sürdürür.
	open, closed := map[string]bool{}, map[string]bool{}
	for _, x := range in.Incidents {
		for _, id := range x.Anomalies {
			switch {
			case x.Status != incident.Closed:
				open[id] = true
			case x.Resolution != incident.Quiet:
				closed[id] = true
			}
		}
		if x.Status == incident.Closed {
			continue
		}
		done := map[string]bool{}
		for _, k := range slices.Concat(x.Actors, x.Victims) {
			ip, ok := private(k)
			if !ok || done[ip] {
				continue
			}
			done[ip] = true
			h := at(ip) // olayın öbür cihazları bu adresi görmemiş olabilir
			h.Incidents = append(h.Incidents, x)
			h.Reasons = append(h.Reasons, Reason{Type: ByIncident, Key: x.ID, Severity: x.Severity, Count: 1, Points: incidentPoints[x.Severity]})
			seen(h, x.LastSeen)
		}
	}

	type group struct {
		ip, kind string
	}
	kinds := map[group]*Reason{}
	for _, a := range in.Anomalies {
		if a.Status == anomaly.Dismissed {
			continue
		}
		for _, k := range incident.Addresses(a) {
			ip, ok := private(k)
			if !ok {
				continue
			}
			h := at(ip, a.Devid)
			if closed[a.ID] && !open[a.ID] {
				h.Handled++
				continue
			}
			h.Anomalies = append(h.Anomalies, a)
			seen(h, a.LastSeen)
			if open[a.ID] && slices.ContainsFunc(h.Incidents, func(x store.Incident) bool { return slices.Contains(x.Anomalies, a.ID) }) {
				continue
			}
			p, past := anomalyPoints[a.Severity], a.Status == anomaly.Resolved
			if past {
				p = int(math.Round(float64(p) * pastFactor))
			}
			r := kinds[group{ip, a.Kind}]
			if r == nil {
				r = &Reason{Type: ByAnomaly, Key: a.Kind, Severity: a.Severity, Past: past}
				kinds[group{ip, a.Kind}] = r
			}
			r.Count++
			if p > r.Points {
				r.Points, r.Severity = p, a.Severity
			}
			r.Past = r.Past && past
		}
	}
	for g, r := range kinds {
		by[g.ip].Reasons = append(by[g.ip].Reasons, *r)
	}

	worst := map[string]*Reason{}
	for _, s := range in.Services {
		if s.Local {
			continue // güvenlik duvarının kendi servisi
		}
		h := at(s.IP, s.Devid)
		h.Services = append(h.Services, s)
		seen(h, s.Last)
		risk := posture.ExposedRisk(s, store.PortRisk(s.Port))
		r := worst[s.IP]
		if r == nil {
			r = &Reason{Type: ByExposed}
			worst[s.IP] = r
		}
		r.Count += uint64(max(s.Ports, 1))
		if p := exposedPoints[risk]; p > r.Points {
			r.Points, r.Severity = p, risk
		}
	}
	for ip, r := range worst {
		by[ip].Reasons = append(by[ip].Reasons, *r)
	}

	for _, t := range in.Threats {
		ip, ok := private(t.IP)
		if !ok {
			continue
		}
		r := Reason{Type: ByThreats, Count: t.AsSrc, Severity: anomaly.Medium}
		if t.AsSrc > 0 {
			r.Key = "src"
			own := float64(t.AsSrc) / float64(t.AsSrc+t.AsDst) // önem sayıları iki yönü birlikte tutar
			r.Points = int(min(2*math.Log2(1+own*(4*float64(t.Critical)+2*float64(t.High)+0.25*float64(t.Other))), threatMax))
		} else if t.Passed > 0 {
			// Yalnız hedef alınmak neden değildir: internete açık her sunucu sürekli yoklanır.
			r.Key, r.Count, r.Points = "passed", t.Passed, passedPoints
		}
		if r.Points == 0 {
			continue
		}
		h := at(ip)
		h.Threats = t
		seen(h, t.Last)
		told := slices.ContainsFunc(h.Anomalies, func(a store.Anomaly) bool { return a.Kind == anomaly.ThreatPassed })
		if r.Key == "passed" && told {
			continue // aynı saldırıyı bulgu zaten anlatıyor
		}
		h.Reasons = append(h.Reasons, r)
	}

	out := make([]Host, 0, len(by))
	for _, h := range by {
		if len(h.Reasons) == 0 {
			continue
		}
		slices.SortFunc(h.Reasons, func(a, b Reason) int {
			return cmp.Or(b.Points-a.Points, cmp.Compare(a.Type, b.Type), cmp.Compare(a.Key, b.Key))
		})
		slices.SortStableFunc(h.Anomalies, func(a, b store.Anomaly) int { return b.LastSeen.Compare(a.LastSeen) })
		slices.Sort(h.Devids)
		h.Score = total(h.Reasons)
		out = append(out, *h)
	}
	slices.SortFunc(out, func(a, b Host) int {
		return cmp.Or(b.Score-a.Score, b.Last.Compare(a.Last), cmp.Compare(a.IP, b.IP))
	})
	return out
}
