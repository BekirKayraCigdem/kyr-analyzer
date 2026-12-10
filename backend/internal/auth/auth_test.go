package auth

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.t
}

func (c *clock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.t = c.t.Add(d)
}

type fakeStore struct {
	mu    sync.Mutex
	users map[string]User
	err   error
	puts  int
	touch int
}

func newFakeStore() *fakeStore { return &fakeStore{users: map[string]User{}} }

func (f *fakeStore) ListUsers(ctx context.Context) ([]User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return nil, f.err
	}
	out := make([]User, 0, len(f.users))
	for _, u := range f.users {
		out = append(out, u)
	}
	return out, nil
}

func (f *fakeStore) PutUser(ctx context.Context, u User) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts++
	f.users[u.Username] = u
	return nil
}

func (f *fakeStore) DeleteUser(ctx context.Context, name string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.users, name)
	return nil
}

func (f *fakeStore) TouchLogin(ctx context.Context, name string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.touch++
	u := f.users[name]
	u.LastLogin = at
	f.users[name] = u
	return nil
}

func mustHash(t *testing.T, pw string) string {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	return string(h)
}

func newTest(t *testing.T, secure bool) (*Auth, *clock) {
	a, clk, _ := newTestStore(t, secure)
	return a, clk
}

func newTestStore(t *testing.T, secure bool) (*Auth, *clock, *fakeStore) {
	t.Helper()
	clk := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	fs := newFakeStore()
	fs.users["admin"] = User{Username: "admin", PasswordHash: mustHash(t, "dogru"), Role: RoleAdmin, CreatedAt: clk.now(), PasswordChangedAt: clk.now()}
	a := New(Config{SessionTTL: time.Hour, Secure: secure, BcryptCost: bcrypt.MinCost}, fs, clk.now)
	if err := a.RefreshUsers(context.Background()); err != nil {
		t.Fatal(err)
	}
	return a, clk, fs
}

var bg = context.Background()

