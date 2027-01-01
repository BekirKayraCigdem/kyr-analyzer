package api

import (
	"context"
	"net/http"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/report"
	"kyr-analyzer/backend/internal/store"
)

type fakeIncidents struct{ m map[string]store.Incident }

func (f *fakeIncidents) Since(context.Context, time.Time) ([]store.Incident, error) {
	return []store.Incident{f.m["i1"], f.m["i2"]}, nil
}
func (f *fakeIncidents) Get(_ context.Context, id string) (store.Incident, bool, error) {
	x, ok := f.m[id]
	return x, ok, nil
}
func (f *fakeIncidents) LastNumber(context.Context) (uint32, error) { return 2, nil }
func (f *fakeIncidents) Members(context.Context, []string) ([]store.Anomaly, error) {
	return []store.Anomaly{{ID: "a1", Kind: "beacon", Entity: "10.0.0.5", Status: "open", Details: "{}", FirstSeen: fixedNow, LastSeen: fixedNow}}, nil
}
func (f *fakeIncidents) Recent(context.Context, time.Time) ([]store.Anomaly, error) { return nil, nil }
func (f *fakeIncidents) Put(_ context.Context, l ...store.Incident) error {
	for _, x := range l {
		f.m[x.ID] = x
	}
	return nil
}

func TestIncidentsAPI(t *testing.T) {
	e := newEnv(t)
	admin, viewer := e.login(t), e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/incidents", "", "", viewer); w.Code != http.StatusServiceUnavailable {
		t.Fatalf("motor yokken = %d", w.Code)
	}
	st := &fakeIncidents{m: map[string]store.Incident{
		"i1": {ID: "i1", Number: 1, Status: "new", Severity: "high", Kinds: []string{"beacon"}, Devids: []string{"FG1"}, Actors: []string{"10.0.0.5", "user:ali"}, Victims: []string{"10.0.0.5", "10.0.0.6"},
			Anomalies: []string{"a1"}, FirstSeen: fixedNow.Add(-20 * 24 * time.Hour), LastSeen: fixedNow},
		"i2": {ID: "i2", Number: 2, Status: "closed", Resolution: "handled", Actors: []string{"user:ali"}, Devids: []string{"FG2"}, FirstSeen: fixedNow.Add(-time.Hour), LastSeen: fixedNow},
	}}
	set := map[string]string{}
	e.inc = &incident.Engine{Store: st, Now: e.nowFn, SetAnomaly: func(_ context.Context, id, status, _, _ string) (store.Anomaly, error) {
		set[id] = status
		return store.Anomaly{}, nil
	}}
	e.reports = &report.Service{Src: e.fs, Path: filepath.Join(t.TempDir(), "r.json"), Loc: time.UTC, Now: e.nowFn}
	e.rebuild()

	if l := decode(t, e.do("GET", "/api/incidents", "", "", viewer))["data"].([]any); len(l) != 2 || l[0].(map[string]any)["type"] != "infection" || l[0].(map[string]any)["findings"] != 1.0 {
		t.Errorf("liste = %v", l)
	}
	if l := decode(t, e.do("GET", "/api/incidents?devid=FG2", "", "", viewer))["data"].([]any); len(l) != 1 {
		t.Errorf("cihaz süzgeci = %v", l)
	}
	d := decode(t, e.do("GET", "/api/incidents/i1", "", "", viewer))["data"].(map[string]any)
	if l := d["previous"].([]any); len(l) != 1 || l[0].(map[string]any)["id"] != "i2" {
		t.Errorf("önceki olaylar = %v", l)
	}
	if len(d["anomalies"].([]any)) != 1 || d["history"] == nil || len(d["victims"].([]any)) != 2 {
		t.Errorf("ayrıntı = %v", d)
	}
	if l := decode(t, e.do("GET", "/api/incidents/i1/habits", "", "", viewer))["data"].([]any); len(l) != 0 {
		t.Errorf("anomali motoru yokken davranış = %v", l)
	}
	e.anom = &fakeAnom{}
	e.rebuild()
	if l := decode(t, e.do("GET", "/api/incidents/i1/habits", "", "", viewer))["data"].([]any); len(l) != 1 || l[0].(map[string]any)["ip"] != "10.0.0.5" || l[0].(map[string]any)["role"] != "scanner" {
		t.Errorf("davranış = %v", l) // kullanıcı adı ve hedefler sorulmaz
	}
	if w := e.do("GET", "/api/incidents/yok", "", "", viewer); w.Code != http.StatusNotFound {
		t.Errorf("yok = %d", w.Code)
	}
	if l := decode(t, e.do("GET", "/api/incidents/i1/attacks", "", "", viewer))["data"].([]any); len(l) != 1 {
		t.Errorf("saldırılar = %v", l)
	}
	if strings.Join(e.fs.gotIPs, ",") != "10.0.0.5,10.0.0.6" || e.fs.gotF.To.Sub(e.fs.gotF.From) != incidentSpan || e.fs.gotF.Devids[0] != "FG1" {
		t.Errorf("sorgu = %v %+v", e.fs.gotIPs, e.fs.gotF)
	}
	w := e.do("GET", "/api/incidents/i1/pdf?lang=en", "", "", viewer)
	if w.Code != http.StatusOK || !strings.HasPrefix(w.Body.String(), "%PDF-") || !strings.Contains(w.Header().Get("Content-Disposition"), "kyr-olay-1.pdf") {
		t.Errorf("pdf = %d %v", w.Code, w.Header())
	}

	patch := func(body string) int { return e.do("PATCH", "/api/incidents/i1", "application/json", body, admin).Code }
	if w := e.do("PATCH", "/api/incidents/i1", "application/json", `{"note":"x"}`, viewer); w.Code != http.StatusForbidden {
		t.Errorf("izleyici = %d", w.Code)
	}
	for _, b := range []string{`{"status":"x"}`, `{"status":"closed"}`, `{"status":"new","resolution":"handled"}`, `{"assignee":"yok"}`, `{"note":"` + strings.Repeat("a", 1001) + `"}`} {
		if c := patch(b); c != http.StatusBadRequest {
			t.Errorf("%.40s = %d", b, c)
		}
	}
	if c := patch(`{"status":"investigating","assignee":"izle","note":"bakıyorum"}`); c != http.StatusOK {
		t.Fatalf("güncelleme = %d", c)
	}
	if x := st.m["i1"]; x.Assignee != "izle" || len(x.History) != 3 || x.History[0].By != "admin" {
		t.Errorf("olay = %+v", x)
	}
	if c := patch(`{"assignee":""}`); c != http.StatusOK || st.m["i1"].Assignee != "" {
		t.Errorf("sorumlu kaldırma = %d %+v", c, st.m["i1"])
	}
	if c := patch(`{"status":"closed","resolution":"false_positive"}`); c != http.StatusOK || set["a1"] != anomaly.Dismissed {
		t.Errorf("kapanış = %d %v", c, set)
	}
}
