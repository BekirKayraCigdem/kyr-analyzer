// Package auth çok kullanıcılı (yonetici/izleyici) oturum doğrulamasını ve giriş sınırlayıcısını sağlar.
package auth

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"log/slog"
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
	SessionTTL time.Duration
	Secure     bool
	// BcryptCost yeni parola özetlerinin maliyetidir; 0 ise 12 (testler düşürür).
	BcryptCost int
}

type session struct {
	username string
	issued   time.Time
	exp      time.Time
}

// Auth eşzamanlı kullanım için güvenlidir.
type Auth struct {
	cfg         Config
	now         func() time.Time
	store       UserStore
	afterVerify func() // test kancası: bcrypt ile yeniden doğrulama arasında çağrılır
	dummy       []byte // bilinmeyen kullanıcıda da bcrypt maliyetini ödemek için sahte hash

	mu       sync.Mutex
	users    map[string]User
	sessions map[string]session     // token -> oturum
	fails    map[string][]time.Time // IP -> pencere içindeki başarısız deneme zamanları
}

type ctxKey struct{}

// FromContext Middleware'in bağlama koyduğu kullanıcıyı döndürür.
func FromContext(ctx context.Context) (User, bool) {
	u, ok := ctx.Value(ctxKey{}).(User)
	return u, ok
}

// New Auth üretir; now test için saat enjeksiyonudur.
func New(cfg Config, users UserStore, now func() time.Time) *Auth {
	if cfg.BcryptCost == 0 {
		cfg.BcryptCost = bcryptCost
	}
	dummy, _ := bcrypt.GenerateFromPassword([]byte("kyr-dummy"), cfg.BcryptCost)
	return &Auth{
		dummy:    dummy,
		cfg:      cfg,
		now:      now,
		store:    users,
		users:    map[string]User{},
		sessions: map[string]session{},
		fails:    map[string][]time.Time{},
	}
}

// NormalizeName kullanıcı adını küçük harfe çevirir ve kırpar.
func NormalizeName(s string) string { return strings.ToLower(strings.TrimSpace(s)) }

// Hash parolayı yapılandırılmış maliyetle özetler.
func (a *Auth) Hash(pw string) (string, error) {
	h, err := bcrypt.GenerateFromPassword([]byte(pw), a.cfg.BcryptCost)
	return string(h), err
}

// RefreshUsers kullanıcı önbelleğini depodan yeniler.
func (a *Auth) RefreshUsers(ctx context.Context) error {
	list, err := a.store.ListUsers(ctx)
	if err != nil {
		return err
	}
	m := make(map[string]User, len(list))
	for _, u := range list {
		m[u.Username] = u
	}
	a.mu.Lock()
	a.users = m
	now := a.now()
	for t, s := range a.sessions {
		if !now.Before(s.exp) {
			delete(a.sessions, t)
		}
	}
	a.mu.Unlock()
	return nil
}

// Run önbelleği 30 sn'de bir yeniler; ctx bitince döner.
func (a *Auth) Run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := a.RefreshUsers(ctx); err != nil {
				slog.Warn("kullanıcı önbelleği yenilenemedi", "err", err)
			}
		}
	}
}

