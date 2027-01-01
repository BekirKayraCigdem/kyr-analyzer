package anomaly

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func (f *fakeSrc) Anomalies(context.Context, time.Time, time.Time, []string, int) ([]store.Anomaly, error) {
	return f.records, f.err
}
func (f *fakeSrc) HostTraits(_ context.Context, ips []string, _ time.Time) (map[string]store.HostTraits, error) {
	f.asked = append(f.asked, ips...)
	return f.traits, nil
}

func TestSuggest(t *testing.T) {
	week := func(n ...uint64) []uint64 { return append(n, make([]uint64, store.TraitDays-len(n))...) }
	rec := func(kind, entity, details string) store.Anomaly {
		return store.Anomaly{Kind: kind, Entity: entity, Severity: High, Status: Resolved, Details: details, LastSeen: t0}
	}
	src := &fakeSrc{
		records: []store.Anomaly{
			rec(Lateral, "10.0.0.1", "{}"), rec(Lateral, "10.0.0.1", "{}"), rec(PortScan, "10.0.0.1", "{}"), // DC; port taraması DC işi değildir
			rec(Lateral, "10.0.0.2", "{}"), rec(PortScan, "10.0.0.2", "{}"), // envanter
			rec(HostSweep, "10.0.0.3", `{"target":"53"}`), rec(HostSweep, "10.0.0.3", `{"target":"445"}`), // DNS
			rec(Lateral, "10.0.0.4", "{}"),                                // yeni başlamış
			rec(Lateral, "10.0.0.5", "{}"),                                // bugün aniden artmış
			rec(Lateral, "10.0.0.6", "{}"), rec(Beacon, "10.0.0.6", "{}"), // başka şüpheli bulgusu var
			rec(Lateral, "10.0.0.7", "{}"), // önerilmesin denmiş
			rec(Lateral, "10.0.0.8", "{}"), // zaten istisna
			rec(Lateral, "10.0.0.9", "{}"), rec(ThreatPassed, "Imza", `{"source":"10.0.0.9"}`),
			rec(PortScan, "8.8.8.8", "{}"), // dış adres
		},
		traits: map[string]store.HostTraits{
			"10.0.0.1": {Targets: week(60, 50, 4, 3, 70), Kerberos: 43, LDAP: 69, DNS: 88},
			"10.0.0.2": {Targets: week(150, 160, 160, 60, 60, 160)},
			"10.0.0.3": {DNS: 20},
			"10.0.0.4": {Targets: week(150, 160)},
			"10.0.0.5": {Targets: week(150, 20, 20, 20, 20, 20)},
			"10.0.0.6": {Targets: week(50, 50, 50, 50, 50, 50)},
			"10.0.0.9": {Targets: week(50, 50, 50, 50, 50, 50)},
		},
	}
	now := t0
	e := NewEngine(src, &memStore{m: map[string]store.Anomaly{}}, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return now }, nil)
	e.Rules = func(context.Context) ([]store.SecurityItem, error) {
		return []store.SecurityItem{{Type: NoSuggest, Value: "10.0.0.7"}, {Type: Exception, Kind: Lateral, Value: "10.0.0.8"}}, nil
	}
	run := func() []string {
		l, err := e.Suggest(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		var out []string
		for _, s := range l {
			out = append(out, fmt.Sprint(s.Entity, s.Role, s.Kinds, s.Days, s.Targets, s.Clients))
		}
		slices.Sort(out)
		return out
	}
	want := []string{
		fmt.Sprint("10.0.0.1", RoleDC, []SuggestKind{{Lateral, 2}}, 3, uint64(70), uint64(43)),
		fmt.Sprint("10.0.0.2", RoleScanner, []SuggestKind{{Lateral, 1}, {PortScan, 1}}, 6, uint64(160), uint64(0)),
		fmt.Sprint("10.0.0.3", RoleDNS, []SuggestKind{{HostSweep, 1}}, 0, uint64(0), uint64(20)),
	}
	if got := run(); !slices.Equal(got, want) {
		t.Errorf("öneriler\n%v\nbeklenen\n%v", got, want)
	}
	for _, h := range []string{"10.0.0.6", "10.0.0.7", "10.0.0.8", "10.0.0.9", "8.8.8.8"} {
		if slices.Contains(src.asked, h) {
			t.Errorf("%s sorulmamalı", h)
		}
	}
	n := len(src.asked)
	run()
	if len(src.asked) != n {
		t.Error("önbellek kullanılmalı")
	}
	now = now.Add(traitTTL)
	if run(); len(src.asked) != 2*n {
		t.Error("önbellek süresi dolunca yeniden okunmalı")
	}
}

