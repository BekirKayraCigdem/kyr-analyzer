package anomaly

import (
	"context"
	"errors"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestSecurityDetectors(t *testing.T) {
	ctx := context.Background()
	src := &fakeSrc{hours: steady(6, 250, 0), win: []store.DeviceHour{{Devid: "FG1", Logs: 250}}, sig: map[string][]store.Signal{
		"Compromised": {{Devid: "FG1", Entity: "10.0.0.5", Count: 3, Passed: 1, Value: 3}, {Devid: "FG1", Entity: "10.0.0.6", Count: 3, Value: 3}},
		"Unblocked":   {{Devid: "FG1", Entity: "Log4j", Count: 2, Value: 1}},
		"Lateral":     {{Devid: "FG1", Entity: "10.0.0.7", Distinct: 60, Extra: "445"}},
		"DNS":         {{Devid: "FG1", Entity: "10.0.0.8", Distinct: 300, Target: "evil.com"}},
		"Config":      {{Devid: "FG1", Entity: "system.admin", Count: 1, Passed: 1}, {Devid: "FG1", Entity: "firewall.policy", Count: 4}},
		"Beacons":     {{Devid: "FG1", Entity: "10.0.0.9", Count: 40, Value: 60}, {Devid: "YENI", Entity: "10.0.0.9", Count: 40}},
		"Watch":       {{Devid: "FG1", Entity: "6.6.6.6", Target: "10.0.0.5", Extra: "out", Count: 2, Passed: 2}, {Devid: "FG1", Entity: "7.7.7.7", Target: "10.0.0.5", Extra: "in", Count: 2}},
	}}
	st := &memStore{m: map[string]store.Anomaly{}}
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return t0 }, nil)
	rules := []store.SecurityItem{{Type: Watch, Value: "6.6.6.6"}}
	var rulesErr error
	e.Rules = func(context.Context) ([]store.SecurityItem, error) { return rules, rulesErr }
	if err := e.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{
		"compromised_host/10.0.0.5": Critical, "compromised_host/10.0.0.6": High, "threat_passed/Log4j": Critical, "lateral_movement/10.0.0.7": High,
		"dns_tunnel/10.0.0.8": High, "config_change/system.admin": High, "config_change/firewall.policy": Low, "beacon/10.0.0.9": Medium,
		"watchlist_hit/6.6.6.6": Critical, "watchlist_hit/7.7.7.7": Medium,
	}
	state := func() map[string]store.Anomaly {
		m := map[string]store.Anomaly{}
		for _, a := range st.m {
			m[a.Kind+"/"+a.Entity] = a
		}
		return m
	}
	got := state()
	if len(got) != len(want) || len(st.m) != len(want) {
		t.Errorf("bulgular: %+v", got)
	}
	for k, sev := range want {
		if got[k].Severity != sev {
			t.Errorf("%s önem %q, want %q", k, got[k].Severity, sev)
		}
	}
	// İzleme listesi eşleşmesi iç adrese de risk yazar.
	var list []store.Anomaly
	for _, a := range st.m {
		list = append(list, a)
	}
	ents := Entities(list, []store.ThreatIP{{IP: "9.9.9.9", High: 5, AsSrc: 5}, {IP: "10.0.0.1", High: 5, AsDst: 5}}, 50)
	if ents[0].IP != "10.0.0.5" || len(ents[0].Anomalies) != 3 || !ents[0].Internal {
		t.Errorf("en riskli: %+v", ents[0])
	}
	pos := map[string]int{}
	for _, x := range ents {
		pos[x.IP] = x.Score
	}
	if pos["9.9.9.9"] <= pos["10.0.0.1"] || pos["10.0.0.1"] == 0 {
		t.Errorf("saldıran, hedeften riskli olmalı: %v", pos)
	}

	// İstisna: ağa uyan kayıt hemen kapanır ve yeniden açılmaz; diğer türler etkilenmez.
	rules = append(rules, store.SecurityItem{Type: Exception, Kind: Compromised, Value: "10.0.0.0/24"})
	for i := 0; i < 2; i++ {
		if err := e.Scan(ctx); err != nil {
			t.Fatal(err)
		}
	}
	got = state()
	if len(st.m) != len(want) || got["compromised_host/10.0.0.5"].Status != Resolved || got["beacon/10.0.0.9"].Status != Open {
		t.Errorf("istisna: %+v", got)
	}
	// Liste okunamazsa tarama yanlış alarm üretmek yerine hata verir.
	rulesErr = errors.New("ch yok")
	if err := e.Scan(ctx); err == nil {
		t.Error("liste hatası bildirilmeli")
	}
}

func TestCollapse(t *testing.T) {
	f := collapse([]Finding{{Kind: HostSweep, Devid: "A", Entity: "x"}, {Kind: Lateral, Devid: "A", Entity: "x"}, {Kind: HostSweep, Devid: "B", Entity: "x"}, {Kind: NewThreat, Entity: "s"}, {Kind: ThreatPassed, Entity: "s"}})
	if len(f) != 3 {
		t.Errorf("%+v", f)
	}
}

func TestNormalizeWatch(t *testing.T) {
	for in, want := range map[string]string{" 1.2.3.4 ": "1.2.3.4", "::ffff:1.2.3.4": "1.2.3.4", "1.2.3.9/24": "1.2.3.0/24", "2001:db8::1": "2001:db8::1", "*.Kotu.COM.": "kotu.com"} {
		if got, err := NormalizeWatch(in); err != nil || got != want {
			t.Errorf("%q -> %q %v", in, got, err)
		}
	}
	for _, in := range []string{"", "0.0.0.0/0", "localhost", "a b.com", "1.2.3.4/33", "x'); DROP TABLE logs; --", "fe80::1%eth0"} {
		if got, err := NormalizeWatch(in); err == nil {
			t.Errorf("%q kabul edildi: %q", in, got)
		}
	}
	nets := make([]store.SecurityItem, 101)
	for i := range nets {
		nets[i] = store.SecurityItem{Type: Watch, Value: "1.2.3.0/24"}
	}
	if CheckLimits(nets) == nil || CheckLimits(nets[:100]) != nil {
		t.Error("ağ sınırı")
	}
}
