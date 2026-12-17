package api

import (
	"context"
	"errors"
	"net/http"
	"sort"
	"strings"
	"sync"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/auth"
)

type fakeUsers struct {
	mu       sync.Mutex
	m        map[string]auth.User
	failList bool   // true iken ListUsers hata verir
	onPut    func() // PutUser sonrası çağrılır
}

func newFakeUsers() *fakeUsers { return &fakeUsers{m: map[string]auth.User{}} }

func (f *fakeUsers) ListUsers(ctx context.Context) ([]auth.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failList {
		return nil, errors.New("liste okunamadı")
	}
	out := make([]auth.User, 0, len(f.m))
	for _, u := range f.m {
		out = append(out, u)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Username < out[j].Username })
	return out, nil
}
func (f *fakeUsers) PutUser(ctx context.Context, u auth.User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.m[u.Username] = u
	if f.onPut != nil {
		f.onPut()
	}
	return nil
}
func (f *fakeUsers) DeleteUser(ctx context.Context, n string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.m, n)
	return nil
}
func (f *fakeUsers) TouchLogin(ctx context.Context, n string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	u := f.m[n]
	u.LastLogin = at
	f.m[n] = u
	return nil
}

func (f *fakeUsers) get(n string) (auth.User, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	u, ok := f.m[n]
	return u, ok
}

const jsonCT = "application/json"

func TestUsersCRUD(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)

	w := e.do("GET", "/api/users", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("liste: %d %s", w.Code, w.Body)
	}
	rows := decode(t, w)["data"].([]any)
	if len(rows) != 2 {
		t.Fatalf("kullanıcı sayısı %d", len(rows))
	}
	first := rows[0].(map[string]any)
	for _, k := range []string{"username", "role", "disabled", "created_at", "last_login"} {
		if _, ok := first[k]; !ok {
			t.Errorf("liste alanı yok: %s", k)
		}
	}
	if strings.Contains(w.Body.String(), "password") {
		t.Errorf("liste parola sızdırıyor: %s", w.Body)
	}

	// Parolasız oluşturma: üretilen parola döner ve geçerlidir.
	w = e.do("POST", "/api/users", jsonCT, `{"username":" Yeni ","role":"izleyici"}`, ck)
	if w.Code != 201 {
		t.Fatalf("oluştur: %d %s", w.Code, w.Body)
	}
	pw, _ := decode(t, w)["data"].(map[string]any)["password"].(string)
	if len(pw) != 16 {
		t.Fatalf("üretilen parola %q", pw)
	}
	if u, ok := e.users.get("yeni"); !ok || u.Role != auth.RoleViewer || u.CreatedAt.IsZero() {
		t.Fatalf("kayıt: %+v %v", u, ok)
	}
	e.loginAs(t, "yeni", pw)

	// Parolalı oluşturma: gövde boş.
	w = e.do("POST", "/api/users", jsonCT, `{"username":"ikinci","role":"yonetici","password":"uzunparola123"}`, ck)
	if w.Code != 201 || w.Body.String() != `{"data":{}}` {
		t.Fatalf("parolalı: %d %s", w.Code, w.Body)
	}
	e.loginAs(t, "ikinci", "uzunparola123")

	// Hatalar.
	for name, c := range map[string]struct {
		body string
		code int
	}{
		"var":         {`{"username":"yeni","role":"izleyici"}`, 409},
		"kötü ad":     {`{"username":"a b","role":"izleyici"}`, 400},
		"kısa ad":     {`{"username":"a","role":"izleyici"}`, 400},
		"kötü rol":    {`{"username":"yeni2","role":"root"}`, 400},
		"kısa parola": {`{"username":"yeni3","role":"izleyici","password":"kisa"}`, 400},
		"bozuk":       {`{`, 400},
	} {
		if w := e.do("POST", "/api/users", jsonCT, c.body, ck); w.Code != c.code {
			t.Errorf("%s: %d %s, want %d", name, w.Code, w.Body, c.code)
		}
	}
	w = e.do("POST", "/api/users", jsonCT, `{"username":"yeni","role":"izleyici"}`, ck)
	if decode(t, w)["error"] != "kullanıcı zaten var" {
		t.Errorf("409 mesajı: %s", w.Body)
	}
	if w := e.do("POST", "/api/users", "text/plain", `{}`, ck); w.Code != 415 {
		t.Errorf("415: %d", w.Code)
	}

	// PATCH: rol/devre dışı; oturumlar düşer.
	vck := e.loginAs(t, "yeni", pw)
	if w := e.do("PATCH", "/api/users/yeni", jsonCT, `{"role":"yonetici"}`, ck); w.Code != 204 {
		t.Fatalf("patch rol: %d %s", w.Code, w.Body)
	}
	if u, _ := e.users.get("yeni"); u.Role != auth.RoleAdmin {
		t.Errorf("rol değişmedi: %+v", u)
	}
	if w := e.do("GET", "/api/auth/me", "", "", vck); w.Code != 401 {
		t.Errorf("patch sonrası oturum düşmeli: %d", w.Code)
	}
	if w := e.do("PATCH", "/api/users/yeni", jsonCT, `{"disabled":true}`, ck); w.Code != 204 {
		t.Fatalf("patch devre dışı: %d", w.Code)
	}
	if w := e.do("POST", "/api/auth/login", jsonCT, `{"username":"yeni","password":"`+pw+`"}`, nil); w.Code != 401 {
		t.Errorf("devre dışı giriş: %d", w.Code)
	}
	if w := e.do("PATCH", "/api/users/yeni", jsonCT, `{"role":"x"}`, ck); w.Code != 400 {
		t.Errorf("kötü rol: %d", w.Code)
	}

	// Parola sıfırlama.
	w = e.do("POST", "/api/users/yeni/reset-password", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("reset: %d %s", w.Code, w.Body)
	}
	npw := decode(t, w)["data"].(map[string]any)["password"].(string)
	if len(npw) != 16 || npw == pw {
		t.Fatalf("yeni parola %q", npw)
	}
	if u, _ := e.users.get("yeni"); u.PasswordChangedAt.IsZero() || !u.PasswordChangedAt.Equal(fixedNow) {
		t.Errorf("password_changed_at: %v", u.PasswordChangedAt)
	}
	e.do("PATCH", "/api/users/yeni", jsonCT, `{"disabled":false}`, ck)
	e.loginAs(t, "yeni", npw)

	// Silme: oturum düşer.
	ock := e.loginAs(t, "yeni", npw)
	if w := e.do("DELETE", "/api/users/yeni", "", "", ck); w.Code != 204 {
		t.Fatalf("sil: %d %s", w.Code, w.Body)
	}
	if _, ok := e.users.get("yeni"); ok {
		t.Error("silinmedi")
	}
	if w := e.do("GET", "/api/auth/me", "", "", ock); w.Code != 401 {
		t.Errorf("silinen oturum: %d", w.Code)
	}

	// 404.
	for _, r := range [][2]string{{"PATCH", "/api/users/yok"}, {"DELETE", "/api/users/yok"}, {"POST", "/api/users/yok/reset-password"}} {
		w := e.do(r[0], r[1], jsonCT, `{"role":"izleyici"}`, ck)
		if w.Code != 404 || decode(t, w)["error"] != "kullanıcı bulunamadı" {
			t.Errorf("%v: %d %s", r, w.Code, w.Body)
		}
	}
}

