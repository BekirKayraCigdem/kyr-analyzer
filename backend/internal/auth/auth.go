// Package auth çok kullanıcılı (yonetici/izleyici) oturum doğrulamasını ve giriş sınırlayıcısını sağlar.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"log/slog"
	"net"
	"net/http"
	"sort"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
)

// CookieName oturum çerezinin adıdır.
const CookieName = "kyr_session"

const (
	maxFails = 5
	// totpUserFails ikinci adımda bir kullanıcı için pencere içinde izin verilen deneme sayısı.
	totpUserFails = 10
	failWindow    = 15 * time.Minute
	bcryptCost    = 12
)

var (
	// ErrInvalid kullanıcı adı veya parola hatalı.
	ErrInvalid = errors.New("kullanıcı adı veya parola hatalı")
	// ErrRateLimited çok fazla başarısız deneme.
	ErrRateLimited = errors.New("çok fazla başarısız deneme")
	// ErrTOTPRequired parola doğru ama ikinci adım (TOTP) gerekiyor; Login bu durumda oturum vermez.
	ErrTOTPRequired = errors.New("totp code required")
	// ErrBadCode ikinci adım kodu ya da giriş meydan okuması geçersiz.
	ErrBadCode = errors.New("invalid or expired code")
	// ErrChallengeExpired meydan okuma yok, süresi dolmuş, tükenmiş ya da hesap durumu değişmiş; web
	// parola adımına döner. errors.Is(err, ErrBadCode) de doğrudur.
	ErrChallengeExpired error = challengeExpired{}
)

const (
	challengeTTL      = 5 * time.Minute
	challengeAttempts = 5
	pendingTTL        = 10 * time.Minute
	lastSeenEvery     = time.Minute
	maxUserAgent      = 256
)

// Config kimlik doğrulama ayarlarıdır.
type Config struct {
	SessionTTL time.Duration
	Secure     bool
	// BcryptCost yeni parola özetlerinin maliyetidir; 0 ise 12 (testler düşürür).
	BcryptCost int
	// Sessions oturumları kalıcı tutar; nil ise oturumlar yalnız bellektedir.
	Sessions SessionStore
}

type session struct {
	username string
	issued   time.Time
	exp      time.Time
	lastSeen time.Time
	ip, ua   string
}

// challenge parola doğrulandıktan sonra TOTP kodu bekleyen kısa ömürlü giriş adımıdır.
type challenge struct {
	username string
	pwHash   string // verildiği andaki parola özeti; değişirse geçersiz
	exp      time.Time
	attempts int
}

type pendingSetup struct {
	secret string
	exp    time.Time
}

type stepKey struct {
	user string
	step int64
}

// SessionInfo oturumun dışarıya açılan (tokensiz) özetidir.
type SessionInfo struct {
	ID        string
	Username  string
	CreatedAt time.Time
	LastSeen  time.Time
	IP        string
	UserAgent string
	Current   bool
}

// SessionID tokenın SHA-256 özetinin ilk 16 hex karakteridir.
func SessionID(token string) string {
	return hashToken(token)[:16]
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
	sessions map[string]session     // token özeti -> oturum
	fails    map[string][]time.Time // IP -> pencere içindeki başarısız deneme zamanları

	challenges map[string]challenge    // token -> TOTP giriş adımı
	pending    map[string]pendingSetup // kullanıcı -> henüz onaylanmamış TOTP sırrı
	usedSteps  map[stepKey]struct{}    // kabul edilmiş (kullanıcı, adım) çiftleri: tekrar kullanım engeli
	gen        uint64                  // SetUser ile artar; eski bir RefreshUsers okumasının önbelleği ezmesini önler

	unsaved  map[string]SessionRecord // depoya yazılmayı bekleyen oturum değişiklikleri
	restored bool                     // kayıtlı oturumlar yüklendi
	saveMu   sync.Mutex               // oturum yazımlarını sıralar; mu'dan önce alınır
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

		challenges: map[string]challenge{},
		pending:    map[string]pendingSetup{},
		usedSteps:  map[stepKey]struct{}{},
		unsaved:    map[string]SessionRecord{},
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
	a.mu.Lock()
	gen := a.gen
	a.mu.Unlock()
	list, err := a.store.ListUsers(ctx)
	if err != nil {
		return err
	}
	m := make(map[string]User, len(list))
	for _, u := range list {
		m[u.Username] = u
	}
	a.mu.Lock()
	if a.gen == gen { // okuma sırasında SetUser çalıştıysa okuma eskimiş olabilir: ezme
		a.users = m
	}
	now := a.now()
	for t, s := range a.sessions {
		if !now.Before(s.exp) {
			delete(a.sessions, t)
		}
	}
	a.pruneTOTP(now)
	a.mu.Unlock()
	return nil
}

