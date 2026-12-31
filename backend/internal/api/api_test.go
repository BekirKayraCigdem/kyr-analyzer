package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"golang.org/x/crypto/bcrypt"

	"kyr-analyzer/backend/internal/agent"
	"kyr-analyzer/backend/internal/alerts"
	"kyr-analyzer/backend/internal/audit"
	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/ban"
	"kyr-analyzer/backend/internal/directory"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/report"
	"kyr-analyzer/backend/internal/retention"
	"kyr-analyzer/backend/internal/store"
)

var fixedNow = time.Date(2026, 6, 15, 12, 0, 0, 0, time.UTC)

type fakeStore struct {
	anomalies   []store.Anomaly
	gotIPs      []string
	webQ        []store.WebQuery
	loginUser   string
	uploadSrc   string
	exposedFrom time.Time
	changeQ     store.ChangeQuery
	totalsF     []query.Filter
	pingErr     error
	err         error
	block       bool

	gotSrc    query.Source
	gotF      query.Filter
	gotStep   time.Duration
	gotLimit  int
	gotDim    string
	gotQ      store.LogQuery
	logFound  bool
	diskTotal uint64
	storage   store.StorageRaw

	countTotal   uint64
	countOK      bool
	countCalledF *query.Filter

	ipCalls, countCalls int
	ipInfo              store.IPInfo
}

func (f *fakeStore) wait(ctx context.Context) error {
	if f.block {
		<-ctx.Done()
		return ctx.Err()
	}
	return f.err
}
func (f *fakeStore) Ping(ctx context.Context) error { return f.pingErr }
func (f *fakeStore) Summary(ctx context.Context, fl query.Filter, src query.Source) (store.Summary, error) {
	f.gotF, f.gotSrc = fl, src
	return store.Summary{Logs: 5, SentBytes: 7, EPS: 1.5}, f.wait(ctx)
}
func (f *fakeStore) Timeseries(ctx context.Context, fl query.Filter, src query.Source, step time.Duration, g string) ([]store.SeriesPoint, error) {
	f.gotF, f.gotSrc, f.gotStep = fl, src, step
	return []store.SeriesPoint{{T: fixedNow, Key: "a", Logs: 2}}, f.wait(ctx)
}
func (f *fakeStore) Top(ctx context.Context, fl query.Filter, src query.Source, dim, metric string, limit int) ([]store.TopRow, error) {
	f.gotF, f.gotSrc, f.gotLimit, f.gotDim = fl, src, limit, dim
	if limit > 500 {
		return nil, &query.Error{Msg: "geçersiz limit aralığı"}
	}
	if dim == "raw" {
		return nil, &query.Error{Msg: "geçersiz dim değeri"}
	}
	return []store.TopRow{{Key: "k", Logs: 3}}, f.wait(ctx)
}
func (f *fakeStore) ThreatTop(ctx context.Context, fl query.Filter, src query.Source, dim string, limit int) ([]store.TopRow, error) {
	f.gotSrc, f.gotLimit = src, limit
	return []store.TopRow{{Key: "v", Logs: 1}}, f.wait(ctx)
}
func (f *fakeStore) SearchLogs(ctx context.Context, q store.LogQuery) (store.LogPage, error) {
	f.gotQ = q
	for _, c := range q.Columns {
		if c == "raw" {
			return store.LogPage{}, &query.Error{Msg: "geçersiz kolon"}
		}
	}
	return store.LogPage{Rows: []map[string]any{{"id": "1-a"}}, Next: "1-a"}, f.wait(ctx)
}
func (f *fakeStore) CountLogs(ctx context.Context, fl query.Filter) (uint64, bool, error) {
	f.countCalledF = &fl
	return f.countTotal, f.countOK, f.wait(ctx)
}
func (f *fakeStore) GetLog(ctx context.Context, id string) (map[string]any, bool, error) {
	if !f.logFound {
		return nil, false, f.wait(ctx)
	}
	return map[string]any{"id": id}, true, nil
}
func (f *fakeStore) Devices(ctx context.Context, now time.Time) ([]store.DeviceRow, error) {
	return []store.DeviceRow{{Devid: "FG1", SourceIP: "10.0.0.1", LastSeen: fixedNow}}, f.wait(ctx)
}
func (f *fakeStore) UnknownSenders(ctx context.Context) ([]model.UnknownSender, error) {
	return []model.UnknownSender{{Day: fixedNow, SourceIP: netip.MustParseAddr("10.9.9.9"), DevID: "FGX", DevName: "x",
		Count: 7, FirstSeen: fixedNow.Add(-time.Hour), LastSeen: fixedNow, Sample: "date=..."}}, f.wait(ctx)
}
func (f *fakeStore) System(ctx context.Context, now time.Time) (store.SystemInfo, error) {
	return store.SystemInfo{DiskTotal: 10, Tables: []store.TableSize{{Name: "logs", Rows: 4}},
		Last1h: store.Counters{Filtered: 3, Rejected: 2}, Last24h: store.Counters{Filtered: 7, Rejected: 9}}, f.wait(ctx)
}

