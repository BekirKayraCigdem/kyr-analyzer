package auth

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

type memSessions struct {
	m   map[string]SessionRecord
	err error
}

func (s *memSessions) LoadSessions(_ context.Context, now time.Time) (out []SessionRecord, err error) {
	for _, r := range s.m {
		if !r.Dropped && r.Expires.After(now) {
			out = append(out, r)
		}
	}
	return out, s.err
}

func (s *memSessions) PutSessions(_ context.Context, list []SessionRecord) error {
	if s.err != nil {
		return s.err
	}
	for _, r := range list {
		if !s.m[r.Hash].Dropped {
			s.m[r.Hash] = r
		}
	}
	return nil
}

func TestSessions_SurviveRestart(t *testing.T) {
	_, clk, users := newTestStore(t, false)
	st := &memSessions{m: map[string]SessionRecord{}}
	start := func() *Auth {
		a := New(Config{SessionTTL: time.Hour, BcryptCost: bcrypt.MinCost, Sessions: st}, users, clk.now)
		if err := a.RefreshUsers(bg); err != nil {
			t.Fatal(err)
		}
		return a
	}
	restored := func() *Auth {
		a := start()
		if err := a.Restore(bg); err != nil {
			t.Fatal(err)
		}
		return a
	}
	login := func(a *Auth) string {
		r, err := a.LoginWith(bg, "admin", "dogru", "1.1.1.1", "Firefox")
		if err != nil {
			t.Fatal(err)
		}
		return r.Token
	}
	a := restored()
	keep, out, revoked := login(a), login(a), login(a)
	for h := range st.m {
		if strings.Contains(h, keep) || h == keep {
			t.Fatal("token açık yazılmış")
		}
	}
	a.Logout(out)
	a.RevokeSession(SessionID(revoked), "")

	// Yüklenmeden önce 401 değil 503: açık sayfa giriş ekranına düşmez.
	b := start()
	status := func(tok string) int {
		r := httptest.NewRequest("GET", "/", nil)
		r.AddCookie(&http.Cookie{Name: CookieName, Value: tok})
		w := httptest.NewRecorder()
		b.Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {})).ServeHTTP(w, r)
		return w.Code
	}
	if c := status(keep); c != http.StatusServiceUnavailable {
		t.Errorf("yüklenmeden = %d", c)
	}
	if err := b.Restore(bg); err != nil {
		t.Fatal(err)
	}
	for tok, want := range map[string]int{keep: 200, out: 401, revoked: 401, "uydurma": 401} {
		if c := status(tok); c != want {
			t.Errorf("yüklendikten sonra = %d, beklenen %d", c, want)
		}
	}
	if l := b.ListSessions("admin", false, keep); len(l) != 1 || !l[0].Current || l[0].UserAgent != "Firefox" || l[0].IP != "1.1.1.1" {
		t.Errorf("liste = %+v", l)
	}

	// Depo yanıt vermezse çıkış yine geçerlidir ve sonra yazılır.
	st.err = errors.New("kapalı")
	b.Logout(keep)
	if b.Valid(keep) {
		t.Error("çıkış bellekte geçerli olmalı")
	}
	st.err = nil
	b.persist()
	if restored().Valid(keep) {
		t.Error("kapatılan oturum geri açıldı")
	}

	// API kapalıyken parolası değişen kullanıcının ve süresi dolanın oturumu geçmez.
	c := restored()
	old := login(c)
	clk.advance(time.Minute)
	u := users.users["admin"]
	u.PasswordChangedAt = clk.now()
	users.users["admin"] = u
	if restored().Valid(old) {
		t.Error("parola değişiminden önceki oturum geçti")
	}
	late := login(restored())
	clk.advance(2 * time.Hour)
	if restored().Valid(late) {
		t.Error("süresi dolan oturum geçti")
	}
}