// SetUser kullanıcıyı önbelleğe eşzamanlı yazar (depoya PutUser sonrası); sonraki giriş yeni durumu görür.
func (a *Auth) SetUser(u User) {
	a.mu.Lock()
	a.users[u.Username] = u
	a.gen++
	a.mu.Unlock()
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
			a.persist()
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

// LoginResult başarılı parola doğrulamasının sonucudur: Token (oturum) ya da Challenge (TOTP gerekli).
type LoginResult struct {
	Token     string
	Challenge string
}

// Login bilgileri doğrular ve yeni oturum tokenı döndürür. Kullanıcı adı küçük harfe
// çevrilir ve kırpılır; devre dışı kullanıcı ErrInvalid alır. TOTP açık kullanıcı için
// oturum vermez, ErrTOTPRequired döner (LoginWith ile meydan okuma alınır).
func (a *Auth) Login(ctx context.Context, user, pass, clientIP string) (string, error) {
	r, err := a.LoginWith(ctx, user, pass, clientIP, "")
	if err != nil {
		return "", err
	}
	if r.Challenge != "" {
		return "", ErrTOTPRequired
	}
	return r.Token, nil
}

// LoginWith Login gibidir; oturuma istemci IP'si ve user agent kaydeder, TOTP açık kullanıcıda
// Token yerine Challenge döndürür.
func (a *Auth) LoginWith(ctx context.Context, user, pass, clientIP, userAgent string) (LoginResult, error) {
	user = NormalizeName(user)
	a.mu.Lock()
	a.prune(a.now())
	if len(a.fails[clientIP]) >= maxFails {
		a.mu.Unlock()
		return LoginResult{}, ErrRateLimited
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
		return LoginResult{}, ErrInvalid
	}
	if a.afterVerify != nil {
		a.afterVerify()
	}
	// bcrypt sürerken kullanıcı devre dışı bırakıldı, silindi ya da parolası değiştirildiyse oturum açma.
	// Yeniden doğrulama ve oturum üretimi tek kritik bölümde: araya DropSessions/RefreshUsers giremez.
	token, chal, err := a.revalidateAndIssue(user, u.PasswordHash, clientIP, userAgent, false)
	if err != nil {
		return LoginResult{}, err
	}
	if chal != "" {
		// Yalnızca parola doğru: oturum yok, IP sayacı sıfırlanmaz.
		return LoginResult{Challenge: chal}, nil
	}
	a.persist()
	a.finishLogin(ctx, user)
	return LoginResult{Token: token}, nil
}

// finishLogin son giriş zamanını yazar ve önbelleği günceller.
func (a *Auth) finishLogin(ctx context.Context, user string) {
	at := a.now()
	if err := a.store.TouchLogin(ctx, user, at); err != nil {
		slog.Warn("son giriş zamanı yazılamadı", "user", user, "err", err)
		return
	}
	a.mu.Lock()
	if cu, ok := a.users[user]; ok {
		cu.LastLogin = at
		a.users[user] = cu
	}
	a.mu.Unlock()
}

// revalidateAndIssue önbellekteki kullanıcının hâlâ etkin ve aynı parola özetiyle durduğunu
// doğrular ve aynı a.mu bölümünde oturum (ya da, TOTP açıksa ve second=false ise meydan okuma) açar.
func (a *Auth) revalidateAndIssue(user, hash, clientIP, ua string, second bool) (token, chal string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", err
	}
	token = hex.EncodeToString(b)
	a.mu.Lock()
	defer a.mu.Unlock()
	cur, ok := a.users[user]
	if !ok || cur.Disabled || cur.PasswordHash != hash {
		return "", "", ErrInvalid
	}
	now := a.now()
	if cur.TOTPEnabled && !second {
		a.pruneTOTP(now)
		a.challenges[token] = challenge{username: user, pwHash: hash, exp: now.Add(challengeTTL)}
		return "", token, nil
	}
	a.put(token, newSessionRec(user, now, a.cfg.SessionTTL, clientIP, ua))
	delete(a.fails, clientIP)
	return token, "", nil
}

