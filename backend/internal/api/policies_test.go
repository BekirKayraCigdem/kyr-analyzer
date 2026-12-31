package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) Policies(ctx context.Context, from, now time.Time, devids []string) ([]store.Policy, error) {
	f.gotF = query.Filter{From: from, To: now, Devids: devids}
	ago := func(d int) time.Time { return fixedNow.AddDate(0, 0, -d) }
	return []store.Policy{
		{Devid: "FG1", VD: "root", Key: "1", ID: 1, Name: "duran", First: ago(200), Last: ago(40)},
		{Devid: "FG1", VD: "root", Key: "2", ID: 2, Name: "genis", First: ago(200), Last: ago(0), Sessions: 9000, Days: 30, Ports: 50, Dsts: 20},
		{Devid: "FG1", VD: "root", Key: "3", ID: 3, Name: "az", First: ago(200), Last: ago(5), Sessions: 99, Days: 20, Ports: 1, Dsts: 1},
		{Devid: "FG1", VD: "root", Key: "4", ID: 4, Name: "yeni", First: ago(5), Last: ago(5), Sessions: 3, Days: 1},
		{Devid: "FG1", VD: "root", Key: "5", ID: 5, Name: "engel", First: ago(200), Last: ago(0), Sessions: 9000, Blocked: 9000, Days: 30, Ports: 900, Dsts: 900},
		{Devid: "FG1", VD: "root", Key: "6", ID: 6, Name: "yalniz-guvenlik", First: ago(200), Last: ago(1)},
		{Devid: "FG1", VD: "root", Key: "7", ID: 7, Name: "normal", First: ago(200), Last: ago(0), Sessions: 9000, Days: 30, Ports: 49, Dsts: 900},
		// Cihaz 60 gündür susuyor: kuralları cihazın son kaydına göre değerlendirilir.
		{Devid: "FG2", VD: "root", Key: "1", ID: 1, Name: "susan", First: ago(80), Last: ago(60)},
	}, f.wait(ctx)
}

type memMarks map[string]store.PolicyMark

func (m memMarks) List(context.Context) ([]store.PolicyMark, error) {
	var out []store.PolicyMark
	for _, x := range m {
		if !x.At.IsZero() {
			out = append(out, x)
		}
	}
	return out, nil
}
func (m memMarks) Put(_ context.Context, x store.PolicyMark) error {
	m[x.Devid+x.VD+x.Key] = x
	return nil
}

func TestPoliciesAPI(t *testing.T) {
	const js, path = "application/json", "/api/policies/mark"
	e := newEnv(t)
	ck := e.login(t)
	get := func(q string) map[string]policyJSON {
		t.Helper()
		w := e.do("GET", "/api/policies"+q, "", "", ck)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", q, w.Code, w.Body)
		}
		var v struct {
			Data struct {
				Devices  []policyDeviceJSON
				Policies []policyJSON
			}
		}
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
			t.Fatal(err)
		}
		if d := v.Data.Devices; len(d) != 2 || d[0].Days != 200 || d[1].Days != 20 {
			t.Errorf("cihazlar = %+v", d)
		}
		out := map[string]policyJSON{}
		for _, p := range v.Data.Policies {
			out[p.Name] = p
		}
		return out
	}
	p := get("")
	for name, want := range map[string]string{"duran": "unused", "genis": "broad", "az": "low", "yeni": "", "engel": "", "yalniz-guvenlik": "", "normal": "", "susan": ""} {
		if p[name].Finding != want {
			t.Errorf("%s = %q, beklenen %q", name, p[name].Finding, want)
		}
	}
	if p["duran"].Idle != 40 || p["susan"].Idle != 0 || p["duran"].Services == nil {
		t.Errorf("duran = %+v, susan = %+v", p["duran"], p["susan"])
	}
	if !e.fs.gotF.From.Equal(fixedNow.AddDate(0, 0, -30)) {
		t.Errorf("dönem başı = %v", e.fs.gotF.From)
	}
	if x := get("?days=60&devid=FG1"); x["duran"].Finding != "" || e.fs.gotF.Devids[0] != "FG1" {
		t.Errorf("60 gün = %+v", x["duran"])
	}
	if w := e.do("GET", "/api/policies?days=7", "", "", ck); w.Code != http.StatusBadRequest {
		t.Errorf("geçersiz dönem = %d", w.Code)
	}

	body := `{"devid":"FG1","vd":"root","key":"1","finding":"unused","done":true}`
	if w := e.do("POST", path, js, body, ck); w.Code != http.StatusServiceUnavailable {
		t.Errorf("deposuz = %d", w.Code)
	}
	m := memMarks{}
	e.marks = m
	e.rebuild()
	if w := e.do("POST", path, js, body, e.loginAs(t, "izle", "dogru")); w.Code != http.StatusForbidden {
		t.Errorf("izleyici = %d", w.Code)
	}
	for b, code := range map[string]int{
		`{"devid":"FG1","vd":"root","key":"99","finding":"unused","done":true}`: 404,
		`{"devid":"FG1","vd":"root","key":"1","finding":"x","done":true}`:       400,
		body: 204,
	} {
		if w := e.do("POST", path, js, b, ck); w.Code != code {
			t.Errorf("%s = %d %s", b, w.Code, w.Body)
		}
	}
	if x := get("")["duran"]; x.Done != fixedNow.UnixMilli() || x.DoneBy != "admin" {
		t.Errorf("işaretli = %+v", x)
	}
	// Başka bulgu için verilmiş ya da son kullanımdan eski işaret geçmez.
	k := "FG1root1"
	x := m[k]
	x.Finding = "low"
	m[k] = x
	if get("")["duran"].Done != 0 {
		t.Error("başka bulgunun işareti geçti")
	}
	x.Finding, x.At = "unused", fixedNow.AddDate(0, 0, -50)
	m[k] = x
	if get("")["duran"].Done != 0 {
		t.Error("işaretten sonra kullanılan kural gizli kaldı")
	}
	if w := e.do("POST", path, js, `{"devid":"FG1","vd":"root","key":"1","finding":"unused","done":false}`, ck); w.Code != 204 || !m[k].At.IsZero() {
		t.Errorf("geri alma = %d %+v", w.Code, m[k])
	}
}
