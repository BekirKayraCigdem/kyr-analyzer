package posture

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"math"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

var now = time.Date(2026, 12, 31, 22, 30, 0, 0, time.UTC)

func dev(id string, ago time.Duration) store.DeviceRow {
	return store.DeviceRow{Devid: id, Status: "active", LastSeen: now.Add(-ago)}
}
func anom(kind, sev, devid, entity string) store.Anomaly {
	return store.Anomaly{Kind: kind, Severity: sev, Devid: devid, Entity: entity, Status: anomaly.Open}
}
func reason(r Report, kind string) *Reason {
	for i := range r.Reasons {
		if r.Reasons[i].Kind == kind {
			return &r.Reasons[i]
		}
	}
	return nil
}

func TestAreasSum(t *testing.T) {
	var sum float64
	for _, a := range Areas {
		sum += a.Max
	}
	if sum != 100 {
		t.Fatalf("alan payları toplamı %v", sum)
	}
	for k, a := range areaOf {
		if a == "" {
			continue
		}
		if !anomaly.Kinds[k] {
			t.Errorf("bilinmeyen tür %s", k)
		}
	}
}

func TestClean(t *testing.T) {
	r := Compute(Input{Now: now, Devices: []store.DeviceRow{dev("A", time.Minute)}}, nil)
	if !r.HasData || r.Score != 100 || r.Level != Good || len(r.Reasons) != 0 || len(r.Areas) != len(Areas) {
		t.Errorf("temiz = %+v", r)
	}
	if r := Compute(Input{Now: now, Devices: []store.DeviceRow{{Devid: "elle", LastSeen: time.Unix(0, 0)}}}, nil); r.HasData {
		t.Error("hiç kayıt göndermemiş cihaz veri sayıldı")
	}
}

func TestReasons(t *testing.T) {
	ack := anom(anomaly.PortScan, anomaly.Medium, "A", "10.0.0.9")
	ack.Status = anomaly.Ack
	closed := anom(anomaly.Beacon, anomaly.Critical, "A", "10.0.0.1")
	closed.Status = anomaly.Resolved
	in := Input{Now: now, Devices: []store.DeviceRow{dev("A", time.Minute), dev("B", time.Hour), {Devid: "C", Status: "blocked", LastSeen: now.Add(-99 * time.Hour)}},
		Anomalies: []store.Anomaly{ack, closed, anom(anomaly.PortScan, anomaly.High, "A", "10.0.0.8"), anom(anomaly.LogDrop, anomaly.High, "B", ""), anom(anomaly.BruteForce, anomaly.High, "B", "1.2.3.4"), anom(anomaly.NewExposure, anomaly.High, "A", "x")},
		Exposed:   []store.ExposedService{{Devid: "A", IP: "10.0.0.5", Port: 3389, Answered: 1}, {Devid: "A", IP: "10.0.0.6", Port: 443, Answered: 5, Attacks: 2}, {Devid: "A", IP: "10.0.0.7", Port: 443, Answered: 5}},
		Policies: []store.Policy{{Devid: "A", VD: "root", Key: "1", Name: "genis", Last: now, Sessions: 9, Ports: 99, Dsts: 99}, {Devid: "A", VD: "root", Key: "2", Last: now.Add(-40 * day)},
			{Devid: "A", VD: "root", Key: "3", Last: now, Sessions: 9, Ports: 99, Dsts: 99}},
		Marks: []store.PolicyMark{{Devid: "A", VD: "root", Key: "3", Finding: PolicyBroad}}}
	r := Compute(in, nil)
	if len(r.Reasons) != 7 || reason(r, anomaly.LogDrop) != nil || reason(r, anomaly.Beacon) != nil || r.Critical {
		t.Fatalf("nedenler = %+v", r.Reasons)
	}
	if x := reason(r, anomaly.PortScan); x.Count != 2 || x.Severity != anomaly.High || x.Subjects[0].Name != "10.0.0.8" || x.Area != Attack {
		t.Errorf("tarama = %+v", x)
	}
	if x := reason(r, ExposedHigh); x.Subjects[0].Name != "10.0.0.5:3389" {
		t.Errorf("servis = %+v", x)
	}
	if x := reason(r, RuleBroad); x.Count != 1 || x.Subjects[0].Name != "genis" {
		t.Errorf("kural = %+v", x)
	}
	if x := reason(r, RuleUnused); x.Subjects[0].Name != "2" {
		t.Errorf("adsız kural = %+v", x)
	}
	var sum float64
	for i, x := range r.Reasons {
		sum += x.Points
		if i > 0 && x.Points > r.Reasons[i-1].Points {
			t.Error("sıra bozuk")
		}
	}
	if math.Abs(100-sum-float64(r.Score)) > 1 {
		t.Errorf("puan %d, düşenler %v", r.Score, sum)
	}
	if b := Compute(in, []string{"B"}); len(b.Reasons) != 2 || b.Score <= r.Score {
		t.Errorf("tek cihaz = %+v", b)
	}
}

