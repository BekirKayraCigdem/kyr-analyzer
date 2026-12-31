package anomaly

import (
	"context"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestNewExposure(t *testing.T) {
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	src := &fakeSrc{
		hours:   []store.DeviceHour{{Devid: "FG1", Hour: now.Add(-200 * time.Hour)}, {Devid: "YENI", Hour: now.Add(-2 * time.Hour)}},
		exposed: []store.Fresh{{Devid: "FG1", Value: "10.0.0.5:3389", Extra: store.RiskRemote, Count: 2}, {Devid: "FG1", Value: "10.0.0.6:443", Count: 1}, {Devid: "YENI", Value: "10.0.0.7:22", Extra: store.RiskRemote, Count: 1}},
	}
	got := map[string]string{}
	for _, d := range detectors {
		if d.kinds[0] != NewExposure {
			continue
		}
		l, err := d.run(context.Background(), src, now, LimitsFor("medium"))
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range l {
			got[f.Entity] = f.Severity
		}
	}
	if len(got) != 2 || got["10.0.0.5:3389"] != High || got["10.0.0.6:443"] != Medium {
		t.Errorf("bulgular = %v", got)
	}
	for in, want := range map[string]string{"10.0.0.5:3389": "10.0.0.5", "[2001:db8::1]:53/udp": "2001:db8::1", "10.0.0.5": "10.0.0.5", "2001:db8::1": "2001:db8::1"} {
		if h := HostPart(in); h != want {
			t.Errorf("%s = %s", in, h)
		}
	}
	for _, v := range []string{"10.0.0.5", "10.0.0.0/24", "10.0.0.5:3389"} {
		rule := []store.SecurityItem{{Type: Exception, Value: v}}
		if !excepted(rule, NewExposure, "FG1", "10.0.0.5:3389") || excepted(rule, NewExposure, "FG1", "10.0.1.5:3389") {
			t.Errorf("istisna %s", v)
		}
	}
}
