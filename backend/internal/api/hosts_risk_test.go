package api

import (
	"encoding/json"
	"testing"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/store"
)

func TestRiskHostsAPI(t *testing.T) {
	e := newEnv(t)
	e.fs.anomalies = []store.Anomaly{{ID: "x", Kind: anomaly.UploadSpike, Devid: "FG1", Entity: "10.0.0.5", Severity: "medium", Status: "open", Details: "{}", LastSeen: fixedNow},
		{ID: "y", Kind: anomaly.UploadSpike, Devid: "FG1", Entity: "10.0.0.5", Severity: "high", Status: "resolved", Details: "{}"}}
	e.inc = &incident.Engine{Store: &fakeIncidents{m: map[string]store.Incident{
		"i1": {ID: "i1", Number: 1, Severity: "critical", Status: "new", Devids: []string{"FG1"}, Actors: []string{"10.0.0.9"}},
		"i2": {ID: "i2", Number: 2, Severity: "critical", Status: "closed", Devids: []string{"FG1"}, Actors: []string{"10.0.0.77"}}}}}
	e.rebuild()
	ck := e.loginAs(t, "izle", "dogru")
	get := func(u string) (v struct {
		Data struct {
			Hosts  []riskHostJSON
			Total  int
			Counts riskCounts
		}
	}) {
		w := e.do("GET", u, "", "", ck)
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
			t.Fatalf("%d %s %v", w.Code, w.Body, err)
		}
		return v
	}
	v := get("/api/risk/hosts?days=7").Data
	if v.Total != len(v.Hosts) || v.Hosts[0].IP != "10.0.0.9" || v.Hosts[0].Level != "high" || len(v.Hosts[0].Incidents) != 1 || v.Hosts[0].Attacks != 7 {
		t.Errorf("%+v", v.Hosts[0])
	}
	if h := v.Hosts[1]; h.IP != "10.0.0.5" || h.Sent != 900 || len(h.Services) != 1 || h.Services[0].Port != 3389 || len(h.Anomalies) != 1 || h.Anomalies[0].Count != 2 || h.Anomalies[0].Severity != "high" || h.Anomalies[0].Status != "open" || len(h.Reasons) != 2 {
		t.Errorf("%+v", h)
	}
	if v.Counts.High != 1 || v.Counts.Incident != 1 || v.Counts.Exposed < 3 {
		t.Errorf("%+v", v.Counts)
	}
	if h := get("/api/risk/hosts?devid=FG2").Data.Hosts; len(h) == 0 || len(h[0].Incidents) != 0 {
		t.Error("olay başka cihazın süzgecinde görünmemeli")
	}
	if w := e.do("GET", "/api/risk/hosts?days=2", "", "", ck); w.Code != 400 {
		t.Error(w.Code)
	}
	if w := e.do("GET", "/api/risk/hosts", "", "", nil); w.Code != 401 {
		t.Error(w.Code)
	}
}
