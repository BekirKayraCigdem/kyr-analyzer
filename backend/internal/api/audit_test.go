package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/alerts"
	"kyr-analyzer/backend/internal/audit"
	"kyr-analyzer/backend/internal/store"
)

type fakeAudit struct {
	rows []store.AuditEntry
	q    store.AuditQuery
	list []store.AuditEntry
	err  error
}

func (f *fakeAudit) Put(_ context.Context, l ...store.AuditEntry) error {
	f.rows = append(f.rows, l...)
	return nil
}
func (f *fakeAudit) List(_ context.Context, q store.AuditQuery) ([]store.AuditEntry, error) {
	f.q = q
	return f.list, f.err
}
func (f *fakeAudit) Users(context.Context, time.Time, time.Time) ([]string, error) {
	return []string{"admin", "silinen"}, nil
}

// auditEnv işlem kaydı açık bir ortamdır; last bekleyenleri yazıp son satırı ve toplamı verir.
func auditEnv(t *testing.T) (*env, *fakeAudit, func() (store.AuditEntry, int)) {
	e, f := newEnv(t), &fakeAudit{}
	e.audit = &audit.Log{Store: f, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	e.rebuild()
	return e, f, func() (store.AuditEntry, int) {
		_ = e.audit.Flush(context.Background())
		if len(f.rows) == 0 {
			return store.AuditEntry{}, 0
		}
		return f.rows[len(f.rows)-1], len(f.rows)
	}
}

func change(x store.AuditEntry, key string) string {
	for _, c := range x.Changes {
		if c.Key == key {
			return c.Old + ">" + c.New
		}
	}
	return "yok"
}

// Veri değiştiren her rota ya kaydedilir ya da bilerek atlanır; yeni bir rota unutulamaz.
func TestAuditCoversWrites(t *testing.T) {
	src, err := os.ReadFile("router.go")
	if err != nil {
		t.Fatal(err)
	}
	routes := map[string]bool{}
	for _, m := range regexp.MustCompile(`route\("([A-Z]+)", "([^"]+)"`).FindAllStringSubmatch(string(src), -1) {
		key := m[1] + " " + m[2]
		routes[key] = true
		if m[1] != "GET" && (auditActions[key] != "") == slices.Contains(auditSkip, key) {
			t.Errorf("%s işlem kaydına alınmalı ya da auditSkip'e yazılmalı", key)
		}
	}
	if len(routes) < 90 {
		t.Fatalf("rota = %d", len(routes))
	}
	for k, a := range auditActions {
		if cat, _, _ := strings.Cut(a, "."); !routes[k] || !slices.Contains(auditCategories, cat) {
			t.Errorf("geçersiz kayıt: %s %s", k, a)
		}
	}
}

func TestAuditLogin(t *testing.T) {
	e, _, last := auditEnv(t)
	post := func(user, pass string) int {
		return e.do("POST", "/api/auth/login", "application/json", `{"username":"`+user+`","password":"`+pass+`"}`, nil).Code
	}
	ck := e.login(t)
	if x, n := last(); n != 1 || x.Action != "auth.login" || x.User != "admin" || x.Result != audit.OK || x.IP != "192.0.2.1" || !x.At.Equal(fixedNow) {
		t.Errorf("giriş = %+v (%d)", x, n)
	}
	post("Admin", "yanlis-parola")
	if x, _ := last(); x.User != "admin" || x.Result != audit.Denied {
		t.Errorf("yanlış parola = %+v", x)
	}
	// Ad alanına yazılan parola kayda geçmemeli.
	post("GizliParolam1", "x")
	x, n := last()
	if b, _ := json.Marshal(x); x.User != "" || change(x, "reason") != ">unknown_user" || strings.Contains(strings.ToLower(string(b)), "gizli") {
		t.Errorf("bilinmeyen = %s", b)
	}
	// Sınıra takılan adres bir kez yazılır.
	for range 30 {
		post("admin", "yanlis")
	}
	x, m := last()
	if change(x, "reason") != ">too_many_attempts" || m-n > 12 {
		t.Errorf("sınır = %+v (%d)", x, m-n)
	}
	e.do("POST", "/api/auth/logout", "", "", ck)
	if x, _ := last(); x.Action != "auth.logout" || x.User != "admin" {
		t.Errorf("çıkış = %+v", x)
	}
	_, a := last()
	e.do("POST", "/api/auth/logout", "", "", nil)
	e.do("POST", "/api/users", "application/json", `{}`, nil)
	if _, b := last(); b != a {
		t.Error("oturumsuz istek kaydedildi")
	}
}

func TestAuditTOTPLogin(t *testing.T) {
	e, _, last := auditEnv(t)
	secret, _, _ := e.enableTOTP(t, "admin")
	if x, _ := last(); x.Action != "auth.totp_enable" || x.Result != audit.OK || strings.Contains(change(x, "password"), "dogru") {
		t.Errorf("2FA = %+v", x)
	}
	e.clock = e.clock.Add(time.Minute)
	_, n := last()
	ch := e.challenge(t, "admin")
	if _, m := last(); m != n {
		t.Error("yarım giriş kaydedildi")
	}
	e.totpLogin(ch, "000000")
	if x, _ := last(); x.User != "admin" || x.Result != audit.Denied {
		t.Errorf("yanlış kod = %+v", x)
	}
	if w := e.totpLogin(ch, e.code(secret)); w.Code != http.StatusNoContent {
		t.Fatalf("kod = %d", w.Code)
	}
	if x, _ := last(); x.User != "admin" || x.Result != audit.OK || change(x, "method") != ">2fa" {
		t.Errorf("2FA girişi = %+v", x)
	}
}

func TestAuditChanges(t *testing.T) {
	e, _, last := auditEnv(t)
	e.alerts = &alerts.FileStore{Dir: filepath.Join(t.TempDir())}
	e.rebuild()
	admin, viewer := e.login(t), e.loginAs(t, "izle", "dogru")
	js := func(method, path, body string, want int) store.AuditEntry {
		t.Helper()
		if w := e.do(method, path, "application/json", body, admin); w.Code != want {
			t.Fatalf("%s %s = %d %s", method, path, w.Code, w.Body)
		}
		x, _ := last()
		return x
	}
	if x := js("PUT", "/api/settings", `{"retention.raw_days":45}`, 204); x.User != "admin" || x.Action != "settings.update" || !strings.HasSuffix(change(x, "retention.raw_days"), ">45") {
		t.Errorf("ayar = %+v", x)
	}
	if x := js("POST", "/api/users", `{"username":"yeni","role":"izleyici","password":"CokGizli-12345"}`, 201); x.Target != "yeni" || change(x, "role") != ">izleyici" || len(x.Changes) != 1 {
		t.Errorf("kullanıcı = %+v", x)
	}
	if x := js("PATCH", "/api/users/yeni", `{"disabled":true}`, 204); change(x, "disabled") != "false>true" || len(x.Changes) != 1 {
		t.Errorf("güncelleme = %+v", x)
	}
	put := `{"telegram":{"enabled":true,"chat_id":"5","bot_token":"123:GIZLI"},"email":{"host":"smtp.x","password":"PAROLA"}}`
	if x := js("PUT", "/api/alerts", put, 204); change(x, "email.password_set") != "false>true" || change(x, "email.password") != "yok" {
		t.Errorf("ilk parola = %+v", x)
	}
	x := js("PUT", "/api/alerts", strings.Replace(put, `"5"`, `"6"`, 1), 204)
	if b, _ := json.Marshal(x); change(x, "telegram.chat_id") != "5>6" || change(x, "email.password") != ">***" || strings.Contains(string(b), "GIZLI") || strings.Contains(string(b), "PAROLA") {
		t.Errorf("uyarı = %s", b)
	}
	_, n := last()
	js("PATCH", "/api/users/yeni", `{"role":"kral"}`, 400)
	if _, m := last(); m != n {
		t.Error("hatalı form kaydedildi")
	}
	e.do("DELETE", "/api/users/admin", "", "", viewer)
	if x, _ := last(); x.User != "izle" || x.Action != "user.delete" || x.Target != "admin" || x.Result != audit.Denied {
		t.Errorf("yetkisiz = %+v", x)
	}
	if x := js("POST", "/api/auth/password", `{"old":"yanlis","new":"CokGizli-12345"}`, 400); x.Action != "auth.password" || x.Result != audit.Denied {
		t.Errorf("parola = %+v", x)
	}
}

func TestAuditList(t *testing.T) {
	e, f, _ := auditEnv(t)
	admin, viewer := e.login(t), e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/audit?from=1&to=2", "", "", viewer); w.Code != http.StatusForbidden {
		t.Errorf("izleyici = %d", w.Code)
	}
	if w := e.do("DELETE", "/api/audit", "", "", admin); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("silme = %d", w.Code)
	}
	f.list = []store.AuditEntry{{ID: "b", At: fixedNow, User: "admin", Action: "auth.login"}, {ID: "a-1", At: fixedNow.Add(-time.Second), Action: "auth.login"}, {ID: "c", At: fixedNow.Add(-time.Minute)}}
	d := decode(t, e.do("GET", "/api/audit?from=1000&to=2000&limit=2&user=admin&category=auth&result=ok&q=%20x%20", "", "", admin))["data"].(map[string]any)
	next := d["next"].(string)
	if len(d["rows"].([]any)) != 2 || !strings.HasSuffix(next, "-a-1") || len(d["users"].([]any)) != 2 || f.q.Limit != 3 || f.q.User != "admin" || f.q.Category != "auth" || f.q.Result != "ok" || f.q.Search != "x" {
		t.Errorf("liste = %v, sorgu = %+v", d, f.q)
	}
	e.do("GET", "/api/audit?from=1000&to=2000&before="+next, "", "", admin)
	if f.q.BeforeID != "a-1" || !f.q.Before.Equal(fixedNow.Add(-time.Second)) {
		t.Errorf("imleç = %+v", f.q)
	}
	for _, q := range []string{"", "?from=2&to=1", "?from=1&to=2&category=x", "?from=1&to=2&result=x", "?from=1&to=2&limit=1001", "?from=1&to=2&before=x", "?from=1&to=99999999999999"} {
		if w := e.do("GET", "/api/audit"+q, "", "", admin); w.Code != http.StatusBadRequest {
			t.Errorf("%q = %d", q, w.Code)
		}
	}
	f.err = errors.New("x")
	if w := e.do("GET", "/api/audit?from=1&to=2", "", "", admin); w.Code != http.StatusInternalServerError {
		t.Errorf("hata = %d", w.Code)
	}
}
