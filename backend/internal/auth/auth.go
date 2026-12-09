// Package auth tek yönetici kullanıcılı oturum doğrulamasını ve giriş sınırlayıcısını sağlar.
package auth

import (
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// CookieName oturum çerezinin adıdır.
const CookieName = "kyr_session"

const (
	maxFails   = 5
	failWindow = 15 * time.Minute
	bcryptCost = 12
)

var (
	// ErrInvalid kullanıcı adı veya parola hatalı.
	ErrInvalid = errors.New("kullanıcı adı veya parola hatalı")
	// ErrRateLimited çok fazla başarısız deneme.
	ErrRateLimited = errors.New("çok fazla başarısız deneme")
)

// Config kimlik doğrulama ayarlarıdır.
type Config struct {
	User         string
	PasswordHash string
	SessionTTL   time.Duration
	Secure       bool
}

// Auth eşzamanlı kullanım için güvenlidir.
type Auth struct {
	cfg       Config
	now       func() time.Time
	dummyHash []byte

	mu       sync.Mutex
	sessions map[string]time.Time   // token -> bitiş
	fails    map[string][]time.Time // IP -> pencere içindeki başarısız deneme zamanları
}

// New Auth üretir; now test için saat enjeksiyonudur.
func New(cfg Config, now func() time.Time) *Auth {
	// Bilinmeyen kullanıcıda da bcrypt maliyetini ödemek için sahte hash.
	cost := bcryptCost
	if c, err := bcrypt.Cost([]byte(cfg.PasswordHash)); err == nil {
		cost = c
	}
	dummy, _ := bcrypt.GenerateFromPassword([]byte("kyr-dummy"), cost)
	return &Auth{
		cfg:       cfg,
		now:       now,
		dummyHash: dummy,
		sessions:  map[string]time.Time{},
		fails:     map[string][]time.Time{},
	}
}

// HashPassword parolayı bcrypt (cost 12) ile özetler.
func HashPassword(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), bcryptCost)
	return string(h), err
}

// prune penceresi dolmuş başarısızlık kayıtlarını siler. mu tutulmalı.
func (a *Auth) prune(now time.Time) {
	cutoff := now.Add(-failWindow)
	for ip, ts := range a.fails {
		i := 0
		for i < len(ts) && !ts[i].After(cutoff) {
			i++
		}
		if i == len(ts) {
			delete(a.fails, ip)
		} else if i > 0 {
			a.fails[ip] = ts[i:]
		}
	}
}

// Login bilgileri doğrular ve yeni oturum tokenı döndürür.
func (a *Auth) Login(user, pass, clientIP string) (string, error) {
	a.mu.Lock()
	a.prune(a.now())
	if len(a.fails[clientIP]) >= maxFails {
		a.mu.Unlock()
		return "", ErrRateLimited
	}
	// Denemeyi bcrypt'ten önce kilit altında rezerve et; paralel istekler sınırı aşamasın.
	a.fails[clientIP] = append(a.fails[clientIP], a.now())
	a.mu.Unlock()

	userOK := subtle.ConstantTimeCompare([]byte(user), []byte(a.cfg.User)) == 1
	hash := []byte(a.cfg.PasswordHash)
	if !userOK {
		hash = a.dummyHash
	}
	passOK := bcrypt.CompareHashAndPassword(hash, []byte(pass)) == nil

	a.mu.Lock()
	defer a.mu.Unlock()
	if !userOK || !passOK {
		return "", ErrInvalid
	}
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	delete(a.fails, clientIP)
	token := hex.EncodeToString(b)
	a.sessions[token] = a.now().Add(a.cfg.SessionTTL)
	return token, nil
}

// Logout oturumu siler.
func (a *Auth) Logout(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, token)
}

// Valid token geçerli ve süresi dolmamışsa true döner; süresi dolanı siler.
func (a *Auth) Valid(token string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.sessions[token]
	if !ok {
		return false
	}
	if !a.now().Before(exp) {
		delete(a.sessions, token)
		return false
	}
	return true
}

func (a *Auth) cookie(value string, maxAge int) *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		Secure:   a.cfg.Secure,
		SameSite: http.SameSiteStrictMode,
	}
}

// SetCookie oturum çerezini yazar.
func (a *Auth) SetCookie(w http.ResponseWriter, token string) {
	http.SetCookie(w, a.cookie(token, int(a.cfg.SessionTTL/time.Second)))
}

// ClearCookie oturum çerezini siler.
func (a *Auth) ClearCookie(w http.ResponseWriter) {
	http.SetCookie(w, a.cookie("", -1))
}

// Middleware geçerli oturum yoksa 401 JSON döndürür.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(CookieName); err == nil && a.Valid(c.Value) {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"oturum gerekli"}`))
	})
}

// ClientIP X-Forwarded-For'un en sağdaki değerini (ters vekilin eklediği), yoksa RemoteAddr host kısmını döndürür.
func ClientIP(r *http.Request) string {
	if xff := r.Header.Get("X-Forwarded-For"); xff != "" {
		parts := strings.Split(xff, ",")
		if ip := strings.TrimSpace(parts[len(parts)-1]); ip != "" {
			return ip
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// User tek yönetici kullanıcının adını döndürür.
func (a *Auth) User() string { return a.cfg.User }
