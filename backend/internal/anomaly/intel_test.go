package anomaly

import (
	"context"
	"net/netip"
	"testing"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeSrc) IntelContacts(context.Context, query.Filter, []netip.Prefix, func(string) bool, bool) ([]store.IntelContact, error) {
	return f.intel, nil
}

func TestIntelHits(t *testing.T) {
	n := func(s string) []netip.Prefix { return []netip.Prefix{netip.MustParsePrefix(s)} }
	set := intel.NewSet(
		intel.Source{Name: "C2", Kind: intel.Botnet, Entries: intel.Entries{Nets: n("6.6.6.6/32")}},
		intel.Source{Name: "Tarayan", Kind: intel.Attacker, Entries: intel.Entries{Nets: n("7.7.7.0/24")}},
		intel.Source{Name: "Bizim", Kind: intel.Custom, Entries: intel.Entries{Domains: []string{"kotu.example"}}})
	src := &fakeSrc{intel: []store.IntelContact{
		{Devid: "FG1", Host: "10.0.0.5", Value: "7.7.7.1", Domain: false, Out: true, Sessions: 9, Real: 9, Passed: 9},
		{Devid: "FG1", Host: "10.0.0.5", Value: "6.6.6.6", Domain: false, Out: true, Sessions: 2, Real: 2, Passed: 1},
		{Devid: "FG1", Host: "10.0.0.6", Value: "6.6.6.6", Domain: false, Out: true, Sessions: 2, Real: 2, Passed: 0},
		{Devid: "FG1", Host: "10.0.0.7", Value: "www.kotu.example", Domain: true, Out: true, Sessions: 1, Real: 1, Passed: 1},
		{Devid: "FG1", Host: "10.0.0.80", Value: "7.7.7.1", Domain: false, Out: false, Sessions: 3, Real: 3, Passed: 3},
		{Devid: "FG1", Host: "10.0.0.80", Value: "7.7.7.2", Domain: false, Out: false, Sessions: 3, Real: 3, Passed: 3},
		{Devid: "FG1", Host: "10.0.0.81", Value: "6.6.6.6", Domain: false, Out: false, Sessions: 1, Real: 1, Passed: 1},
		{Devid: "FG1", Host: "10.0.0.9", Value: "9.9.9.9", Domain: false, Out: true, Sessions: 1, Real: 1, Passed: 1}, // artık listede değil
		{Devid: "FG1", Host: "10.0.0.33", Value: "6.6.6.6", Out: true, Sessions: 40, Passed: 40, Services: "NTP"},     // yalnız saat eşitleme: bulgu değil
		{Devid: "FG1", Host: "10.0.0.82", Value: "6.6.6.6", Sessions: 5, Passed: 5, Services: "500/UDP"},              // yanıtsız tarama: bulgu değil
	}}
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
