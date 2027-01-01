package hostrisk

import (
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

func TestBuild(t *testing.T) {
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	an := func(id, kind, ip, sev, status string) store.Anomaly {
		return store.Anomaly{ID: id, Kind: kind, Devid: "FG1", Entity: ip, Severity: sev, Status: status, Details: "{}", LastSeen: now}
	}
	list := Build(Input{
		Incidents: []store.Incident{
			{ID: "i1", Severity: "high", Status: "new", Actors: []string{"10.0.0.1", "45.9.20.8", "user:ali"}, Victims: []string{"10.0.0.1", "10.0.0.2"}, Anomalies: []string{"a1"}},
			{ID: "i2", Severity: "critical", Status: "closed", Actors: []string{"10.0.0.3"}, Anomalies: []string{"a3"}},
		},
		Anomalies: []store.Anomaly{
			an("a1", anomaly.Beacon, "10.0.0.1", "critical", "open"), // olayla sayılır
			an("a2", anomaly.UploadSpike, "10.0.0.1", "medium", "open"),
			an("a3", anomaly.Beacon, "10.0.0.3", "critical", "ack"), // gereği yapıldı
			an("a4", anomaly.PortScan, "10.0.0.4", "high", "dismissed"),
			an("a5", anomaly.HostSweep, "10.0.0.5", "high", "resolved"),
			an("a6", anomaly.HostSweep, "10.0.0.5", "low", "resolved"),
			an("a7", anomaly.PortScan, "79.124.49.90", "high", "open"), // dış adres
		},
		Services: []store.ExposedService{{IP: "10.0.0.6", Port: 3389, Answered: 2, Devid: "FG2"}, {IP: "10.0.0.6", Port: 443, Answered: 1}, {IP: "90.0.0.1", Port: 443, Local: true}},
		Threats: []store.ThreatIP{{IP: "10.0.0.7", Critical: 100, AsDst: 100}, // yalnız hedef
			{IP: "10.0.0.8", High: 4, AsSrc: 4}, {IP: "10.0.0.9", Critical: 1, AsDst: 1, Passed: 1}, {IP: "8.8.8.8", Critical: 9, AsSrc: 9}},
	})
	want := []struct {
		ip             string
		score, reasons int
		level          string
	}{{"10.0.0.1", 68, 2, "high"}, {"10.0.0.2", 60, 1, "high"}, {"10.0.0.6", 30, 1, "medium"}, {"10.0.0.9", 20, 1, "low"}, {"10.0.0.5", 16, 1, "low"}, {"10.0.0.8", 6, 1, "low"}}
	if len(list) != len(want) {
		t.Fatalf("%d cihaz: %+v", len(list), list)
	}
	for i, w := range want {
		if h := list[i]; h.IP != w.ip || h.Score != w.score || len(h.Reasons) != w.reasons || Level(h.Score) != w.level {
			t.Errorf("%d: %s %d %s %+v; beklenen %+v", i, h.IP, h.Score, Level(h.Score), h.Reasons, w)
		}
	}
	if h := list[0]; len(h.Anomalies) != 2 || h.Reasons[0].Key != "i1" || h.Reasons[1].Key != anomaly.UploadSpike {
		t.Errorf("%+v", h)
	}
	if r := list[4].Reasons[0]; !r.Past || r.Count != 2 || r.Severity != "high" {
		t.Errorf("biten bulgu %+v", r)
	}
	if r := list[2].Reasons[0]; r.Count != 2 || r.Severity != "high" {
		t.Errorf("dışa açık %+v", r)
	}
}

// Kendiliğinden kapanan olayın bulgusu puanda kalır: kimse gereğini yapmamıştır.
func TestQuietIncidentStillCounts(t *testing.T) {
	for res, n := range map[string]int{"quiet": 1, "handled": 0} {
		list := Build(Input{
			Incidents: []store.Incident{{ID: "i1", Severity: "medium", Status: "closed", Resolution: res, Actors: []string{"10.0.0.1"}, Anomalies: []string{"a1"}}},
			Anomalies: []store.Anomaly{{ID: "a1", Kind: anomaly.UploadSpike, Devid: "FG1", Entity: "10.0.0.1", Severity: "high", Status: "resolved", Details: "{}"}},
		})
		got := 0
		for _, h := range list {
			got += len(h.Anomalies)
		}
		if got != n {
			t.Errorf("%s: %+v", res, list)
		}
	}
}