func TestUsers_LastAdmin409(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for name, r := range map[string][3]string{
		"rol düşür":  {"PATCH", "/api/users/admin", `{"role":"izleyici"}`},
		"devre dışı": {"PATCH", "/api/users/admin", `{"disabled":true}`},
		"sil":        {"DELETE", "/api/users/admin", ``},
	} {
		w := e.do(r[0], r[1], jsonCT, r[2], ck)
		if w.Code != 409 || w.Body.String() != `{"error":"son etkin yönetici kaldırılamaz"}` {
			t.Errorf("%s: %d %s", name, w.Code, w.Body)
		}
	}
	if u, _ := e.users.get("admin"); u.Role != auth.RoleAdmin || u.Disabled {
		t.Errorf("admin değişti: %+v", u)
	}
	// İkinci yönetici varsa serbest.
	e.do("POST", "/api/users", jsonCT, `{"username":"baska","role":"yonetici","password":"uzunparola123"}`, ck)
	if w := e.do("PATCH", "/api/users/admin", jsonCT, `{"role":"izleyici"}`, ck); w.Code != 204 {
		t.Errorf("ikinci yönetici varken: %d %s", w.Code, w.Body)
	}
}

// writeRoutes yönetici gerektiren her yazma ucudur (ve yalnız yöneticiye açık GET uçları); yeni uçlar buraya eklenir.
var writeRoutes = []struct{ Method, Path string }{
	{"PUT", "/api/settings"},
	{"POST", "/api/users"},
	{"PATCH", "/api/users/x"},
	{"DELETE", "/api/users/x"},
	{"POST", "/api/users/x/reset-password"},
	{"POST", "/api/devices"},
	{"PATCH", "/api/devices/x"},
	{"DELETE", "/api/devices/x"},
	{"POST", "/api/update/check"},
	{"POST", "/api/update/apply"},
	{"POST", "/api/backups"},
	{"GET", "/api/backups"},
	{"GET", "/api/backups/kyr-20261210-120000.zip"},
	{"GET", "/api/geoip"},
	{"POST", "/api/geoip/update"},
	{"POST", "/api/geoip/upload"},
	{"GET", "/api/sessions"},
	{"DELETE", "/api/sessions/x"},
	{"POST", "/api/users/x/reset-totp"},
}