func TestScale(t *testing.T) {
	score := func(l ...store.Anomaly) Report {
		return Compute(Input{Now: now, Devices: []store.DeviceRow{dev("A", 0)}, Anomalies: l}, nil)
	}
	one := score(anom(anomaly.PortScan, anomaly.Medium, "A", "x"))
	var many []store.Anomaly
	for range 100 {
		many = append(many, anom(anomaly.PortScan, anomaly.Medium, "A", "x"))
	}
	lots := score(many...)
	crit := score(anom(anomaly.Compromised, anomaly.Critical, "A", "x"))
	if !(one.Score > lots.Score && lots.Score >= 70) || one.Level != Good {
		t.Errorf("tek %d, yüz %d", one.Score, lots.Score)
	}
	if crit.Level != Weak || !crit.Critical {
		t.Errorf("kritik = %+v", crit)
	}
	loud := score(anom(anomaly.LogSpike, anomaly.Critical, "A", ""), anom(anomaly.NewThreat, anomaly.Critical, "A", "imza"))
	if loud.Critical || loud.Score < 90 || loud.Reasons[0].Severity != anomaly.Critical {
		t.Errorf("gürültülü türler = %+v", loud)
	}
	for s, want := range map[int]string{100: Good, 85: Good, 84: Fair, 65: Fair, 64: Weak, 40: Weak, 39: CritLvl} {
		if got := level(s, false); got != want {
			t.Errorf("%d = %s", s, got)
		}
	}
}

type fake struct {
	slow int
	put  []store.PostureDay
	from string
	err  error
	none bool
}

func (f *fake) Devices(context.Context, time.Time) ([]store.DeviceRow, error) {
	if f.none {
		return nil, nil
	}
	return []store.DeviceRow{dev("A", 0), {Devid: "elle", LastSeen: time.Unix(0, 0)}}, f.err
}
func (f *fake) Anomalies(context.Context, time.Time, time.Time, []string, int) ([]store.Anomaly, error) {
	return []store.Anomaly{anom(anomaly.BruteForce, anomaly.High, "", "x")}, nil
}
func (f *fake) Exposed(context.Context, time.Time, time.Time, []string) ([]store.ExposedService, map[string]time.Time, error) {
	f.slow++
	return nil, nil, nil
}
func (f *fake) Policies(context.Context, time.Time, time.Time, []string) ([]store.Policy, error) {
	return nil, nil
}
func (f *fake) Put(_ context.Context, l []store.PostureDay, _ time.Time) error { f.put = l; return nil }
func (f *fake) History(_ context.Context, _, from string) ([]store.PostureDay, error) {
	f.from = from
	return nil, nil
}

func TestService(t *testing.T) {
	f, at, ctx := &fake{}, now, context.Background()
	s := &Service{Src: f, Hist: f, Loc: time.FixedZone("TR", 3*3600), Now: func() time.Time { return at }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	for range 2 {
		if ok, err := s.Record(ctx); err != nil || !ok {
			t.Fatal(ok, err)
		}
	}
	// 22:30 UTC, yerel saatte ertesi gündür; cihazsız bulgu yalnız toplam puanı düşürür.
	if len(f.put) != 2 || f.put[0].Day != "2027-01-01" || f.put[0].Score >= 100 || f.put[1] != (store.PostureDay{Day: "2027-01-01", Devid: "A", Score: 100}) {
		t.Errorf("kayıt = %+v", f.put)
	}
	if f.slow != 1 {
		t.Errorf("ağır sorgu %d kez", f.slow)
	}
	at = at.Add(slowTTL)
	_, _ = s.Load(ctx)
	if f.slow != 2 {
		t.Error("önbellek yenilenmedi")
	}
	if _, _ = s.History(ctx, "", 30); f.from != "2026-12-03" {
		t.Errorf("başlangıç = %s", f.from)
	}
	f.err = errors.New("x")
	if _, err := s.Record(ctx); err == nil {
		t.Error("hata yutuldu")
	}
	f.err, f.none = nil, true
	if ok, err := s.Record(ctx); ok || err != nil || len(f.put) != 0 {
		t.Errorf("cihaz yokken = %v %v %+v", ok, err, f.put)
	}
}