func newSessionRec(user string, now time.Time, ttl time.Duration, ip, ua string) session {
	if len(ua) > maxUserAgent {
		ua = ua[:maxUserAgent]
	}
	return session{username: user, issued: now, exp: now.Add(ttl), lastSeen: now, ip: ip, ua: ua}
}

// pruneTOTP süresi dolmuş meydan okuma, bekleyen kurulum ve eski adım kayıtlarını siler. mu tutulmalı.
func (a *Auth) pruneTOTP(now time.Time) {
	for t, c := range a.challenges {
		if !now.Before(c.exp) {
			delete(a.challenges, t)
		}
	}
	for u, p := range a.pending {
		if !now.Before(p.exp) {
			delete(a.pending, u)
		}
	}
	cur := now.Unix() / totpStep
	for k := range a.usedSteps {
		if k.step < cur-2 {
			delete(a.usedSteps, k)
		}
	}
}

// CompleteLogin meydan okuma + kodla girişi tamamlar ve oturum tokenı döndürür. Kod 6 haneli TOTP
// ya da kurtarma kodudur. Her deneme IP sınırına sayılır; meydan okuma 5 yanlış kodda ya da 5 dakikada
// geçersiz olur. Kurtarma kodu tüketimi depoya yazar: çağıran kullanıcı yazma kilidini tutmalıdır
// (eşzamanlı isteklerde kod yalnız bir kez geçer).
func (a *Auth) CompleteLogin(ctx context.Context, chalToken, code, clientIP, ua string) (string, error) {
	if err := a.ReserveAttempt(clientIP); err != nil {
		return "", err
	}
	a.mu.Lock()
	now := a.now()
	c, ok := a.challenges[chalToken]
	var ukey string
	if !ok || !now.Before(c.exp) || c.attempts >= challengeAttempts {
		delete(a.challenges, chalToken)
		a.mu.Unlock()
		return "", ErrChallengeExpired
	}
	// Kullanıcı başına sayaç: başka hesapların girişleri IP sayacını sıfırlasa da bu sıfırlanmaz.
	a.prune(now)
	ukey = "totp:" + c.username
	if len(a.fails[ukey]) >= totpUserFails {
		a.mu.Unlock()
		return "", ErrRateLimited
	}
	a.fails[ukey] = append(a.fails[ukey], now)
	c.attempts++
	a.challenges[chalToken] = c
	cur, found := a.users[c.username]
	if !found || cur.Disabled || !cur.TOTPEnabled || cur.PasswordHash != c.pwHash {
		delete(a.challenges, chalToken)
		a.mu.Unlock()
		return "", ErrChallengeExpired
	}
	a.mu.Unlock()

	// Güncel durumu (kurtarma kodları dahil) depodan oku; önbellek eskimiş olabilir.
	fresh, err := a.freshUser(ctx, c.username)
	if err != nil {
		return "", err
	}
	if fresh == nil || fresh.Disabled || !fresh.TOTPEnabled || fresh.PasswordHash != c.pwHash {
		a.dropChallenge(chalToken)
		return "", ErrChallengeExpired
	}
	good, remaining, recovery := a.CheckCode(*fresh, code)
	if !good {
		a.mu.Lock()
		if cc, ok := a.challenges[chalToken]; ok && cc.attempts >= challengeAttempts {
			delete(a.challenges, chalToken)
		}
		a.mu.Unlock()
		return "", ErrBadCode
	}
	if recovery {
		fresh.TOTPRecovery = remaining
		if err := a.store.PutUser(ctx, *fresh); err != nil {
			return "", err
		}
		a.mu.Lock()
		if cu, ok := a.users[c.username]; ok {
			cu.TOTPRecovery = remaining
			a.users[c.username] = cu
		}
		a.mu.Unlock()
	}
	a.dropChallenge(chalToken)
	token, _, err := a.revalidateAndIssue(c.username, c.pwHash, clientIP, ua, true)
	if err != nil {
		return "", ErrBadCode
	}
	a.ClearAttempts(ukey)
	a.persist()
	a.finishLogin(ctx, c.username)
	return token, nil
}