func TestLogin_Success(t *testing.T) {
	a, _ := newTest(t, false)
	tok, err := a.Login(bg, "admin", "dogru", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if len(tok) != 64 {
		t.Errorf("token uzunlugu %d", len(tok))
	}
	if !a.Valid(tok) {
		t.Error("token gecerli olmali")
	}
	if a.Valid("") || a.Valid("yok") {
		t.Error("bilinmeyen token gecersiz olmali")
	}
}

func TestLogin_WrongUser(t *testing.T) {
	a, _ := newTest(t, false)
	if _, err := a.Login(bg, "baska", "dogru", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	a, _ := newTest(t, false)
	if _, err := a.Login(bg, "admin", "yanlis", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
}

func TestSession_Expires(t *testing.T) {
	a, clk := newTest(t, false)
	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	clk.advance(time.Hour + time.Second)
	if a.Valid(tok) {
		t.Error("oturum suresi dolmus olmali")
	}
	a.mu.Lock()
	n := len(a.sessions)
	a.mu.Unlock()
	if n != 0 {
		t.Errorf("suresi dolan oturum silinmeli, kalan %d", n)
	}
}

func TestLogout(t *testing.T) {
	a, _ := newTest(t, false)
	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	a.Logout(tok)
	if a.Valid(tok) {
		t.Error("cikis sonrasi gecersiz olmali")
	}
}

func TestRateLimit(t *testing.T) {
	a, clk := newTest(t, false)
	for i := 0; i < 5; i++ {
		if _, err := a.Login(bg, "admin", "yanlis", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("deneme %d: %v", i, err)
		}
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("ErrRateLimited bekleniyordu: %v", err)
	}
	if _, err := a.Login(bg, "admin", "dogru", "2.2.2.2"); err != nil {
		t.Fatalf("farkli IP etkilenmemeli: %v", err)
	}
	clk.advance(15*time.Minute + time.Second)
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); err != nil {
		t.Fatalf("pencere bitince giris basarili olmali: %v", err)
	}
}

func TestRateLimit_SuccessResetsAndPrunes(t *testing.T) {
	a, clk := newTest(t, false)
	for i := 0; i < 4; i++ {
		a.Login(bg, "admin", "yanlis", "1.1.1.1")
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	// sayac sifirlandi: 4 yanlis daha engellenmemeli
	for i := 0; i < 4; i++ {
		if _, err := a.Login(bg, "admin", "yanlis", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("deneme %d: %v", i, err)
		}
	}
	a.Login(bg, "admin", "yanlis", "3.3.3.3")
	clk.advance(16 * time.Minute)
	a.Login(bg, "admin", "dogru", "9.9.9.9") // budama tetikler
	a.mu.Lock()
	n := len(a.fails)
	a.mu.Unlock()
	if n != 0 {
		t.Errorf("eski basarisizlik kayitlari budanmali, kalan %d", n)
	}
}

func TestMiddleware(t *testing.T) {
	a, _ := newTest(t, false)
	called := false
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/x", nil))
	if rec.Code != 401 || called {
		t.Fatalf("401 bekleniyordu: %d called=%v", rec.Code, called)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
		t.Errorf("content-type %q", ct)
	}
	var body map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil || body["error"] != "oturum gerekli" {
		t.Errorf("govde: %q %v", rec.Body.String(), err)
	}

	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	req := httptest.NewRequest("GET", "/x", nil)
	req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != 200 || !called {
		t.Fatalf("ic handler cagrilmali: %d", rec.Code)
	}
}

func TestClientIP(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	r.RemoteAddr = "192.168.1.9:5555"
	if got := ClientIP(r); got != "192.168.1.9" {
		t.Errorf("RemoteAddr: %q", got)
	}
	r.Header.Set("X-Forwarded-For", "1.1.1.1, 10.0.0.5")
	if got := ClientIP(r); got != "10.0.0.5" {
		t.Errorf("XFF: %q", got)
	}
}

func TestSetCookie(t *testing.T) {
	for _, secure := range []bool{false, true} {
		a, _ := newTest(t, secure)
		rec := httptest.NewRecorder()
		a.SetCookie(rec, "tok")
		cs := rec.Result().Cookies()
		if len(cs) != 1 {
			t.Fatalf("cerez sayisi %d", len(cs))
		}
		c := cs[0]
		if c.Name != CookieName || c.Value != "tok" || !c.HttpOnly || c.SameSite != http.SameSiteStrictMode ||
			c.Secure != secure || c.MaxAge != 3600 || c.Path != "/" {
			t.Errorf("cerez: %+v", c)
		}
	}
}

func TestClearCookie(t *testing.T) {
	a, _ := newTest(t, true)
	rec := httptest.NewRecorder()
	a.ClearCookie(rec)
	cs := rec.Result().Cookies()
	if len(cs) != 1 || cs[0].MaxAge >= 0 || cs[0].Name != CookieName {
		t.Errorf("cerez: %+v", cs)
	}
}

func TestHashPassword(t *testing.T) {
	h, err := HashPassword("pw")
	if err != nil {
		t.Fatal(err)
	}
	if bcrypt.CompareHashAndPassword([]byte(h), []byte("pw")) != nil {
		t.Error("hash dogrulanmali")
	}
	if c, _ := bcrypt.Cost([]byte(h)); c != 12 {
		t.Errorf("cost %d", c)
	}
}

func TestRateLimit_Concurrent(t *testing.T) {
	a, _ := newTest(t, false)
	const n = 20
	errs := make(chan error, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, err := a.Login(bg, "admin", "yanlis", "1.1.1.1")
			errs <- err
		}()
	}
	wg.Wait()
	close(errs)
	invalid, limited := 0, 0
	for err := range errs {
		switch {
		case errors.Is(err, ErrInvalid):
			invalid++
		case errors.Is(err, ErrRateLimited):
			limited++
		default:
			t.Fatalf("beklenmeyen hata: %v", err)
		}
	}
	if invalid > maxFails || invalid+limited != n {
		t.Errorf("invalid=%d limited=%d, en fazla %d invalid bekleniyordu", invalid, limited, maxFails)
	}
	if _, err := a.Login(bg, "admin", "dogru", "2.2.2.2"); err != nil {
		t.Errorf("farkli IP etkilenmemeli: %v", err)
	}
}

func TestLogin_NormalizesUsername(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	if _, err := a.Login(bg, "Admin ", "dogru", "1.1.1.1"); err != nil {
		t.Fatalf("Admin  girişi: %v", err)
	}
	if fs.touch != 1 {
		t.Errorf("TouchLogin çağrısı %d", fs.touch)
	}
}

func TestLogin_DisabledUserRejected(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	u := fs.users["admin"]
	u.Disabled = true
	fs.users["admin"] = u
	if err := a.RefreshUsers(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
}

func serve(h http.Handler, tok string) *httptest.ResponseRecorder {
	req := httptest.NewRequest("GET", "/x", nil)
	if tok != "" {
		req.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestMiddleware_RoleChangeTakesEffectAfterRefresh(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	h := a.RequireAdmin(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	if rec := serve(h, tok); rec.Code != 200 {
		t.Fatalf("yönetici: %d", rec.Code)
	}
	u := fs.users["admin"]
	u.Role = RoleViewer
	if err := fs.PutUser(bg, u); err != nil {
		t.Fatal(err)
	}
	if err := a.RefreshUsers(bg); err != nil {
		t.Fatal(err)
	}
	rec := serve(h, tok)
	if rec.Code != 403 || !strings.Contains(rec.Body.String(), "bu işlem için yönetici yetkisi gerekir") {
		t.Fatalf("izleyici: %d %s", rec.Code, rec.Body)
	}
}

func TestMiddleware_PasswordChangedInvalidatesOlderSessions(t *testing.T) {
	a, clk, fs := newTestStore(t, false)
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	clk.advance(time.Minute)
	u := fs.users["admin"]
	u.PasswordChangedAt = clk.now()
	fs.users["admin"] = u
	if err := a.RefreshUsers(bg); err != nil {
		t.Fatal(err)
	}
	if rec := serve(h, tok); rec.Code != 401 {
		t.Fatalf("eski oturum: %d", rec.Code)
	}
	tok2, err := a.Login(bg, "admin", "dogru", "1.1.1.1")
	if err != nil {
		t.Fatal(err)
	}
	if rec := serve(h, tok2); rec.Code != 200 {
		t.Fatalf("yeni oturum: %d", rec.Code)
	}
}

func TestMiddleware_DisabledOrDeletedUserLosesSession(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	delete(fs.users, "admin")
	_ = a.RefreshUsers(bg)
	if rec := serve(h, tok); rec.Code != 401 {
		t.Fatalf("silinmiş kullanıcı: %d", rec.Code)
	}
}

func TestMiddleware_ContextUser(t *testing.T) {
	a, _ := newTest(t, false)
	var got User
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got, _ = FromContext(r.Context())
	}))
	tok, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	serve(h, tok)
	if got.Username != "admin" || got.Role != RoleAdmin {
		t.Fatalf("bağlamdaki kullanıcı: %+v", got)
	}
}

func TestDropSessions(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	fs.users["ali"] = User{Username: "ali", PasswordHash: mustHash(t, "dogru"), Role: RoleViewer}
	_ = a.RefreshUsers(bg)
	t1, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	t2, _ := a.Login(bg, "admin", "dogru", "1.1.1.1")
	t3, _ := a.Login(bg, "ali", "dogru", "1.1.1.1")
	a.DropSessions("admin")
	if a.Valid(t1) || a.Valid(t2) {
		t.Error("admin oturumları düşmeli")
	}
	if !a.Valid(t3) {
		t.Error("ali oturumu kalmalı")
	}
}

func TestEnsureBootstrap_OnlyWhenEmpty(t *testing.T) {
	clk := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	fs := newFakeStore()
	a := New(Config{SessionTTL: time.Hour, BcryptCost: bcrypt.MinCost}, fs, clk.now)
	created, err := a.EnsureBootstrap(bg, " Root ", mustHash(t, "pw"))
	if err != nil || !created {
		t.Fatalf("created=%v err=%v", created, err)
	}
	u, ok := fs.users["root"]
	if !ok || u.Role != RoleAdmin || u.CreatedAt.IsZero() {
		t.Fatalf("kullanıcı: %+v", u)
	}
	created, err = a.EnsureBootstrap(bg, "baska", mustHash(t, "pw"))
	if err != nil || created {
		t.Fatalf("ikinci: created=%v err=%v", created, err)
	}
	if _, ok := fs.users["baska"]; ok {
		t.Error("ikinci kullanıcı oluşmamalı")
	}
}

func TestLastAdminViolation(t *testing.T) {
	adm := func(n string) User { return User{Username: n, Role: RoleAdmin} }
	one := []User{adm("a"), {Username: "v", Role: RoleViewer}}
	two := []User{adm("a"), adm("b"), {Username: "v", Role: RoleViewer}}
	disabledOther := []User{adm("a"), {Username: "b", Role: RoleAdmin, Disabled: true}}
	tests := []struct {
		name    string
		users   []User
		target  string
		role    Role
		disable bool
		del     bool
		want    bool
	}{
		{"tek yönetici silinir", one, "a", "", false, true, true},
		{"tek yönetici devre dışı", one, "a", "", true, false, true},
		{"tek yönetici rolü düşer", one, "a", RoleViewer, false, false, true},
		{"iki yönetici silinir", two, "a", "", false, true, false},
		{"iki yönetici devre dışı", two, "a", "", true, false, false},
		{"iki yönetici rol düşer", two, "a", RoleViewer, false, false, false},
		{"izleyici silinir", one, "v", "", false, true, false},
		{"izleyici devre dışı", one, "v", "", true, false, false},
		{"yönetici rolü aynı kalır", one, "a", RoleAdmin, false, false, false},
		{"devre dışı yönetici sayılmaz", disabledOther, "a", "", false, true, true},
		{"devre dışı yönetici silinir", disabledOther, "b", "", false, true, false},
		{"bilinmeyen hedef", one, "x", "", false, true, false},
	}
	for _, tc := range tests {
		if got := LastAdminViolation(tc.users, tc.target, tc.role, tc.disable, tc.del); got != tc.want {
			t.Errorf("%s: %v, want %v", tc.name, got, tc.want)
		}
	}
}

func TestGeneratePassword(t *testing.T) {
	seen := map[string]bool{}
	for i := 0; i < 50; i++ {
		p := GeneratePassword()
		if len(p) != 16 || strings.Trim(p, "abcdefghijklmnopqrstuvwxyzABCDEFGHIJKLMNOPQRSTUVWXYZ0123456789") != "" {
			t.Fatalf("parola: %q", p)
		}
		seen[p] = true
	}
	if len(seen) < 50 {
		t.Error("parolalar tekrar ediyor")
	}
}

func TestLogin_UnknownUserStillRateLimited(t *testing.T) {
	a, _ := newTest(t, false)
	for i := 0; i < 5; i++ {
		if _, err := a.Login(bg, "yok", "x", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
			t.Fatal(err)
		}
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("ErrRateLimited bekleniyordu: %v", err)
	}
}

func TestLogin_DisabledDuringBcryptGetsNoSession(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	a.afterVerify = func() {
		u := fs.users["admin"]
		u.Disabled = true
		fs.users["admin"] = u
		_ = a.RefreshUsers(bg)
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
	a.mu.Lock()
	n := len(a.sessions)
	a.mu.Unlock()
	if n != 0 {
		t.Errorf("oturum açılmamalı, %d", n)
	}
}

func TestLogin_PasswordResetDuringBcryptGetsNoSession(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	a.afterVerify = func() {
		u := fs.users["admin"]
		u.PasswordHash = mustHash(t, "yeni")
		fs.users["admin"] = u
		_ = a.RefreshUsers(bg)
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
}

func TestRefreshUsers_PrunesExpiredSessions(t *testing.T) {
	a, clk := newTest(t, false)
	_, _ = a.Login(bg, "admin", "dogru", "1.1.1.1")
	clk.advance(2 * time.Hour)
	_ = a.RefreshUsers(bg)
	a.mu.Lock()
	n := len(a.sessions)
	a.mu.Unlock()
	if n != 0 {
		t.Errorf("süresi dolan oturum silinmeli, kalan %d", n)
	}
}

func TestReserveAttempt(t *testing.T) {
	a, _ := newTest(t, false)
	for i := 0; i < maxFails; i++ {
		if err := a.ReserveAttempt("pw:x"); err != nil {
			t.Fatal(err)
		}
	}
	if err := a.ReserveAttempt("pw:x"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("ErrRateLimited bekleniyordu: %v", err)
	}
	a.ClearAttempts("pw:x")
	if err := a.ReserveAttempt("pw:x"); err != nil {
		t.Fatal(err)
	}
}

// Reset sürerken (depo yazıldı, önbellek henüz yenilenmedi) eski parolayla açılan oturum,
// handler sırası (yenile, sonra düşür) sonunda kullanılamaz olmalı.
func TestLogin_SessionMintedDuringResetIsDropped(t *testing.T) {
	a, clk, fs := newTestStore(t, false)
	h := a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	a.afterVerify = func() {
		clk.advance(time.Second)
		u := fs.users["admin"]
		u.PasswordHash, u.PasswordChangedAt = mustHash(t, "yeni"), clk.now()
		fs.users["admin"] = u
	}
	tok, err := a.Login(bg, "admin", "dogru", "1.1.1.1")
	if err != nil {
		t.Fatalf("önbellek eskiyken giriş geçer: %v", err)
	}
	a.afterVerify = nil
	if err := a.RefreshUsers(bg); err != nil {
		t.Fatal(err)
	}
	a.DropSessions("admin")
	if rec := serve(h, tok); rec.Code != 401 {
		t.Fatalf("reset sonrası eski parola oturumu: %d", rec.Code)
	}
}
