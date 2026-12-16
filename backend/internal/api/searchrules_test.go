package api

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

func createRule(t *testing.T, e *env, body string) map[string]any {
	t.Helper()
	w := e.do("POST", "/api/alerts/search-rules", jsonCT, body, e.login(t))
	if w.Code != 201 {
		t.Fatalf("create %d %s", w.Code, w.Body)
	}
	return decode(t, w)["data"].(map[string]any)
}

func TestSearchRules_CreatePatchDelete(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	r := createRule(t, e, `{"name":"  Denied  ","query":"?type=traffic&from=1&to=2&range=1h&ps=50&action=deny","window_min":15,"threshold":5}`)
	id := r["id"].(string)
	if len(id) != 12 || r["name"] != "Denied" || r["enabled"] != true || r["query"] != "action=deny&type=traffic" || r["window_min"] != 15.0 || r["threshold"] != 5.0 {
		t.Fatalf("rule = %v", r)
	}
	w := e.do("PATCH", "/api/alerts/search-rules/"+id, jsonCT, `{"enabled":false,"threshold":9}`, ck)
	if w.Code != 200 {
		t.Fatalf("patch %d %s", w.Code, w.Body)
	}
	p := decode(t, w)["data"].(map[string]any)
	if p["enabled"] != false || p["threshold"] != 9.0 || p["name"] != "Denied" || p["window_min"] != 15.0 {
		t.Fatalf("patched = %v", p)
	}
	g := decode(t, e.do("GET", "/api/alerts", "", "", ck))["data"].(map[string]any)
	if l := g["search_rules"].([]any); len(l) != 1 {
		t.Fatalf("view = %v", g["search_rules"])
	}
	if w := e.do("PATCH", "/api/alerts/search-rules/"+id, jsonCT, `{"window_min":0}`, ck); w.Code != 400 {
		t.Fatalf("bad patch %d", w.Code)
	}
	if w := e.do("PATCH", "/api/alerts/search-rules/nope", jsonCT, `{"enabled":true}`, ck); w.Code != 404 {
		t.Fatalf("patch unknown %d", w.Code)
	}
	if w := e.do("DELETE", "/api/alerts/search-rules/nope", "", "", ck); w.Code != 404 {
		t.Fatalf("delete unknown %d", w.Code)
	}
	if w := e.do("DELETE", "/api/alerts/search-rules/"+id, "", "", ck); w.Code != 204 {
		t.Fatalf("delete %d", w.Code)
	}
	g = decode(t, e.do("GET", "/api/alerts", "", "", ck))["data"].(map[string]any)
	if l := g["search_rules"].([]any); len(l) != 0 {
		t.Fatalf("view after delete = %v", l)
	}
}

func TestSearchRules_Invalid400(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	for _, b := range []string{
		`{"name":"","query":"","window_min":5,"threshold":1}`,
		`{"name":"x","query":"f=bogus%3A1","window_min":5,"threshold":1}`,
		`{"name":"x","query":"","window_min":1441,"threshold":1}`,
		`{"name":"x","query":"","window_min":5,"threshold":0}`,
		`{"name":"x","query":"","window_min":5,"threshold":1000001}`,
		`{"name":"` + strings.Repeat("n", 81) + `","query":"","window_min":5,"threshold":1}`,
		`not json`,
	} {
		w := e.do("POST", "/api/alerts/search-rules", jsonCT, b, ck)
		if w.Code != 400 {
			t.Errorf("%s -> %d %s", b, w.Code, w.Body)
		}
	}
}

func TestSearchRules_Cap409(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	for i := 0; i < 20; i++ {
		createRule(t, e, fmt.Sprintf(`{"name":"r%d","query":"","window_min":5,"threshold":1}`, i))
	}
	w := e.do("POST", "/api/alerts/search-rules", jsonCT, `{"name":"x","query":"","window_min":5,"threshold":1}`, ck)
	if w.Code != 409 {
		t.Fatalf("21st = %d %s", w.Code, w.Body)
	}
}

