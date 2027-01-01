package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) Attackers(ctx context.Context, _, now time.Time, _ []string) ([]store.Attacker, uint64, bool, error) {
	ports := make([]uint16, 12)
	return []store.Attacker{
		{IP: "198.51.100.1", Denied: 900, Ports: ports},
		{IP: "198.51.100.2", Denied: 60, Ports: []uint16{22}},                      // konuştuğumuz adres
		{IP: "198.51.100.3", Denied: 60, Ports: []uint16{22}},                      // çalışanın girdiği adres
		{IP: "198.51.100.4", Denied: 5, Attacks: 1, Signatures: []string{"Log4j"}}, // konuşsak da imza saldırıdır
		{IP: "203.0.113.5", Fails: 40, Users: []string{"ali"}},                     // bulguya göre girmiş
		{IP: "203.0.113.6", Attacks: 3, Passed: 1},
		{IP: "203.0.113.7", Denied: 20, Ports: ports, Answered: 2, OpenPorts: []uint16{443}},
		{IP: "2001:db8:1:2::3", Denied: 70},
	}, 20, true, f.wait(ctx)
}
func (f *fakeStore) AttackerDetail(ctx context.Context, ip string, _, now time.Time, _ []string) (store.AttackerDetail, error) {
	f.uploadSrc = ip
	return store.AttackerDetail{Days: []store.AttackerDay{{Day: now, Denied: 3}}, Targets: []store.AttackerTarget{{IP: "203.0.113.9", Port: 22}}, Sigs: []store.AttackerSig{{Name: "Log4j", Count: 2}}, Logins: []store.AttackerLogin{{User: "ali", Fail: 2}}}, f.wait(ctx)
}
func (f *fakeStore) Contacted(_ context.Context, ips []string, _ time.Time) (map[string]bool, error) {
	out := map[string]bool{}
	for _, ip := range ips {
		out[ip] = ip == "198.51.100.2" || ip == "198.51.100.4"
	}
	return out, nil
}
func (f *fakeStore) LoginSources(context.Context, []string, time.Time, time.Time) (map[string]bool, error) {
	return map[string]bool{"198.51.100.3": true}, nil
}
func (f *fakeStore) AttackSources(context.Context, time.Time, int, int) ([]store.AttackSource, error) {
	return nil, nil
}
func (f *fakeStore) BanEffects(_ context.Context, since map[string]time.Time, _ time.Time) (map[string]store.BanEffect, error) {
	out := map[string]store.BanEffect{}
	for ip := range since {
		out[ip] = store.BanEffect{Blocked: 7, Passed: 1, Devids: []string{"FG1"}}
	}
	return out, nil
}

func TestAttackersAPI(t *testing.T) {
	e := newEnv(t)
	e.fs.anomalies = []store.Anomaly{
		{Kind: anomaly.BruteForce, Entity: "203.0.113.5", Status: anomaly.Resolved, Details: `{"success":true}`},
		{Kind: anomaly.PortScan, Entity: "198.51.100.1", Status: anomaly.Dismissed},
	}
	ck := e.loginAs(t, "izle", "dogru")
	var v struct {
		Data struct {
			Attackers      []attackerJSON
			Total, Skipped uint64
			More           bool
			Counts         attackerCounts
		}
	}
	w := e.do("GET", "/api/attackers?days=7", "", "", ck)
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	l := v.Data.Attackers
	got := ""
	for _, a := range l {
		got += a.IP + " " + a.Level + " " + a.Reach + "\n"
	}
	want := "203.0.113.5 high login\n203.0.113.6 high passed\n203.0.113.7 medium service\n198.51.100.4 medium \n198.51.100.1 low \n2001:db8:1:2::3 low \n"
	if got != want {
		t.Errorf("liste:\n%s", got)
	}
	if v.Data.Total != 18 || v.Data.Skipped != 2 || !v.Data.More {
		t.Errorf("toplam = %d, atlanan = %d", v.Data.Total, v.Data.Skipped)
	}
	if l[0].Net != "203.0.113.0/24" || l[5].Net != "2001:db8:1::/48" || len(l[0].Anomalies) != 1 || len(l[4].Anomalies) != 0 {
		t.Errorf("ağ ya da bulgu = %+v", l)
	}
	if c := v.Data.Counts; c != (attackerCounts{In: 3, Exploit: 2, Password: 1, Scan: 3, Nets: 2}) {
		t.Errorf("sayılar = %+v", c)
	}
	w = e.do("GET", "/api/attackers/detail?ip=::ffff:198.51.100.1", "", "", ck)
	if w.Code != 200 || e.fs.uploadSrc != "198.51.100.1" {
		t.Errorf("ayrıntı = %d %q", w.Code, e.fs.uploadSrc)
	}
	for _, x := range []string{"/api/attackers?days=2", "/api/attackers/detail", "/api/attackers/detail?ip=x"} {
		if w := e.do("GET", x, "", "", ck); w.Code != 400 {
			t.Errorf("%s = %d", x, w.Code)
		}
	}
	for _, x := range []string{"/api/attackers", "/api/attackers/detail?ip=198.51.100.1"} {
		if w := e.do("GET", x, "", "", nil); w.Code != 401 {
			t.Errorf("oturumsuz %s = %d", x, w.Code)
		}
	}
}

func (f *fakeStore) LoginFails(context.Context, time.Time, time.Time, int) ([]store.LoginFail, error) {
	return nil, nil
}
func (f *fakeStore) ContactedNets(context.Context, []string, time.Time) (map[string]bool, error) {
	return nil, nil
}
