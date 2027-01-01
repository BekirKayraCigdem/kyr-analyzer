package api

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/ban"
	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/directory"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) ThreatCountries(ctx context.Context, _ query.Filter, _ query.Source, side string) ([]store.CountryRow, error) {
	return []store.CountryRow{{CC: strings.ToUpper(side[:2]), Events: 4, Blocked: 3}}, f.wait(ctx)
}
func (f *fakeStore) DeniedPorts(ctx context.Context, _ query.Filter, _ int) ([]store.PortRow, error) {
	return nil, f.wait(ctx)
}
func (f *fakeStore) AdminActivity(ctx context.Context, _ query.Filter, _ int) ([]store.AdminRow, error) {
	return nil, f.wait(ctx)
}
func (f *fakeStore) WebKinds(ctx context.Context, _ query.Filter) (map[string]uint64, error) {
	return map[string]uint64{"dns": 5, "web": 3, "traffic": 2}, f.wait(ctx)
}
func (f *fakeStore) WebTotals(ctx context.Context, q store.WebQuery) (store.WebRow, error) {
	f.webQ = append(f.webQ, q)
	return store.WebRow{Count: 3, Users: 1, Sites: 1}, f.wait(ctx)
}
func (f *fakeStore) WebTop(ctx context.Context, q store.WebQuery, dim string, _ bool, _ int) ([]store.WebRow, error) {
	if q.Kind == store.WebTraffic && dim == "who" {
		return []store.WebRow{{Key: "ayse", Rcvd: 900}, {Key: "10.0.0.7", Sent: 50, Count: 9}}, f.wait(ctx)
	}
	return []store.WebRow{{Key: map[string]string{"site": "ornek.com", "who": "ayse", "cat": "News", "host": "HTTPS"}[dim], Count: 3, IPs: []string{"10.0.0.5"}}}, f.wait(ctx)
}
func (f *fakeStore) WebSeries(ctx context.Context, _ store.WebQuery, _ time.Duration) ([]store.WebPoint, error) {
	return []store.WebPoint{{T: fixedNow, Count: 3}}, f.wait(ctx)
}
func (f *fakeStore) WebPeople(ctx context.Context, _ query.Filter, _ int) ([]store.WebRow, error) {
	return []store.WebRow{{Key: "ayse", Count: 9, IPs: []string{"10.0.0.5"}}}, f.wait(ctx)
}
func (f *fakeStore) ThreatUsers(ctx context.Context, q query.Filter, src query.Source, _ int) ([]store.ThreatUser, error) {
	f.gotF, f.gotSrc = q, src
	return []store.ThreatUser{{Key: "ayse", Events: 7, Blocked: 6, Signature: "TikTok"}}, f.wait(ctx)
}
func (f *fakeStore) WebURLs(ctx context.Context, _ store.WebQuery, _ int) ([]store.WebURL, error) {
	return []store.WebURL{{URL: "ornek.com/a", Count: 2}}, f.wait(ctx)
}
func (f *fakeStore) WebBytes(ctx context.Context, _ store.WebQuery) (map[string]uint64, error) {
	return map[string]uint64{"ornek.com": 77}, f.wait(ctx)
}
func (f *fakeStore) Contacted(context.Context, []string, time.Time) (map[string]bool, error) {
	return nil, nil
}
func (f *fakeStore) LoginSources(context.Context, []string, time.Time, time.Time) (map[string]bool, error) {
	return nil, nil
}
func (f *fakeStore) AdminSources(context.Context, time.Time) ([]string, error) { return nil, nil }

type memBans struct {
	list []store.Ban
	err  error
}

func (m *memBans) List(context.Context, time.Time) ([]store.Ban, error) {
	return append([]store.Ban{}, m.list...), m.err
}
func (m *memBans) Put(_ context.Context, l ...store.Ban) error {
	for _, b := range l {
		m.list = append([]store.Ban{b}, m.list...)
	}
	return m.err
}

type memDir struct{}

func (memDir) Users(context.Context) ([]store.DirUser, time.Time, error) {
	return nil, time.Time{}, nil
}
func (memDir) PutUsers(context.Context, []store.DirUser, time.Time) error { return nil }
func (memDir) Hosts(context.Context) ([]store.DirHost, error)             { return nil, nil }
func (memDir) PutHosts(context.Context, []store.DirHost, time.Time) error { return nil }