func TestViewerGets403OnEveryWrite(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	for _, r := range writeRoutes {
		w := e.do(r.Method, r.Path, jsonCT, `{}`, ck)
		if w.Code != 403 || decode(t, w)["error"] != "bu işlem için yönetici yetkisi gerekir" {
			t.Errorf("%s %s = %d %s", r.Method, r.Path, w.Code, w.Body)
		}
		if w := e.do(r.Method, r.Path, jsonCT, `{}`, nil); w.Code != 401 {
			t.Errorf("%s %s oturumsuz = %d", r.Method, r.Path, w.Code)
		}
	}
	// Yönetici listesi izleyiciye de kapalı.
	if w := e.do("GET", "/api/users", "", "", ck); w.Code != 403 {
		t.Errorf("GET /api/users izleyici = %d", w.Code)
	}
}

func TestMe_ReturnsRole(t *testing.T) {
	e := newEnv(t)
	for user, role := range map[string]string{"admin": "yonetici", "izle": "izleyici"} {
		w := e.do("GET", "/api/auth/me", "", "", e.loginAs(t, user, "dogru"))
		if w.Code != 200 || w.Body.String() != `{"data":{"role":"`+role+`","totp_enabled":false,"username":"`+user+`"}}` {
			t.Errorf("%s: %d %s", user, w.Code, w.Body)
		}
	}
}

func TestChangePassword(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	other := e.loginAs(t, "izle", "dogru")

	cases := []struct {
		name, body string
		code       int
		msg        string
	}{
		{"yanlış eski", `{"old":"yanlis","new":"yeniparola123"}`, 400, "mevcut parola hatalı"},
		{"kısa yeni", `{"old":"dogru","new":"kisa"}`, 400, "parola en az 10 karakter olmalı"},
	}
	for _, c := range cases {
		w := e.do("POST", "/api/auth/password", jsonCT, c.body, ck)
		if w.Code != c.code || decode(t, w)["error"] != c.msg {
			t.Errorf("%s: %d %s", c.name, w.Code, w.Body)
		}
	}
	if w := e.do("POST", "/api/auth/password", "text/plain", `{}`, ck); w.Code != 415 {
		t.Errorf("415: %d", w.Code)
	}
	if w := e.do("POST", "/api/auth/password", jsonCT, `{"old":"dogru","new":"yeniparola123"}`, nil); w.Code != 401 {
		t.Errorf("oturumsuz: %d", w.Code)
	}

	w := e.do("POST", "/api/auth/password", jsonCT, `{"old":"dogru","new":"yeniparola123"}`, ck)
	if w.Code != 204 {
		t.Fatalf("değiştir: %d %s", w.Code, w.Body)
	}
	var fresh *http.Cookie
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.CookieName {
			fresh = c
		}
	}
	if fresh == nil || fresh.Value == ck.Value {
		t.Fatalf("yeni çerez yok: %v", fresh)
	}
	if w := e.do("GET", "/api/auth/me", "", "", fresh); w.Code != 200 {
		t.Errorf("yeni çerez: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", "", "", other); w.Code != 401 {
		t.Errorf("diğer oturum düşmeli: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", "", "", ck); w.Code != 401 {
		t.Errorf("eski oturum düşmeli: %d", w.Code)
	}
	if u, _ := e.users.get("izle"); !u.PasswordChangedAt.Equal(fixedNow) {
		t.Errorf("password_changed_at: %v", u.PasswordChangedAt)
	}
	e.loginAs(t, "izle", "yeniparola123")
}

func TestChangePassword_RateLimited(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	var code int
	for i := 0; i < 7; i++ {
		code = e.do("POST", "/api/auth/password", jsonCT, `{"old":"yanlis","new":"yeniparola123"}`, ck).Code
	}
	if code != 429 {
		t.Fatalf("son = %d, want 429", code)
	}
}

func TestPasswordMinCountsCharacters(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	// 9 karakter ama 18 bayt: reddedilmeli.
	w := e.do("POST", "/api/users", jsonCT, `{"username":"turk","role":"izleyici","password":"şşşşşşşşş"}`, ck)
	if w.Code != 400 {
		t.Fatalf("9 karakter: %d %s", w.Code, w.Body)
	}
	w = e.do("POST", "/api/users", jsonCT, `{"username":"turk","role":"izleyici","password":"şşşşşşşşşş"}`, ck)
	if w.Code != 201 {
		t.Fatalf("10 karakter: %d %s", w.Code, w.Body)
	}
}

func TestResetPassword_RefreshFailureStillDropsSessions(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	vck := e.loginAs(t, "izle", "dogru")
	// Yazımdan sonra önbellek yenilemesi başarısız olsun.
	e.users.onPut = func() { e.users.failList = true }
	w := e.do("POST", "/api/users/izle/reset-password", "", "", ck)
	e.users.mu.Lock()
	e.users.failList, e.users.onPut = false, nil
	e.users.mu.Unlock()
	if w.Code != 500 {
		t.Fatalf("reset = %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/auth/me", "", "", vck); w.Code != 401 {
		t.Fatalf("oturum düşmeliydi: %d", w.Code)
	}
}