// EnsureBootstrap kullanıcı yoksa verilen bilgilerle bir yönetici oluşturur.
func (a *Auth) EnsureBootstrap(ctx context.Context, username, passwordHash string) (bool, error) {
	list, err := a.store.ListUsers(ctx)
	if err != nil {
		return false, err
	}
	if len(list) > 0 {
		return false, nil
	}
	now := a.now()
	err = a.store.PutUser(ctx, User{
		Username: NormalizeName(username), PasswordHash: passwordHash, Role: RoleAdmin,
		CreatedAt: now, PasswordChangedAt: now,
	})
	return err == nil, err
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

// Login bilgileri doğrular ve yeni oturum tokenı döndürür. Kullanıcı adı küçük harfe
// çevrilir ve kırpılır; devre dışı kullanıcı ErrInvalid alır.
func (a *Auth) Login(ctx context.Context, user, pass, clientIP string) (string, error) {
	user = NormalizeName(user)
	a.mu.Lock()
	a.prune(a.now())
	if len(a.fails[clientIP]) >= maxFails {
		a.mu.Unlock()
		return "", ErrRateLimited
	}
	// Denemeyi bcrypt'ten önce kilit altında rezerve et; paralel istekler sınırı aşamasın.
	a.fails[clientIP] = append(a.fails[clientIP], a.now())
	u, found := a.users[user]
	userOK := found && !u.Disabled
	hash := []byte(u.PasswordHash)
	if !userOK {
		hash = a.dummy
	}
	a.mu.Unlock()

	passOK := bcrypt.CompareHashAndPassword(hash, []byte(pass)) == nil
	if !userOK || !passOK {
		return "", ErrInvalid
	}
	if a.afterVerify != nil {
		a.afterVerify()
	}
	// bcrypt sürerken kullanıcı devre dışı bırakıldı, silindi ya da parolası değiştirildiyse oturum açma.
	// Yeniden doğrulama ve oturum üretimi tek kritik bölümde: araya DropSessions/RefreshUsers giremez.
	token, err := a.revalidateAndIssue(user, u.PasswordHash, clientIP)
	if err != nil {
		return "", err
	}
	at := a.now()
	if err := a.store.TouchLogin(ctx, user, at); err != nil {
		slog.Warn("son giriş zamanı yazılamadı", "user", user, "err", err)
	} else {
		a.mu.Lock()
		if cu, ok := a.users[user]; ok {
			cu.LastLogin = at
			a.users[user] = cu
		}
		a.mu.Unlock()
	}
	return token, nil
}

// revalidateAndIssue önbellekteki kullanıcının hâlâ etkin ve aynı parola özetiyle durduğunu
// doğrular ve aynı a.mu bölümünde oturum açar.
func (a *Auth) revalidateAndIssue(user, hash, clientIP string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, ok := a.users[user]
	if !ok || cur.Disabled || cur.PasswordHash != hash {
		return "", ErrInvalid
	}
	now := a.now()
	a.sessions[token] = session{username: user, issued: now, exp: now.Add(a.cfg.SessionTTL)}
	delete(a.fails, clientIP)
	return token, nil
}

// NewSession kullanıcı için parolasız yeni oturum açar (parola değişiminden sonra çerez yenilemek için).
func (a *Auth) NewSession(username string) (string, error) { return a.newSession(username) }

func (a *Auth) newSession(username string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	now := a.now()
	a.mu.Lock()
	a.sessions[token] = session{username: username, issued: now, exp: now.Add(a.cfg.SessionTTL)}
	a.mu.Unlock()
	return token, nil
}

// DropSessions kullanıcının tüm oturumlarını siler.
func (a *Auth) DropSessions(username string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	for t, s := range a.sessions {
		if s.username == username {
			delete(a.sessions, t)
		}
	}
}

// Logout oturumu siler.
func (a *Auth) Logout(token string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	delete(a.sessions, token)
}

// lookup token'ı doğrular: oturum var ve süresi dolmamış, kullanıcı önbellekte ve
// etkin, oturum parola değişiminden sonra açılmış. Geçersiz oturumu siler.
func (a *Auth) lookup(token string) (User, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	s, ok := a.sessions[token]
	if !ok {
		return User{}, false
	}
	u, found := a.users[s.username]
	if !a.now().Before(s.exp) || !found || u.Disabled || s.issued.Before(u.PasswordChangedAt) {
		delete(a.sessions, token)
		return User{}, false
	}
	return u, true
}

// Valid token geçerliyse true döner.
func (a *Auth) Valid(token string) bool {
	_, ok := a.lookup(token)
	return ok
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

// Middleware geçerli oturum yoksa 401 JSON döndürür; varsa kullanıcıyı bağlama koyar.
func (a *Auth) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if c, err := r.Cookie(CookieName); err == nil {
			if u, ok := a.lookup(c.Value); ok {
				next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
				return
			}
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusUnauthorized)
		_, _ = w.Write([]byte(`{"error":"oturum gerekli"}`))
	})
}

// RequireAdmin Middleware'e ek olarak yönetici rolü ister; aksi halde 403 döndürür.
func (a *Auth) RequireAdmin(next http.Handler) http.Handler {
	return a.Middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if u, _ := FromContext(r.Context()); u.Role != RoleAdmin {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusForbidden)
			_, _ = w.Write([]byte(`{"error":"bu işlem için yönetici yetkisi gerekir"}`))
			return
		}
		next.ServeHTTP(w, r)
	}))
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

// CheckPassword parolanın bcrypt özetiyle eşleşip eşleşmediğini söyler.
func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

// ReserveAttempt anahtar için (ör. "pw:kullanıcı") bir deneme hakkı ayırır; sınır aşıldıysa
// ErrRateLimited döner. Başarılı işlemden sonra ClearAttempts çağrılmalıdır.
func (a *Auth) ReserveAttempt(key string) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.prune(a.now())
	if len(a.fails[key]) >= maxFails {
		return ErrRateLimited
	}
	a.fails[key] = append(a.fails[key], a.now())
	return nil
}

// ClearAttempts anahtarın deneme sayacını sıfırlar.
func (a *Auth) ClearAttempts(key string) {
	a.mu.Lock()
	delete(a.fails, key)
	a.mu.Unlock()
}