func (a *Auth) dropChallenge(t string) {
	a.mu.Lock()
	delete(a.challenges, t)
	a.mu.Unlock()
}

func (a *Auth) freshUser(ctx context.Context, name string) (*User, error) {
	list, err := a.store.ListUsers(ctx)
	if err != nil {
		return nil, err
	}
	for i := range list {
		if list[i].Username == name {
			return &list[i], nil
		}
	}
	return nil, nil
}

// CheckCode kodu kullanıcının TOTP sırrına ya da kurtarma kodlarına karşı doğrular. Kabul edilen
// TOTP adımı kullanıcı için işaretlenir (tekrar kullanılamaz). Kurtarma kodu eşleşirse recovery=true
// ve kalan özetler döner; kalıcı yazım çağırana aittir (kilit altında yapmalıdır).
func (a *Auth) CheckCode(u User, code string) (ok bool, remaining []string, recovery bool) {
	c := strings.ReplaceAll(strings.TrimSpace(code), " ", "")
	if isTOTPShape(c) {
		return a.useStep(u.Username, u.TOTPSecret, c), nil, false
	}
	n := normalizeRecovery(code)
	if len(n) != recoveryLen {
		return false, nil, false
	}
	h := hashRecovery(n)
	idx := -1
	for i, s := range u.TOTPRecovery {
		if subtle.ConstantTimeCompare([]byte(s), []byte(h)) == 1 && idx < 0 {
			idx = i
		}
	}
	if idx < 0 {
		return false, nil, false
	}
	rest := make([]string, 0, len(u.TOTPRecovery)-1)
	rest = append(rest, u.TOTPRecovery[:idx]...)
	rest = append(rest, u.TOTPRecovery[idx+1:]...)
	return true, rest, true
}