func (f *fakeStore) Storage(ctx context.Context, now time.Time) (store.StorageRaw, error) {
	return f.storage, f.wait(ctx)
}

func (f *fakeStore) AttacksOf(ctx context.Context, ips, devids []string, from, to time.Time, limit int) ([]store.Attack, error) {
	f.gotIPs, f.gotF = ips, query.Filter{From: from, To: to, Devids: devids}
	return []store.Attack{{Src: "8.8.8.8", Dst: "10.0.0.5", Signature: "Log4Shell", Severity: "critical", Events: 3, Passed: 1, First: from, Last: to}}, f.wait(ctx)
}

func (f *fakeStore) DiskTotal(ctx context.Context) (uint64, error) { return f.diskTotal, f.wait(ctx) }

type env struct {
	audit   *audit.Log
	bans    *ban.Engine
	dir     *directory.Service
	anom    AnomalyEngine
	inc     *incident.Engine
	sec     SecurityList
	marks   PolicyMarks
	reports *report.Service
	intel   *intel.Service
	posture *posture.Service
	h       http.Handler
	fs      *fakeStore
	set     *fakeSettings
	users   *fakeUsers
	dev     *fakeDevices
	prefs   *fakePrefs
	arch    *fakeArchives
	auth    *auth.Auth
	ready   bool

	clock    time.Time // Now'ın döndürdüğü zaman; testler ilerletebilir
	agentDir string
	geo      *fakeGeo
	alerts   *alerts.FileStore
	sender   func(cfg alerts.Config, channel string) (alerts.Notifier, error)
	feed     func() alerts.Feed
	nowFn    func() time.Time
	qt       time.Duration
}

func newEnv(t *testing.T) *env { return newEnvTimeout(t, time.Second) }

