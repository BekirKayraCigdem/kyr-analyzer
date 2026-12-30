package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kyr-analyzer/backend/internal/auth"
)

const loginTOTPTimeout = 5 * time.Second

const tooManyMsg = "too many failed attempts, try again later"

func cookieToken(r *http.Request) string {
	if c, err := r.Cookie(auth.CookieName); err == nil {
		return c.Value
	}
	return ""
}

// loginTOTP girişin ikinci adımıdır: meydan okuma + TOTP/kurtarma kodu -> oturum çerezi.
func (s *server) loginTOTP(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Challenge string `json:"challenge"`
		Code      string `json:"code"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	// Kurtarma kodu tüketimi oku-değiştir-yaz: kullanıcı kilidi altında sıralanır.
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	// Global kullanıcı kilidi tutulurken ClickHouse'u beklememek için kısa zaman aşımı.
	ctx, cancel := context.WithTimeout(r.Context(), loginTOTPTimeout)
	defer cancel()
	n := note(r)
	n.user = s.Auth.ChallengeUser(body.Challenge)
	n.set("method", "2fa")
	token, err := s.Auth.CompleteLogin(ctx, body.Challenge, body.Code, auth.ClientIP(r), r.UserAgent())
	switch {
	case errors.Is(err, auth.ErrChallengeExpired):
		n.skip = true // süresi dolan adım bir deneme değildir
		writeError(w, http.StatusUnauthorized, auth.ErrChallengeExpired.Error())
	case errors.Is(err, auth.ErrBadCode):
		writeError(w, http.StatusUnauthorized, auth.ErrBadCode.Error())
	case errors.Is(err, auth.ErrRateLimited):
		writeError(w, http.StatusTooManyRequests, tooManyMsg)
	case err != nil:
		s.fail(w, r, err)
	default:
		s.Auth.SetCookie(w, token)
		w.WriteHeader(http.StatusNoContent)
	}
}

func (s *server) totpSetup(w http.ResponseWriter, r *http.Request) {
	cur, _ := auth.FromContext(r.Context())
	if cur.TOTPEnabled {
		writeError(w, http.StatusConflict, "2FA is already enabled")
		return
	}
	secret, u, err := s.Auth.BeginTOTPSetup(cur.Username)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]string{"secret": secret, "otpauth_url": u}})
}

type totpBody struct {
	Password string `json:"password"`
	Code     string `json:"code"`
}

// reauth parolayı doğrular (sayaç "pw:<kullanıcı>"); başarısızsa yanıtı yazar. Sayaç, işlemin
// tamamı başarılı olunca clear ile sıfırlanır; yanlış kod da aynı sayaca yazılır.
func (s *server) reauth(w http.ResponseWriter, cur auth.User, password string) (clear func(), ok bool) {
	key := "pw:" + cur.Username
	if err := s.Auth.ReserveAttempt(key); err != nil {
		writeError(w, http.StatusTooManyRequests, tooManyMsg)
		return nil, false
	}
	if !auth.CheckPassword(cur.PasswordHash, password) {
		writeError(w, http.StatusBadRequest, "current password is incorrect")
		return nil, false
	}
	return func() { s.Auth.ClearAttempts(key) }, true
}

// totpFinish kullanıcıyı yazar, önbelleği yeniler, diğer oturumları düşürür (dropOthers ise).
func (s *server) totpWrite(w http.ResponseWriter, r *http.Request, u auth.User, dropOthers bool) bool {
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Users.PutUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return false
	}
	s.Auth.SetUser(u) // önbellek hemen yeni durumu görsün (parola-only giriş penceresi kalmasın)
	err := s.refresh(r)
	if dropOthers {
		s.Auth.DropOtherSessions(u.Username, cookieToken(r))
	}
	if err != nil {
		s.fail(w, r, err)
		return false
	}
	return true
}

func (s *server) totpEnable(w http.ResponseWriter, r *http.Request) {
	var body totpBody
	if !decodeJSON(w, r, &body) {
		return
	}
	cur, _ := auth.FromContext(r.Context())
	clear, ok := s.reauth(w, cur, body.Password)
	if !ok {
		return
	}
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	u, _, ok := s.findUser(w, r, cur.Username)
	if !ok {
		return
	}
	if u.PasswordHash != cur.PasswordHash {
		writeError(w, http.StatusBadRequest, "current password is incorrect")
		return
	}
	if u.TOTPEnabled {
		writeError(w, http.StatusConflict, "2FA is already enabled")
		return
	}
	secret, have := s.Auth.PendingTOTPSecret(cur.Username)
	if !have {
		writeError(w, http.StatusBadRequest, "no pending 2FA setup; start setup again")
		return
	}
	if good, _, _ := s.Auth.CheckCode(auth.User{Username: u.Username, TOTPSecret: secret}, body.Code); !good {
		writeError(w, http.StatusBadRequest, "invalid code")
		return
	}
	codes, hashes, err := auth.GenerateRecoveryCodes()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u.TOTPSecret, u.TOTPEnabled, u.TOTPRecovery = secret, true, hashes
	if !s.totpWrite(w, r, u, true) {
		return
	}
	s.Auth.ClearPendingTOTP(u.Username)
	clear()
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"recovery_codes": codes}})
}

// secondFactor parola + (TOTP ya da kurtarma) kodunu doğrular; 2FA kapalıysa 409 yazar.
// Kullanıcı kilidi tutulurken çağrılır; fresh güncel kayıttır.
func (s *server) secondFactor(w http.ResponseWriter, r *http.Request) (u auth.User, clear func(), ok bool) {
	var body totpBody
	if !decodeJSON(w, r, &body) {
		return
	}
	cur, _ := auth.FromContext(r.Context())
	clear, ok = s.reauth(w, cur, body.Password)
	if !ok {
		return
	}
	s.usersMu.Lock() // çağıran Unlock eder
	u, _, ok = s.findUser(w, r, cur.Username)
	if !ok {
		s.usersMu.Unlock()
		return auth.User{}, nil, false
	}
	switch {
	case u.PasswordHash != cur.PasswordHash:
		writeError(w, http.StatusBadRequest, "current password is incorrect")
	case !u.TOTPEnabled:
		writeError(w, http.StatusConflict, "2FA is not enabled")
	default:
		if good, _, _ := s.Auth.CheckCode(u, body.Code); good {
			return u, clear, true
		}
		writeError(w, http.StatusBadRequest, "invalid code")
	}
	s.usersMu.Unlock()
	return auth.User{}, nil, false
}

func (s *server) totpDisable(w http.ResponseWriter, r *http.Request) {
	u, clear, ok := s.secondFactor(w, r)
	if !ok {
		return
	}
	defer s.usersMu.Unlock()
	u.TOTPSecret, u.TOTPEnabled, u.TOTPRecovery = "", false, nil
	if !s.totpWrite(w, r, u, true) {
		return
	}
	s.Auth.ClearPendingTOTP(u.Username)
	clear()
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) totpRecovery(w http.ResponseWriter, r *http.Request) {
	u, clear, ok := s.secondFactor(w, r)
	if !ok {
		return
	}
	defer s.usersMu.Unlock()
	codes, hashes, err := auth.GenerateRecoveryCodes()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u.TOTPRecovery = hashes
	if !s.totpWrite(w, r, u, false) {
		return
	}
	clear()
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"recovery_codes": codes}})
}

// usersResetTOTP yönetici bir kullanıcının 2FA'sını temizler ve o kullanıcının oturumlarını düşürür.
func (s *server) usersResetTOTP(w http.ResponseWriter, r *http.Request) {
	name := auth.NormalizeName(r.PathValue("name"))
	cur, _ := auth.FromContext(r.Context())
	if name == cur.Username {
		writeError(w, http.StatusBadRequest, "use disable to turn off your own 2FA")
		return
	}
	s.usersMu.Lock()
	defer s.usersMu.Unlock()
	u, _, ok := s.findUser(w, r, name)
	if !ok {
		return
	}
	u.TOTPSecret, u.TOTPEnabled, u.TOTPRecovery = "", false, nil
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Users.PutUser(ctx, u); err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.refreshAndDrop(r, name); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

type sessionJSON struct {
	ID        string `json:"id"`
	CreatedAt int64  `json:"created_at"`
	LastSeen  int64  `json:"last_seen"`
	IP        string `json:"ip"`
	UserAgent string `json:"user_agent"`
	Current   bool   `json:"current"`
}

type adminSessionJSON struct {
	Username string `json:"username"`
	sessionJSON
}

func toSession(i auth.SessionInfo) sessionJSON {
	return sessionJSON{i.ID, ms(i.CreatedAt), ms(i.LastSeen), i.IP, i.UserAgent, i.Current}
}

func (s *server) sessionsMine(w http.ResponseWriter, r *http.Request) {
	cur, _ := auth.FromContext(r.Context())
	list := s.Auth.ListSessions(cur.Username, false, cookieToken(r))
	out := make([]sessionJSON, 0, len(list))
	for _, i := range list {
		out = append(out, toSession(i))
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

func (s *server) sessionsAll(w http.ResponseWriter, r *http.Request) {
	list := s.Auth.ListSessions("", true, cookieToken(r))
	out := make([]adminSessionJSON, 0, len(list))
	for _, i := range list {
		out = append(out, adminSessionJSON{i.Username, toSession(i)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}

// revoke owner boşsa her oturumu siler; silinen oturum çağıranınki ise çerezi temizler.
func (s *server) revoke(w http.ResponseWriter, r *http.Request, owner string) {
	id := r.PathValue("id")
	tok := cookieToken(r)
	n := note(r)
	n.target = ""
	for _, x := range s.Auth.ListSessions(owner, owner == "", tok) {
		if x.ID == id {
			n.target = x.Username
			n.set("ip", x.IP)
		}
	}
	if !s.Auth.RevokeSession(id, owner) {
		writeError(w, http.StatusNotFound, "session not found")
		return
	}
	if tok != "" && auth.SessionID(tok) == id {
		s.Auth.ClearCookie(w)
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) sessionRevokeMine(w http.ResponseWriter, r *http.Request) {
	cur, _ := auth.FromContext(r.Context())
	s.revoke(w, r, cur.Username)
}

func (s *server) sessionRevokeAny(w http.ResponseWriter, r *http.Request) { s.revoke(w, r, "") }

func (s *server) sessionsRevokeOthers(w http.ResponseWriter, r *http.Request) {
	cur, _ := auth.FromContext(r.Context())
	s.Auth.DropOtherSessions(cur.Username, cookieToken(r))
	w.WriteHeader(http.StatusNoContent)
}
