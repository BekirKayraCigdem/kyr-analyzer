package anomaly

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestVerdict(t *testing.T) {
	for want, list := range map[string][]store.RuleStat{
		QualityQuiet:  {{}},
		QualityNoisy:  {{Total: 9, FalseAlarm: 2, Closed: 7}, {Total: 4, FalseAlarm: 2, Handled: 2}},
		QualityUseful: {{Total: 9, Handled: 1, FalseAlarm: 1}, {Total: 50, Handled: 3, FalseAlarm: 2, Closed: 45}},
		QualityBusy:   {{Total: 20, Closed: 18, Active: 2, Days: [7]uint64{3, 3, 3, 3, 3, 3, 2}}, {Total: 90, Closed: 90, Days: [7]uint64{0, 6, 15}}},
		QualityCalmed: {{Total: 75, Closed: 75, Days: [7]uint64{0, 0, 6, 6, 10, 6}}},
		QualityReview: {{Total: 19, Closed: 19}, {Total: 1, FalseAlarm: 1}, {Total: 40, Closed: 40, Heavy: 5, Days: [7]uint64{40}}, {Total: 40, Closed: 20, Active: 20, Days: [7]uint64{40}}, {Total: 400, Closed: 400, Days: [7]uint64{2}}},
	} {
		for _, s := range list {
			if got := verdict(s); got != want {
				t.Errorf("%+v: %s, beklenen %s", s, got, want)
			}
		}
	}
}

func TestQuality(t *testing.T) {
	got := Quality([]store.RuleStat{{Kind: PortScan, Total: 5, FalseAlarm: 3}, {Kind: Beacon, Total: 2}, {Kind: Lateral, Total: 30, Closed: 30, Days: [7]uint64{30}}, {Kind: "silinmis", Total: 4}},
		[]store.SecurityItem{{Type: Exception, Kind: PortScan, Value: "10.0.0.1"}, {Type: Exception, Kind: Beacon}, {Type: Exception, Kind: HostSweep, Devid: "FG1"}, {Type: Exception, Value: "10.0.0.2"}, {Type: Watch, Kind: DNSTunnel}})
	if len(got) != len(Kinds) {
		t.Fatalf("%d tür, beklenen %d", len(got), len(Kinds))
	}
	if got[0].Kind != PortScan || got[0].Verdict != QualityNoisy || got[0].Exceptions != 1 || got[1].Kind != Lateral || got[1].Verdict != QualityBusy {
		t.Errorf("sıralama: %+v", got[:2])
	}
	for _, q := range got {
		switch q.Kind {
		case Beacon:
			if q.Verdict != QualityOff {
				t.Errorf("tamamı istisna: %+v", q)
			}
		case HostSweep: // yalnız bir cihazda kapalı
			if q.Verdict != QualityQuiet || q.Exceptions != 1 {
				t.Errorf("cihaz istisnası: %+v", q)
			}
		case DNSTunnel:
			if q.Exceptions != 0 {
				t.Errorf("izleme kaydı istisna sayıldı: %+v", q)
			}
		}
	}
}

// Kayıt en kötü anı tutar; ayrıntıda son ölçüm ve en kötü anın saati ayrıca durur.
func TestPeakAndNow(t *testing.T) {
	src := &fakeSrc{fails: []store.LoginFail{{Devid: "FG1", Src: "5.6.7.8", Fails: 9}}}
	st := &memStore{m: map[string]store.Anomaly{}}
	now := t0
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return now }, nil)
	check := func(after time.Duration, fails uint64, observed, last float64, peak time.Duration) {
		t.Helper()
		now = t0.Add(after)
		src.fails[0].Fails = fails
		if err := e.Scan(context.Background()); err != nil {
			t.Fatal(err)
		}
		a := st.only(t)
		var d struct {
			Now      float64 `json:"now"`
			Severity string  `json:"now_severity"`
			PeakAt   int64   `json:"peak_at"`
		}
		if err := json.Unmarshal([]byte(a.Details), &d); err != nil {
			t.Fatal(err)
		}
		if a.Observed != observed || d.Now != last || d.Severity == "" || d.PeakAt != t0.Add(peak).UnixMilli() {
			t.Errorf("%v: %v %+v", after, a.Observed, d)
		}
	}
	check(0, 9, 9, 9, 0)
	check(5*time.Minute, 40, 40, 40, 5*time.Minute)
	check(10*time.Minute, 10, 40, 10, 5*time.Minute)
	if got := withNow(`{"x":1}`, `{}`, Finding{Observed: 3, Severity: Low}, t0, false); got != `{"now":3,"now_severity":"low","x":1}` {
		t.Errorf("saati bilinmeyen eski kayıt: %s", got)
	}
}