func TestSearchRules_ViewerForbiddenAnonUnauthorized(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	id := createRule(t, e, `{"name":"x","query":"","window_min":5,"threshold":1}`)["id"].(string)
	vk := e.loginAs(t, "izle", "dogru")
	for _, c := range [][3]string{
		{"POST", "/api/alerts/search-rules", `{"name":"x","query":"","window_min":5,"threshold":1}`},
		{"PATCH", "/api/alerts/search-rules/" + id, `{"enabled":false}`},
		{"DELETE", "/api/alerts/search-rules/" + id, ""},
	} {
		if w := e.do(c[0], c[1], jsonCT, c[2], vk); w.Code != 403 {
			t.Errorf("viewer %s %s = %d", c[0], c[1], w.Code)
		}
		if w := e.do(c[0], c[1], jsonCT, c[2], nil); w.Code != 401 {
			t.Errorf("anon %s %s = %d", c[0], c[1], w.Code)
		}
	}
}

func TestAlertsPut_PreservesSearchRules(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	createRule(t, e, `{"name":"keep","query":"type=traffic","window_min":5,"threshold":3}`)
	body := `{"rules":{"device_silent":{"enabled":true,"threshold":5}},"search_rules":[],"telegram":{"enabled":false},"email":{"port":587,"tls":"starttls","to":[]}}`
	if w := e.do("PUT", "/api/alerts", jsonCT, body, ck); w.Code != 204 {
		t.Fatalf("put %d %s", w.Code, w.Body)
	}
	g := decode(t, e.do("GET", "/api/alerts", "", "", ck))["data"].(map[string]any)
	l := g["search_rules"].([]any)
	if len(l) != 1 || l[0].(map[string]any)["name"] != "keep" {
		t.Fatalf("rules wiped: %v", l)
	}
	cfg, _ := e.alerts.Load()
	if len(cfg.SearchRules) != 1 {
		t.Fatalf("stored = %+v", cfg.SearchRules)
	}
}

func TestSavedSearches_RoundTripAndLimits(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/me/prefs/searches", "", "", ck)
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"data":[]}` {
		t.Fatalf("empty get %d %s", w.Code, w.Body)
	}
	put := `[{"id":"c1","name":" Denied ","query":"type=traffic&f=action%3Adeny","created_at":"2026-12-16T10:00:00Z"},{"id":"c2","name":"B","query":""}]`
	w = e.do("PUT", "/api/me/prefs/searches", jsonCT, put, ck)
	if w.Code != 200 {
		t.Fatalf("put %d %s", w.Code, w.Body)
	}
	var got struct {
		Data []map[string]any `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil || len(got.Data) != 2 || got.Data[0]["name"] != "Denied" || got.Data[0]["created_at"] != "2026-12-16T10:00:00Z" || got.Data[1]["created_at"] == "" {
		t.Fatalf("echo %s", w.Body)
	}
	w2 := e.do("GET", "/api/me/prefs/searches", "", "", ck)
	if w2.Body.String() != w.Body.String() {
		t.Fatalf("get != put echo:\n%s\n%s", w2.Body, w.Body)
	}
	// Per-user isolation.
	vk := e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/me/prefs/searches", "", "", vk); strings.TrimSpace(w.Body.String()) != `{"data":[]}` {
		t.Fatalf("viewer sees admin's: %s", w.Body)
	}
	var many []string
	for i := 0; i < 51; i++ {
		many = append(many, fmt.Sprintf(`{"id":"i%d","name":"n","query":""}`, i))
	}
	bad := []string{
		"[" + strings.Join(many, ",") + "]",
		`[{"id":"a","name":"","query":""}]`,
		`[{"id":"a","name":"   ","query":""}]`,
		`[{"id":"a","name":"` + strings.Repeat("n", 81) + `","query":""}]`,
		`[{"id":"a","name":"n","query":"` + strings.Repeat("q", 2001) + `"}]`,
		`[{"id":"a","name":"n","query":"?type=x"}]`,
		`[{"id":"a","name":"n","query":""},{"id":"a","name":"m","query":""}]`,
		`[{"id":"","name":"n","query":""}]`,
		`{"id":"a"}`,
		`null`,
	}
	for _, b := range bad {
		if w := e.do("PUT", "/api/me/prefs/searches", jsonCT, b, ck); w.Code != 400 {
			t.Errorf("%.60s -> %d", b, w.Code)
		}
	}
	if w := e.do("PUT", "/api/me/prefs/searches", jsonCT, "["+strings.Join(many[:50], ",")+"]", ck); w.Code != 200 {
		t.Errorf("50 items -> %d %s", w.Code, w.Body)
	}
	if w := e.do("PUT", "/api/me/prefs/searches", jsonCT, `[]`, nil); w.Code != 401 {
		t.Errorf("anon -> %d", w.Code)
	}
}