func TestWebAndCountries(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/web/overview?who=ayse", "", "", ck)
	for _, want := range []string{`"kind":"web"`, `"key":"ornek.com"`, `"sized":true`, `"key":"ayse","count":3`, `"bytes":900`, `"key":"10.0.0.7","count":0`, `"apps":[{"key":"HTTPS"`, `"identity":{`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s yok: %s", want, w.Body)
		}
	}
	if q := e.fs.webQ[0]; q.Who != "ayse" || q.F.From.Minute() != 0 {
		t.Errorf("sorgu %+v", q)
	}
	if w := e.do("GET", "/api/web/bytes", "", "", ck); !strings.Contains(w.Body.String(), `"data":{"ornek.com":77}`) {
		t.Error(w.Body)
	}
	for path, code := range map[string]int{"/api/web/overview?kind=traffic": 400, "/api/web/bytes?from=" + "1700000000000&to=1700200000000": 400, "/api/web/urls": 200, "/api/web/urls?from=" + "1700000000000&to=1710000000000": 400, "/api/web/overview?site=" + strings.Repeat("a", 300): 400} {
		if w := e.do("GET", path, "", "", ck); w.Code != code {
			t.Errorf("%s: %d %s", path[:20], w.Code, w.Body)
		}
	}
	if w := e.do("GET", "/api/threats/countries", "", "", ck); !strings.Contains(w.Body.String(), `"dst":[{"cc":"DS","events":4,"blocked":3}]`) {
		t.Error(w.Body)
	}
	if w := e.do("GET", "/api/threats/users?range=x", "", "", ck); !strings.Contains(w.Body.String(), `"key":"ayse"`) || !strings.Contains(w.Body.String(), `"signature":"TikTok"`) {
		t.Error(w.Body)
	}
	if w := e.do("GET", "/api/web/people", "", "", ck); !strings.Contains(w.Body.String(), `"ips":["10.0.0.5"]`) {
		t.Error(w.Body)
	}
	for _, p := range []string{"/api/threats/users", "/api/web/people", "/api/web/overview", "/api/web/urls", "/api/web/bytes", "/api/hosts", "/api/threats/countries", "/api/bans", "/api/directory"} {
		if w := e.do("GET", p, "", "", nil); w.Code != 401 {
			t.Errorf("oturumsuz %s: %d", p, w.Code)
		}
	}
}