func newEnvTimeout(t *testing.T, qt time.Duration) *env {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte("dogru"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	e := &env{fs: &fakeStore{logFound: true, diskTotal: 10}, set: &fakeSettings{}, ready: true, users: newFakeUsers(), dev: newFakeDevices(), prefs: newFakePrefs(), arch: &fakeArchives{}}
	e.clock = fixedNow
	now := func() time.Time { return e.clock }
	e.agentDir = t.TempDir()
	e.geo = newFakeGeo(t)
	for _, sub := range []string{"requests", "jobs", "exports"} {
		if err := os.Mkdir(filepath.Join(e.agentDir, sub), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range []auth.User{
		{Username: "admin", Role: auth.RoleAdmin},
		{Username: "izle", Role: auth.RoleViewer},
	} {
		u.PasswordHash, u.CreatedAt, u.PasswordChangedAt = string(hash), fixedNow.Add(-time.Hour), fixedNow.Add(-time.Hour)
		e.users.m[u.Username] = u
	}
	e.auth = auth.New(auth.Config{SessionTTL: time.Hour, BcryptCost: bcrypt.MinCost}, e.users, now)
	if err := e.auth.RefreshUsers(context.Background()); err != nil {
		t.Fatal(err)
	}
	e.nowFn, e.qt = now, qt
	e.rebuild()
	return e
}

// rebuild yönlendiriciyi e'nin güncel bağımlılıklarıyla yeniden kurar.
func (e *env) rebuild() {
	now, qt := e.nowFn, e.qt
	var ar retention.Archiver
	if e.arch != nil {
		ar = e.arch
	}
	e.h = NewRouter(Options{
		Store:        e.fs,
		Bans:         e.bans,
		Audit:        e.audit,
		Directory:    e.dir,
		Settings:     e.set,
		Auth:         e.auth,
		Users:        e.users,
		Devices:      e.dev,
		Prefs:        e.prefs,
		Archives:     ar,
		Agent:        &agent.Client{Dir: e.agentDir, Now: now},
		GeoIP:        e.geo,
		Alerts:       e.alerts,
		AlertSender:  e.sender,
		AlertFeed:    e.feed,
		Anomalies:    e.anom,
		Incidents:    e.inc,
		Reports:      e.reports,
		SecurityList: e.sec,
		PolicyMarks:  e.marks,
		Intel:        e.intel,
		Posture:      e.posture,
		Now:          now,
		QueryTimeout: qt,
		Ready:        func() bool { return e.ready },
	})
}

func (e *env) do(method, path, ctype, body string, cookie *http.Cookie) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	if ctype != "" {
		r.Header.Set("Content-Type", ctype)
	}
	if cookie != nil {
		r.AddCookie(cookie)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func (e *env) login(t *testing.T) *http.Cookie { return e.loginAs(t, "admin", "dogru") }

func (e *env) loginAs(t *testing.T, user, pass string) *http.Cookie {
	t.Helper()
	w := e.do("POST", "/api/auth/login", "application/json", `{"username":"`+user+`","password":"`+pass+`"}`, nil)
	if w.Code != 204 {
		t.Fatalf("login = %d %s", w.Code, w.Body)
	}
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.CookieName {
			return c
		}
	}
	t.Fatal("çerez yok")
	return nil
}

func decode(t *testing.T, w *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(w.Body.Bytes(), &m); err != nil {
		t.Fatalf("json: %v: %s", err, w.Body)
	}
	return m
}

func TestHealth(t *testing.T) {
	e := newEnv(t)
	w := e.do("GET", "/api/health", "", "", nil)
	if w.Code != 200 || w.Body.String() != `{"data":{"status":"ok"}}` {
		t.Fatalf("ok: %d %s", w.Code, w.Body)
	}
	if w.Header().Get("Cache-Control") != "no-store" {
		t.Fatal("Cache-Control yok")
	}
	e.ready = false
	w = e.do("GET", "/api/health", "", "", nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"starting"`) {
		t.Fatalf("starting: %d %s", w.Code, w.Body)
	}
	e.ready = true
	e.fs.pingErr = errors.New("down")
	w = e.do("GET", "/api/health", "", "", nil)
	if w.Code != 503 || !strings.Contains(w.Body.String(), `"db_down"`) {
		t.Fatalf("db_down: %d %s", w.Code, w.Body)
	}
}

func TestAuthFlow(t *testing.T) {
	e := newEnv(t)
	w := e.do("POST", "/api/auth/login", "application/json", `{"username":"admin","password":"yanlis"}`, nil)
	if w.Code != 401 || decode(t, w)["error"] != "kullanıcı adı veya parola hatalı" {
		t.Fatalf("yanlış: %d %s", w.Code, w.Body)
	}
	w = e.do("POST", "/api/auth/login", "application/json; charset=utf-8", `{"username":"admin","password":"dogru"}`, nil)
	if w.Code != 204 {
		t.Fatalf("doğru: %d", w.Code)
	}
	sc := w.Header().Get("Set-Cookie")
	for _, want := range []string{"kyr_session=", "HttpOnly", "SameSite=Strict"} {
		if !strings.Contains(sc, want) {
			t.Fatalf("Set-Cookie %q içinde %q yok", sc, want)
		}
	}
	ck := w.Result().Cookies()[0]
	w = e.do("GET", "/api/auth/me", "", "", ck)
	if w.Code != 200 || w.Body.String() != `{"data":{"role":"yonetici","totp_enabled":false,"username":"admin"}}` {
		t.Fatalf("me: %d %s", w.Code, w.Body)
	}
	if w = e.do("POST", "/api/auth/logout", "", "", ck); w.Code != 204 {
		t.Fatalf("logout: %d", w.Code)
	}
	if w = e.do("GET", "/api/auth/me", "", "", ck); w.Code != 401 {
		t.Fatalf("logout sonrası me: %d", w.Code)
	}
	w = e.do("POST", "/api/auth/login", "text/plain", `{"username":"admin","password":"dogru"}`, nil)
	if w.Code != 415 {
		t.Fatalf("text/plain: %d", w.Code)
	}
}

func TestLoginBodyErrors(t *testing.T) {
	e := newEnv(t)
	if w := e.do("POST", "/api/auth/login", "application/json", `{bozuk`, nil); w.Code != 400 {
		t.Fatalf("bozuk json: %d", w.Code)
	}
	big := `{"username":"` + strings.Repeat("a", 5000) + `","password":"x"}`
	if w := e.do("POST", "/api/auth/login", "application/json", big, nil); w.Code != 400 {
		t.Fatalf("büyük gövde: %d", w.Code)
	}
}

func TestLoginRateLimited(t *testing.T) {
	e := newEnv(t)
	var code int
	for i := 0; i < 7; i++ {
		code = e.do("POST", "/api/auth/login", "application/json", `{"username":"admin","password":"yanlis"}`, nil).Code
	}
	if code != 429 {
		t.Fatalf("son = %d, want 429", code)
	}
}

var protected = []string{
	"/api/stats/summary", "/api/stats/timeseries", "/api/stats/top?dim=srcip", "/api/threats/top?dim=virus",
	"/api/logs", "/api/logs/1-a", "/api/devices", "/api/system", "/api/auth/me",
}

func TestProtectedRoutesRequireSession(t *testing.T) {
	e := newEnv(t)
	for _, p := range protected {
		if w := e.do("GET", p, "", "", nil); w.Code != 401 {
			t.Errorf("%s = %d, want 401", p, w.Code)
		}
	}
}

func TestLogoutWithoutSession(t *testing.T) {
	e := newEnv(t)
	for name, ck := range map[string]*http.Cookie{
		"çerezsiz": nil,
		"geçersiz": {Name: auth.CookieName, Value: "yok-boyle-bir-oturum"},
	} {
		w := e.do("POST", "/api/auth/logout", "", "", ck)
		if w.Code != 204 {
			t.Errorf("%s: logout = %d, want 204", name, w.Code)
		}
		sc := w.Header().Get("Set-Cookie")
		if !strings.Contains(sc, auth.CookieName+"=") || !(strings.Contains(sc, "Max-Age=0") || strings.Contains(sc, "Max-Age=-1") || strings.Contains(sc, "1970")) {
			t.Errorf("%s: çerez temizlenmedi: %q", name, sc)
		}
	}
}

func TestProtectedRoutesOK(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for _, p := range protected {
		if w := e.do("GET", p, "", "", ck); w.Code != 200 {
			t.Errorf("%s = %d %s", p, w.Code, w.Body)
		}
	}
}

func rangeQ(d time.Duration) string {
	v := url.Values{}
	v.Set("from", strconv.FormatInt(fixedNow.Add(-d).UnixMilli(), 10))
	v.Set("to", strconv.FormatInt(fixedNow.UnixMilli(), 10))
	return v.Encode()
}

func TestSummary_MetaAndSource(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/stats/summary?"+rangeQ(24*time.Hour), "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if e.fs.gotSrc != query.Minute {
		t.Fatalf("src = %v", e.fs.gotSrc)
	}
	m := decode(t, w)
	meta := m["meta"].(map[string]any)
	if meta["source"] != "1m" || int64(meta["to"].(float64)) != fixedNow.UnixMilli() ||
		int64(meta["from"].(float64)) != fixedNow.Add(-24*time.Hour).UnixMilli() || meta["step"].(float64) != 0 {
		t.Fatalf("meta = %v", meta)
	}
	d := m["data"].(map[string]any)
	if d["logs"].(float64) != 5 || d["sent_bytes"].(float64) != 7 || d["eps"].(float64) != 1.5 {
		t.Fatalf("data = %v", d)
	}
	w = e.do("GET", "/api/stats/summary?"+rangeQ(30*time.Minute), "", "", ck)
	if decode(t, w)["meta"].(map[string]any)["source"] != "raw" || e.fs.gotSrc != query.Raw {
		t.Fatalf("30dk: %s", w.Body)
	}
}

func TestTimeseries_StepInMeta(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/stats/timeseries?"+rangeQ(24*time.Hour), "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if e.fs.gotStep <= 0 {
		t.Fatal("step geçmedi")
	}
	m := decode(t, w)
	if int64(m["meta"].(map[string]any)["step"].(float64)) != e.fs.gotStep.Milliseconds() {
		t.Fatalf("meta.step = %v, store step = %v", m["meta"], e.fs.gotStep)
	}
	pt := m["data"].([]any)[0].(map[string]any)
	if int64(pt["t"].(float64)) != fixedNow.UnixMilli() || pt["key"] != "a" || pt["logs"].(float64) != 2 {
		t.Fatalf("point = %v", pt)
	}
}

func TestTop_DefaultsAndHasType(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	// 3 saatlik aralık > RawTopMax: srcip -> ips_1h (Hour).
	w := e.do("GET", "/api/stats/top?dim=srcip&"+rangeQ(3*time.Hour), "", "", ck)
	if w.Code != 200 || e.fs.gotLimit != 10 || e.fs.gotSrc != query.Hour {
		t.Fatalf("%d limit=%d src=%v %s", w.Code, e.fs.gotLimit, e.fs.gotSrc, w.Body)
	}
	row := decode(t, w)["data"].([]any)[0].(map[string]any)
	if row["key"] != "k" || row["logs"].(float64) != 3 {
		t.Fatalf("row = %v", row)
	}
	if w = e.do("GET", "/api/threats/top?dim=virus", "", "", ck); w.Code != 200 || e.fs.gotLimit != 10 {
		t.Fatalf("threats: %d %d", w.Code, e.fs.gotLimit)
	}
	if e.do("GET", "/api/stats/top?dim=srcip&limit=abc", "", "", ck).Code != 400 {
		t.Fatal("limit=abc 400 değil")
	}
}

// srcip/dstip: <= 7 gün ips_1h (1h), daha uzunu ips_1d (1d, UTC gün sınırına
// genişletilir); diğer boyutlar 1h'te kalır.
func TestTop_IPDayRouting(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	day := 24 * time.Hour
	cases := []struct {
		dim  string
		span time.Duration
		want query.Source
	}{
		{"srcip", 3 * day, query.Hour},
		{"dstip", 7 * day, query.Hour},
		{"dstip", 10 * day, query.Day},
		{"srcip", 30 * day, query.Day},
		{"app", 30 * day, query.Hour},
	}
	for _, c := range cases {
		w := e.do("GET", "/api/stats/top?dim="+c.dim+"&"+rangeQ(c.span), "", "", ck)
		if w.Code != 200 || e.fs.gotSrc != c.want {
			t.Fatalf("%s %v: %d src=%v %s", c.dim, c.span, w.Code, e.fs.gotSrc, w.Body)
		}
		m := decode(t, w)["meta"].(map[string]any)
		if m["source"] != c.want.String() {
			t.Errorf("%s %v: meta.source = %v", c.dim, c.span, m["source"])
		}
		if c.want != query.Day {
			continue
		}
		from := time.UnixMilli(int64(m["from"].(float64))).UTC()
		to := time.UnixMilli(int64(m["to"].(float64))).UTC()
		wantFrom := fixedNow.Add(-c.span).Truncate(day)
		wantTo := fixedNow.Truncate(day).Add(day)
		if !from.Equal(wantFrom) || !to.Equal(wantTo) || !e.fs.gotF.From.Equal(wantFrom) || !e.fs.gotF.To.Equal(wantTo) {
			t.Errorf("%s %v: meta %v..%v store %v..%v, beklenen %v..%v", c.dim, c.span, from, to, e.fs.gotF.From, e.fs.gotF.To, wantFrom, wantTo)
		}
	}
}

func TestBadParams400(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	to := strconv.FormatInt(fixedNow.UnixMilli(), 10)
	for _, p := range []string{
		"/api/stats/summary?from=abc",
		"/api/stats/summary?from=" + to + "&to=" + to,
		"/api/stats/top?dim=raw",
		"/api/stats/top?dim=srcip&limit=1000",
		"/api/logs?columns=raw",
	} {
		w := e.do("GET", p, "", "", ck)
		msg, _ := decode(t, w)["error"].(string)
		if w.Code != 400 || msg == "" {
			t.Errorf("%s = %d %s", p, w.Code, w.Body)
		}
	}
}

func TestTimeout504(t *testing.T) {
	e := newEnvTimeout(t, 10*time.Millisecond)
	ck := e.login(t)
	e.fs.block = true
	w := e.do("GET", "/api/stats/summary", "", "", ck)
	if w.Code != 504 || decode(t, w)["error"] != "sorgu zaman aşımına uğradı" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestInternalError500(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.fs.err = errors.New("boom")
	for _, p := range []string{"/api/stats/summary", "/api/devices", "/api/system", "/api/logs"} {
		w := e.do("GET", p, "", "", ck)
		if w.Code != 500 || strings.Contains(w.Body.String(), "boom") || decode(t, w)["error"] != "iç hata" {
			t.Errorf("%s = %d %s", p, w.Code, w.Body)
		}
	}
}

func TestLogs(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/logs?limit=5&cursor=c1&columns=ts,msg", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	q := e.fs.gotQ
	if q.Limit != 5 || q.Cursor != "c1" || strings.Join(q.Columns, ",") != "ts,msg" {
		t.Fatalf("query = %+v", q)
	}
	d := decode(t, w)["data"].(map[string]any)
	if d["next"] != "1-a" || len(d["rows"].([]any)) != 1 {
		t.Fatalf("data = %v", d)
	}
	e.do("GET", "/api/logs", "", "", ck)
	if e.fs.gotQ.Limit != 0 || e.fs.gotQ.Columns != nil {
		t.Fatalf("varsayılan query = %+v", e.fs.gotQ)
	}
}

func TestLogsNotFound(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.fs.logFound = false
	w := e.do("GET", "/api/logs/9-z", "", "", ck)
	if w.Code != 404 || decode(t, w)["error"] != "log bulunamadı" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestDevicesAndSystemJSON(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	d := decode(t, e.do("GET", "/api/devices", "", "", ck))["data"].([]any)[0].(map[string]any)
	if d["devid"] != "FG1" || d["source_ip"] != "10.0.0.1" || int64(d["last_seen"].(float64)) != fixedNow.UnixMilli() || d["first_seen"].(float64) != 0 {
		t.Fatalf("device = %v", d)
	}
	s := decode(t, e.do("GET", "/api/system", "", "", ck))["data"].(map[string]any)
	if s["disk_total"].(float64) != 10 || s["oldest_log"].(float64) != 0 || s["tables"].([]any)[0].(map[string]any)["name"] != "logs" {
		t.Fatalf("system = %v", s)
	}
	if _, ok := s["last_1h"].(map[string]any)["udp_kernel_drops"]; !ok {
		t.Fatalf("last_1h = %v", s["last_1h"])
	}
}

func TestUnknownRouteAndMethod(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/yok", "", "", ck)
	if w.Code != 404 || w.Body.String() != `{"error":"bulunamadı"}` {
		t.Fatalf("404: %d %s", w.Code, w.Body)
	}
	for _, c := range [][2]string{{"POST", "/api/health"}, {"GET", "/api/auth/login"}, {"DELETE", "/api/logs/1-a"}, {"POST", "/api/stats/summary"}} {
		w = e.do(c[0], c[1], "", "", ck)
		if w.Code != 405 || !strings.Contains(w.Header().Get("Content-Type"), "application/json") || decode(t, w)["error"] == "" {
			t.Errorf("%v = %d %s", c, w.Code, w.Body)
		}
	}
}

func TestClickHouseLimitErrors504(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for _, tc := range []struct {
		name string
		err  error
		msg  string
	}{
		{"159 timeout", &clickhouse.Exception{Code: 159, Name: "DB::Exception", Message: "Timeout exceeded"}, "sorgu zaman aşımına uğradı"},
		{"241 bellek", fmt.Errorf("özet: %w", &clickhouse.Exception{Code: 241, Name: "DB::Exception", Message: "Memory limit exceeded"}), "sorgu çok büyük, aralığı daraltın"},
	} {
		e.fs.err = tc.err
		w := e.do("GET", "/api/stats/summary", "", "", ck)
		if w.Code != 504 || decode(t, w)["error"] != tc.msg {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
	// Başka bir ClickHouse hatası hâlâ 500 ve ayrıntı sızmaz.
	e.fs.err = &clickhouse.Exception{Code: 60, Message: "Table doesn't exist"}
	w := e.do("GET", "/api/stats/summary", "", "", ck)
	if w.Code != 500 || decode(t, w)["error"] != "iç hata" {
		t.Errorf("diğer hata: %d %s", w.Code, w.Body)
	}
}

func (f *fakeStore) IPInfo(ctx context.Context, ip netip.Addr, now time.Time) (store.IPInfo, error) {
	f.ipCalls++
	out := f.ipInfo
	out.IP = ip.String()
	return out, f.wait(ctx)
}

func (f *fakeStore) Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]store.Anomaly, error) {
	return f.anomalies, f.wait(ctx)
}

func (f *fakeStore) TypeCounts(ctx context.Context, now time.Time, devids []string) ([]store.TypeCount, error) {
	f.countCalls++
	return []store.TypeCount{{Type: "traffic", Subtype: "forward", Count: uint64(f.countCalls)}}, f.wait(ctx)
}

// group=severity yalnız ham logs'ta vardır: 24 saatlik aralık normalde Minute seçerdi, ham kaynak zorlanır.
func TestTimeseries_SeverityForcesRaw(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/stats/timeseries?group=severity&type=utm&"+rangeQ(24*time.Hour), "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if e.fs.gotSrc != query.Raw {
		t.Fatalf("src = %v, Raw bekleniyordu", e.fs.gotSrc)
	}
	if got := decode(t, w)["meta"].(map[string]any)["source"]; got != "raw" {
		t.Fatalf("meta.source = %v", got)
	}
	e.do("GET", "/api/stats/timeseries?group=devid&"+rangeQ(24*time.Hour), "", "", ck)
	if e.fs.gotSrc == query.Raw {
		t.Fatal("devid group ham kaynağı zorlamamalı")
	}
}

func TestTimeseries_SeverityGuards(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	cases := []struct{ name, q, msg string }{
		{"type yok", "group=severity&" + rangeQ(time.Hour), "severity grouping requires type"},
		{"8 gün", "group=severity&type=utm&" + rangeQ(8*24*time.Hour), "severity grouping is limited to 7 days"},
	}
	for _, tc := range cases {
		w := e.do("GET", "/api/stats/timeseries?"+tc.q, "", "", ck)
		if w.Code != 400 || decode(t, w)["error"] != tc.msg {
			t.Errorf("%s: %d %s", tc.name, w.Code, w.Body)
		}
	}
	if w := e.do("GET", "/api/stats/timeseries?group=severity&threats=1&"+rangeQ(time.Hour), "", "", ck); w.Code != 200 {
		t.Errorf("threats=1 (Tehditler sayfası): %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/stats/timeseries?group=severity&type=utm&"+rangeQ(7*24*time.Hour), "", "", ck); w.Code != 200 {
		t.Errorf("7 gün: %d %s", w.Code, w.Body)
	}
}
