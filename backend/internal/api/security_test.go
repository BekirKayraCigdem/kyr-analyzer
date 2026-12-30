package api

import (
	"context"
	"strings"
	"testing"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) ThreatTotals(ctx context.Context, fl query.Filter, _ query.Source) (store.ThreatTotals, error) {
	f.totalsF = append(f.totalsF, fl)
	return store.ThreatTotals{Events: uint64(len(f.totalsF)), Passed: 1}, f.wait(ctx)
}
func (f *fakeStore) ThreatFlows(ctx context.Context, _ query.Filter, _ query.Source, passed bool, _ int) ([]store.ThreatFlow, error) {
	x := store.ThreatFlow{Src: "1.1.1.1", Dst: "10.0.0.1", Signature: "tum", Last: fixedNow}
	if passed {
		x.Signature = "gecen"
	}
	return []store.ThreatFlow{x}, f.wait(ctx)
}
func (f *fakeStore) ThreatIPs(ctx context.Context, _ query.Filter, _ query.Source, _ int) ([]store.ThreatIP, error) {
	return []store.ThreatIP{{IP: "10.0.0.9", Critical: 2, High: 1, Other: 4, AsSrc: 7, Last: fixedNow}}, f.wait(ctx)
}

type memSec struct{ items []store.SecurityItem }

func (m *memSec) List(context.Context) ([]store.SecurityItem, error) {
	return append([]store.SecurityItem{}, m.items...), nil
}
func (m *memSec) Put(_ context.Context, l ...store.SecurityItem) error {
	m.items = append(m.items, l...)
	return nil
}
func (m *memSec) Delete(_ context.Context, i store.SecurityItem) error {
	for n := range m.items {
		if m.items[n].ID == i.ID {
			m.items = append(m.items[:n], m.items[n+1:]...)
			return nil
		}
	}
	return nil
}

func TestThreatOverviewAndRisk(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/threats/overview", "", "", ck)
	for _, want := range []string{`"current":{"events":1`, `"previous":{"events":2`, `"signature":"tum"`, `"signature":"gecen"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s yok: %s", want, w.Body)
		}
	}
	cur, prev := e.fs.totalsF[0], e.fs.totalsF[1]
	if !prev.To.Equal(cur.From) || prev.To.Sub(prev.From) != cur.To.Sub(cur.From) {
		t.Errorf("önceki dönem: %+v %+v", cur, prev)
	}
	e.fs.anomalies = []store.Anomaly{{ID: "a1", Kind: "port_scan", Entity: "10.0.0.9", Severity: "critical", Status: "open", Details: "{}"}}
	w = e.do("GET", "/api/risk/entities", "", "", ck)
	for _, want := range []string{`"ip":"10.0.0.9"`, `"internal":true`, `"threats":7`, `"severe":3`, `"id":"a1"`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s yok: %s", want, w.Body)
		}
	}
	if w := e.do("GET", "/api/risk/entities", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz: %d", w.Code)
	}
}

func TestSecurityList(t *testing.T) {
	const js, path = "application/json", "/api/security/list"
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("GET", path, "", "", ck); w.Code != 503 {
		t.Fatalf("deposuz: %d", w.Code)
	}
	m := &memSec{}
	e.sec = m
	e.rebuild()
	if w := e.do("POST", path, js, `{"type":"watch","values":["1.2.3.4","*.Kotu.com","1.2.3.4"],"note":"not"}`, ck); w.Code != 201 || !strings.Contains(w.Body.String(), `"added":2`) {
		t.Fatalf("ekle: %d %s", w.Code, w.Body)
	}
	if m.items[1].Value != "kotu.com" || m.items[0].CreatedBy != "admin" {
		t.Errorf("kayıt: %+v", m.items)
	}
	if w := e.do("POST", path, js, `{"type":"exception","kind":"port_scan","devid":"FG1","values":["10.0.0.0/24"]}`, ck); w.Code != 201 {
		t.Errorf("istisna: %d %s", w.Code, w.Body)
	}
	if w := e.do("POST", path, js, `{"type":"no_suggest","kind":"port_scan","values":["::ffff:10.0.0.1"]}`, ck); w.Code != 201 || m.items[3].Value != "10.0.0.1" || m.items[3].Kind != "" {
		t.Errorf("önerme kaydı: %d %+v", w.Code, m.items)
	}
	for _, b := range []string{`{"type":"no_suggest"}`, `{"type":"no_suggest","values":["10.0.0.0/8"]}`, `{"type":"watch"}`, `{"type":"watch","values":["1.1.1.1","abc"]}`, `{"type":"exception"}`, `{"type":"exception","kind":"yok"}`, `{"type":"x"}`} {
		if w := e.do("POST", path, js, b, ck); w.Code != 400 {
			t.Errorf("%s: %d", b, w.Code)
		}
	}
	if len(m.items) != 4 {
		t.Errorf("hatalı istek kayıt bıraktı: %+v", m.items)
	}
	if w := e.do("GET", path, "", "", ck); !strings.Contains(w.Body.String(), `"value":"10.0.0.0/24"`) {
		t.Errorf("liste: %s", w.Body)
	}
	if w := e.do("DELETE", path+"/"+m.items[0].ID, "", "", ck); w.Code != 204 || len(m.items) != 3 {
		t.Errorf("sil: %d", w.Code)
	}
	if w := e.do("DELETE", path+"/yok", "", "", ck); w.Code != 404 {
		t.Errorf("olmayan: %d", w.Code)
	}
	viewer := e.loginAs(t, "izle", "dogru")
	if w := e.do("POST", path, js, `{"type":"watch","values":["1.2.3.4"]}`, viewer); w.Code != 403 {
		t.Errorf("izleyici: %d", w.Code)
	}
}

func TestAnomalySuggestions(t *testing.T) {
	const path = "/api/anomalies/suggestions"
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("GET", path, "", "", ck); w.Code != 503 {
		t.Errorf("motorsuz: %d", w.Code)
	}
	e.anom = &fakeAnom{}
	e.rebuild()
	if w := e.do("GET", path, "", "", ck); w.Code != 200 || !strings.Contains(w.Body.String(), `{"entity":"10.0.0.1","role":"dc","kinds":[{"kind":"lateral_movement","count":2}],"days":6,"targets":60,"clients":43,"last":5000}`) {
		t.Errorf("%d %s", w.Code, w.Body)
	}
	if w := e.do("GET", path, "", "", e.loginAs(t, "izle", "dogru")); w.Code != 403 {
		t.Errorf("izleyici: %d", w.Code)
	}
}