func (e *env) pull(user, pass, name string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(http.MethodGet, "/api/feed/"+name, nil)
	r.Header.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+pass)))
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func TestBansAPI(t *testing.T) {
	const js = "application/json"
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("GET", "/api/bans", "", "", ck); w.Code != 503 {
		t.Fatalf("motor yokken %d", w.Code)
	}
	m := &memBans{}
	e.bans = &ban.Engine{Cfg: &conffile.File[ban.Config]{Path: filepath.Join(t.TempDir(), "b.json"), Default: ban.Defaults}, Store: m, Src: e.fs, Now: e.nowFn}
	e.rebuild()
	for body, code := range map[string]int{`{"ips":["5.5.5.5"],"hours":1,"note":"x"}`: 201, `{"ips":["bozuk"]}`: 400, `{"ips":[]}`: 400, `{"ips":["6.6.6.6"],"hours":-1}`: 400} {
		if w := e.do("POST", "/api/bans", js, body, ck); w.Code != code {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	w := e.do("GET", "/api/bans", "", "", ck)
	if !strings.Contains(w.Body.String(), `"ip":"5.5.5.5"`) || !strings.Contains(w.Body.String(), `"ready":false`) || strings.Contains(w.Body.String(), "feed_hash") {
		t.Fatal(w.Body)
	}
	if w := e.pull("fortigate", "", "public.txt"); w.Code != 401 {
		t.Fatalf("parola yokken %d", w.Code)
	}
	w = e.do("POST", "/api/ban-settings/token", "", "", ck)
	var tok struct {
		Data struct{ User, Password string }
	}
	if err := json.Unmarshal(w.Body.Bytes(), &tok); err != nil || len(tok.Data.Password) != 32 {
		t.Fatal(w.Code, w.Body)
	}
	if w := e.do("PUT", "/api/ban-settings", js, `{"public":{"enabled":true,"min_severity":"high","kinds":["port_scan"]},"local":{"min_severity":"high"},"steps":[2,0],"allow":["9.9.9.9"]}`, ck); w.Code != 200 {
		t.Fatal(w.Body)
	}
	// Ayar kaydı liste parolasını bozmaz.
	w = e.pull("fortigate", tok.Data.Password, "public.txt")
	if w.Code != 200 || w.Body.String() != "5.5.5.5\n" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		t.Fatal(w.Code, w.Body, w.Header())
	}
	if w := e.pull("fortigate", tok.Data.Password, "yok.txt"); w.Code != 404 {
		t.Error(w.Code)
	}
	if w := e.pull("fortigate", "yanlis", "public.txt"); w.Code != 401 || w.Header().Get("WWW-Authenticate") == "" {
		t.Error(w.Code)
	}
	if w := e.do("GET", "/api/bans", "", "", ck); !strings.Contains(w.Body.String(), `"pulls":{"public":`) {
		t.Error(w.Body)
	}
	m.err = errors.New("db")
	if w := e.pull("fortigate", tok.Data.Password, "public.txt"); w.Code < 500 {
		t.Errorf("depo hatası %d", w.Code) // boş liste dönerse FortiGate bütün engelleri kaldırır
	}
	m.err = nil
	id := m.list[0].ID
	if w := e.do("DELETE", "/api/bans/"+id, "", "", ck); w.Code != 204 || m.list[0].ReleasedBy != "admin" {
		t.Error(w.Code, m.list[0])
	}
	v := e.loginAs(t, "izle", "dogru")
	for _, x := range [][2]string{{"POST", "/api/bans"}, {"DELETE", "/api/bans/" + id}, {"PUT", "/api/ban-settings"}, {"POST", "/api/ban-settings/token"}, {"GET", "/api/directory"}, {"PUT", "/api/directory"}, {"POST", "/api/directory/test"}, {"POST", "/api/directory/sync"}} {
		if w := e.do(x[0], x[1], js, "{}", v); w.Code != 403 {
			t.Errorf("izleyici %v: %d", x, w.Code)
		}
	}
}

func TestDirectoryAPI(t *testing.T) {
	const js = "application/json"
	e := newEnv(t)
	ck := e.login(t)
	e.dir = &directory.Service{Cfg: &conffile.File[directory.Config]{Path: filepath.Join(t.TempDir(), "d.json"), Default: directory.Defaults}, Store: memDir{}, Now: e.nowFn}
	e.rebuild()
	put := func(body string, code int) {
		t.Helper()
		w := e.do("PUT", "/api/directory", js, body, ck)
		if w.Code != code || strings.Contains(w.Body.String(), "gizli") {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	put(`{"enabled":true,"domain":"corp.local","tls":"ldaps","user":"u","hours":6}`, 400)
	put(`{"enabled":true,"domain":"corp.local","tls":"ldaps","user":"u","password":"gizli","hours":6}`, 200)
	put(`{"enabled":true,"domain":"corp.local","tls":"ldaps","user":"u2","hours":12}`, 200) // parola korunur
	if c, _ := e.dir.Cfg.Load(); c.Password != "gizli" || c.User != "u2" {
		t.Errorf("%+v", c)
	}
	// Kayıtlı parola yeni bir sunucuya ya da zayıf bağlantıya gönderilemez.
	put(`{"enabled":true,"domain":"corp.local","servers":["kotu.example"],"tls":"ldaps","user":"u2","hours":12}`, 400)
	put(`{"enabled":true,"domain":"corp.local","tls":"none","user":"u2","hours":12}`, 400)
	if w := e.do("POST", "/api/directory/test", js, `{"enabled":true,"domain":"corp.local","tls":"ldaps","dns_servers":["203.0.113.1"],"user":"u2","hours":12}`, ck); w.Code != 400 {
		t.Errorf("deneme %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/hosts", "", "", ck); w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"data":{}}` {
		t.Errorf("adlar %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/threats/top?dim=signature&threats=x", "", "", ck); w.Code != 400 {
		t.Errorf("geçersiz tür %d", w.Code)
	}
	if w := e.do("GET", "/api/directory", "", "", ck); !strings.Contains(w.Body.String(), `"password_set":true`) || strings.Contains(w.Body.String(), "gizli") {
		t.Error(w.Body)
	}
}
