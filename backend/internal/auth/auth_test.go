package auth

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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

func newTest(t *testing.T, secure bool) (*Auth, *clock) {
	t.Helper()
	h, err := bcrypt.GenerateFromPassword([]byte("dogru"), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	clk := &clock{t: time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)}
	a := New(Config{User: "admin", PasswordHash: string(h), SessionTTL: time.Hour, Secure: secure}, clk.now)
	return a, clk
}

func TestLogin_Success(t *testing.T) {
	a, _ := newTest(t, false)
	tok, err := a.Login("admin", "dogru", "1.1.1.1")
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
	if _, err := a.Login("baska", "dogru", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
}

func TestLogin_WrongPassword(t *testing.T) {
	a, _ := newTest(t, false)
	if _, err := a.Login("admin", "yanlis", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
		t.Fatalf("ErrInvalid bekleniyordu: %v", err)
	}
}

func TestSession_Expires(t *testing.T) {
	a, clk := newTest(t, false)
	tok, _ := a.Login("admin", "dogru", "1.1.1.1")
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
	tok, _ := a.Login("admin", "dogru", "1.1.1.1")
	a.Logout(tok)
	if a.Valid(tok) {
		t.Error("cikis sonrasi gecersiz olmali")
	}
}

func TestRateLimit(t *testing.T) {
	a, clk := newTest(t, false)
	for i := 0; i < 5; i++ {
		if _, err := a.Login("admin", "yanlis", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("deneme %d: %v", i, err)
		}
	}
	if _, err := a.Login("admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("ErrRateLimited bekleniyordu: %v", err)
	}
	if _, err := a.Login("admin", "dogru", "2.2.2.2"); err != nil {
		t.Fatalf("farkli IP etkilenmemeli: %v", err)
	}
	clk.advance(15*time.Minute + time.Second)
	if _, err := a.Login("admin", "dogru", "1.1.1.1"); err != nil {
		t.Fatalf("pencere bitince giris basarili olmali: %v", err)
	}
}

func TestRateLimit_SuccessResetsAndPrunes(t *testing.T) {
	a, clk := newTest(t, false)
	for i := 0; i < 4; i++ {
		a.Login("admin", "yanlis", "1.1.1.1")
	}
	if _, err := a.Login("admin", "dogru", "1.1.1.1"); err != nil {
		t.Fatal(err)
	}
	// sayac sifirlandi: 4 yanlis daha engellenmemeli
	for i := 0; i < 4; i++ {
		if _, err := a.Login("admin", "yanlis", "1.1.1.1"); !errors.Is(err, ErrInvalid) {
			t.Fatalf("deneme %d: %v", i, err)
		}
	}
	a.Login("admin", "yanlis", "3.3.3.3")
	clk.advance(16 * time.Minute)
	a.Login("admin", "dogru", "9.9.9.9") // budama tetikler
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

	tok, _ := a.Login("admin", "dogru", "1.1.1.1")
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
			_, err := a.Login("admin", "yanlis", "1.1.1.1")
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
	if _, err := a.Login("admin", "dogru", "2.2.2.2"); err != nil {
		t.Errorf("farkli IP etkilenmemeli: %v", err)
	}
}

func TestUser(t *testing.T) {
	a, _ := newTest(t, false)
	if a.User() != "admin" {
		t.Fatalf("User() = %q", a.User())
	}
}
