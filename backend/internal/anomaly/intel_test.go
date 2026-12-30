package anomaly

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeSrc) IntelHits(context.Context, time.Time, time.Time, []netip.Prefix, func(string) bool) ([]store.Signal, error) {
	return f.sig["Intel"], nil
}

func TestIntelHits(t *testing.T) {
	n := func(s string) []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix(s)} }
	set := intel.NewSet(
		intel.Source{Name: "C2", Kind: intel.Botnet, Entries: intel.Entries{Nets: n("6.6.6.6/32")}},
		intel.Source{Name: "Tarayan", Kind: intel.Attacker, Entries: intel.Entries{Nets: n("7.7.7.0/24")}},
		intel.Source{Name: "Bizim", Kind: intel.Custom, Entries: intel.Entries{Domains: []string{"kotu.example"}}})
	src := &fakeSrc{sig: map[string][]store.Signal{"Intel": {
		{Devid: "FG1", Entity: "10.0.0.5", Target: "7.7.7.1", Extra: "out", Count: 9, Passed: 9},
		{Devid: "FG1", Entity: "10.0.0.5", Target: "6.6.6.6", Extra: "out", Count: 2, Passed: 1},
		{Devid: "FG1", Entity: "10.0.0.6", Target: "6.6.6.6", Extra: "out", Count: 2},
		{Devid: "FG1", Entity: "10.0.0.7", Target: "www.kotu.example", Extra: "out", Count: 1, Passed: 1},
		{Devid: "FG1", Entity: "10.0.0.80", Target: "7.7.7.1", Extra: "in", Count: 3, Passed: 3},
		{Devid: "FG1", Entity: "10.0.0.80", Target: "7.7.7.2", Extra: "in", Count: 3, Passed: 3},
		{Devid: "FG1", Entity: "10.0.0.81", Target: "6.6.6.6", Extra: "in", Count: 1, Passed: 1},
		{Devid: "FG1", Entity: "10.0.0.9", Target: "9.9.9.9", Extra: "out", Count: 1, Passed: 1}, // artık listede değil
	}}}
	rules := []store.SecurityItem{}
	l := Limits{intel: set, skip: func(k, d, v string) bool { return exceptedValue(rules, k, d, v) }}
	run := func() map[string]Finding {
		list, err := intelHits(context.Background(), src, t0, l)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]Finding{}
		for _, f := range list {
			m[f.Kind+"/"+f.Entity] = f
		}
		return m
	}
	got := run()
	for k, sev := range map[string]string{"intel_contact/10.0.0.5": Critical, "intel_contact/10.0.0.6": High, "intel_contact/10.0.0.7": High, "intel_inbound/10.0.0.80": Low, "intel_inbound/10.0.0.81": Medium} {
		if got[k].Severity != sev {
			t.Errorf("%s: %q, want %q", k, got[k].Severity, sev)
		}
	}
	f := got["intel_contact/10.0.0.5"]
	if len(got) != 5 || f.Observed != 11 || f.Details["peer"] != "6.6.6.6" || f.Details["peers"] != "7.7.7.1" || f.Details["lists"] != "C2, Tarayan" || f.Details["targets"] != 2 {
		t.Errorf("%d bulgu, %+v", len(got), f)
	}
	// Listedeki adrese yazılan istisna o eşleşmeyi düşürür; diğer eşleşmeler kalır.
	rules = append(rules, store.SecurityItem{Type: Exception, Value: "6.6.6.6"}, store.SecurityItem{Type: Exception, Kind: Beacon})
	got = run()
	if len(got) != 3 || got["intel_contact/10.0.0.5"].Severity != Medium {
		t.Errorf("istisna: %+v", got)
	}
	l.intel = nil
	if len(run()) != 0 {
		t.Error("liste yokken bulgu olmamalı")
	}
}