// useStep kodu doğrular ve adımı atomik olarak tüketir.
func (a *Auth) useStep(user, secret, code string) bool {
	if secret == "" {
		return false
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	now := a.now()
	step, ok := totpMatchStep(secret, code, now.Unix())
	if !ok {
		return false
	}
	k := stepKey{user, step}
	if _, used := a.usedSteps[k]; used {
		return false
	}
	a.pruneTOTP(now)
	a.usedSteps[k] = struct{}{}
	return true
}

// BeginTOTPSetup kullanıcı için yeni bekleyen sır üretir (10 dk geçerli, öncekinin yerine geçer).
func (a *Auth) BeginTOTPSetup(username string) (secret, otpURL string, err error) {
	secret, err = GenerateTOTPSecret()
	if err != nil {
		return "", "", err
	}
	a.mu.Lock()
	a.pending[username] = pendingSetup{secret: secret, exp: a.now().Add(pendingTTL)}
	a.mu.Unlock()
	return secret, TOTPURL(username, secret), nil
}

// PendingTOTPSecret kullanıcının süresi dolmamış bekleyen sırrını döndürür.
func (a *Auth) PendingTOTPSecret(username string) (string, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	p, ok := a.pending[username]
	if !ok || !a.now().Before(p.exp) {
		delete(a.pending, username)
		return "", false
	}
	return p.secret, true
}

// ClearPendingTOTP bekleyen kurulumu siler.
func (a *Auth) ClearPendingTOTP(username string) {
	a.mu.Lock()
	delete(a.pending, username)
	a.mu.Unlock()
}

// ListSessions süresi dolmamış oturumları, en son açılan başta olacak biçimde döndürür.
// all=false ise yalnız username'in oturumları; currentToken'a karşılık gelen Current=true olur.
func (a *Auth) ListSessions(username string, all bool, currentToken string) []SessionInfo {
	a.mu.Lock()
	defer a.mu.Unlock()
	now, cur := a.now(), hashToken(currentToken)
	out := []SessionInfo{}
	for h, s := range a.sessions {
		if !now.Before(s.exp) || (!all && s.username != username) {
			continue
		}
		out = append(out, SessionInfo{ID: h[:16], Username: s.username, CreatedAt: s.issued, LastSeen: s.lastSeen,
			IP: s.ip, UserAgent: s.ua, Current: h == cur})
	}
	sort.Slice(out, func(i, j int) bool {
		if !out[i].CreatedAt.Equal(out[j].CreatedAt) {
			return out[i].CreatedAt.After(out[j].CreatedAt)
		}
		return out[i].ID < out[j].ID
	})
	return out
}

// RevokeSession public id'li oturumu siler; owner boş değilse yalnız o kullanıcının oturumu silinir.
// Bulunamazsa false.
func (a *Auth) RevokeSession(id, owner string) bool {
	defer a.persist() // kilit bırakıldıktan sonra çalışır
	a.mu.Lock()
	defer a.mu.Unlock()
	for h, s := range a.sessions {
		if h[:16] == id && (owner == "" || s.username == owner) {
			a.drop(h)
			return true
		}
	}
	return false
}

// DropOtherSessions keepToken dışındaki tüm oturumları siler.
func (a *Auth) DropOtherSessions(username, keepToken string) {
	defer a.persist()
	a.mu.Lock()
	defer a.mu.Unlock()
	keep := hashToken(keepToken)
	for h, s := range a.sessions {
		if s.username == username && h != keep {
			a.drop(h)
		}
	}
}

// NewSession kullanıcı için parolasız yeni oturum açar (parola değişiminden sonra çerez yenilemek için).
func (a *Auth) NewSession(username string) (string, error) { return a.newSession(username, "", "") }

// NewSessionFrom NewSession gibidir; istemci IP'si ve user agent'ı kaydeder.
func (a *Auth) NewSessionFrom(username, ip, ua string) (string, error) {
	return a.newSession(username, ip, ua)
}

func (a *Auth) newSession(username, ip, ua string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	token := hex.EncodeToString(b)
	a.mu.Lock()
	a.put(token, newSessionRec(username, a.now(), a.cfg.SessionTTL, ip, ua))
	a.mu.Unlock()
	a.persist()
	return token, nil
}

// DropSessions kullanıcının tüm oturumlarını siler.
func (a *Auth) DropSessions(username string) {
	defer a.persist()
	a.mu.Lock()
	defer a.mu.Unlock()
	for h, s := range a.sessions {
		if s.username == username {
			a.drop(h)
		}
	}
	for t, c := range a.challenges {
		if c.username == username {
			delete(a.challenges, t)
		}
	}
	delete(a.pending, username)
}

// Logout oturumu siler.
func (a *Auth) Logout(token string) {
	defer a.persist()
	a.mu.Lock()
	defer a.mu.Unlock()
	a.drop(hashToken(token))
}

// lookup token'ı doğrular: oturum var ve süresi dolmamış, kullanıcı önbellekte ve
// etkin, oturum parola değişiminden sonra açılmış. Geçersiz oturumu siler.
func (a *Auth) lookup(token string) (User, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	h := hashToken(token)
	s, ok := a.sessions[h]
	if !ok {
		return User{}, false
	}
	u, found := a.users[s.username]
	if !a.now().Before(s.exp) || !found || u.Disabled || s.issued.Before(u.PasswordChangedAt) {
		a.drop(h)
		return User{}, false
	}
	if now := a.now(); now.Sub(s.lastSeen) >= lastSeenEvery {
		s.lastSeen = now
		a.sessions[h] = s
	}
	return u, true
}

// Known etkin ya da devre dışı böyle bir kullanıcı var mı.
func (a *Auth) Known(name string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	_, ok := a.users[name]
	return ok
}

// SessionUser geçerli oturumun kullanıcı adıdır; oturum yoksa "".
func (a *Auth) SessionUser(token string) string {
	u, _ := a.lookup(token)
	return u.Username
}

// ChallengeUser ikinci adımı bekleyen girişin kullanıcı adıdır; yoksa "".
func (a *Auth) ChallengeUser(token string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.challenges[token].username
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
		if a.restoring() {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = w.Write([]byte(`{"error":"Panel açılıyor"}`))
			return
		}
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

type challengeExpired struct{}

func (challengeExpired) Error() string        { return "login expired, sign in again" }
func (challengeExpired) Is(target error) bool { return target == ErrBadCode }