func TestSuggestRepeats(t *testing.T) {
	rec := func(kind, entity, status string) store.Anomaly {
		return store.Anomaly{Kind: kind, Entity: entity, Status: status, LastSeen: t0}
	}
	src := &fakeSrc{records: []store.Anomaly{
		rec(UploadSpike, "10.0.0.1", Dismissed), rec(UploadSpike, "10.0.0.1", Dismissed), rec(UploadSpike, "10.0.0.1", Resolved),
		rec(OddHour, "ayse", Dismissed), rec(OddHour, "ayse", Dismissed),
		rec(Beacon, "10.0.0.2", Dismissed), rec(PortScan, "10.0.0.2", Dismissed), // farklı türler
		rec(PasswordSpray, "vpn", Dismissed), rec(PasswordSpray, "vpn", Dismissed),
		rec(OddHour, "ali", Dismissed), rec(OddHour, "ali", Dismissed), // önerilmesin denmiş
	}}
	e := NewEngine(src, &memStore{m: map[string]store.Anomaly{}}, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return t0 }, nil)
	e.Rules = func(context.Context) ([]store.SecurityItem, error) {
		return []store.SecurityItem{{Type: NoSuggest, Value: "ali"}}, nil
	}
	l, err := e.Suggest(context.Background())
	if err != nil || len(l) != 2 || l[0].Entity != "10.0.0.1" || l[0].Role != RoleRepeat || l[0].Kinds[0] != (SuggestKind{UploadSpike, 2}) || l[1].Entity != "ayse" {
		t.Fatalf("%+v %v", l, err)
	}
}

func TestHabits(t *testing.T) {
	src := &fakeSrc{traits: map[string]store.HostTraits{
		"10.0.0.1": {Targets: []uint64{150, 160, 160, 60, 60, 160, 0}},
		"10.0.0.2": {Targets: []uint64{150, 20, 20, 20, 20, 20, 0}},
		"10.0.0.3": {Targets: []uint64{7, 0, 0, 0, 0, 0, 0}},
	}}
	e := NewEngine(src, &memStore{m: map[string]store.Anomaly{}}, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return t0 }, nil)
	var list []store.Anomaly
	for _, ip := range []string{"10.0.0.1", "10.0.0.2", "10.0.0.3"} {
		list = append(list, store.Anomaly{Kind: Lateral, Entity: ip}, store.Anomaly{Kind: Lateral, Entity: ip}, store.Anomaly{Kind: Beacon, Entity: ip})
	}
	got, err := e.Habits(context.Background(), []string{"10.0.0.1", "10.0.0.2", "10.0.0.3", "10.0.0.4"}, list)
	if err != nil || len(got) != 3 {
		t.Fatalf("%+v %v", got, err)
	}
	for i, want := range []string{
		"{10.0.0.1 scanner 6 160 150 0 false [lateral_movement] [beacon]}",
		"{10.0.0.2 scanner 6 150 150 0 true [] [lateral_movement beacon]}", // bugünkü artışı rol açıklamaz
		"{10.0.0.3  0 7 7 0 false [] [lateral_movement beacon]}",
	} {
		if s := fmt.Sprint(got[i]); s != want {
			t.Errorf("%s, beklenen %s", s, want)
		}
	}
}
