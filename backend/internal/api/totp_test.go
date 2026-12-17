package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/auth"
)

func cookieOf(w *httptest.ResponseRecorder) *http.Cookie {
	for _, c := range w.Result().Cookies() {
		if c.Name == auth.CookieName && c.MaxAge >= 0 && c.Value != "" {
			return c
		}
	}
	return nil
}

func (e *env) code(secret string) string { return auth.TOTPCode(secret, e.clock.Unix()) }

// enableTOTP kullanıcı için 2FA açar; (sır, kurtarma kodları, oturum çerezi) döndürür.
func (e *env) enableTOTP(t *testing.T, user string) (string, []string, *http.Cookie) {
	t.Helper()
	ck := e.loginAs(t, user, "dogru")
	w := e.do("POST", "/api/auth/totp/setup", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("setup: %d %s", w.Code, w.Body)
	}
	d := decode(t, w)["data"].(map[string]any)
	secret := d["secret"].(string)
	if want := auth.TOTPURL(user, secret); d["otpauth_url"] != want {
		t.Fatalf("url %v", d["otpauth_url"])
	}
	w = e.do("POST", "/api/auth/totp/enable", jsonCT, `{"password":"dogru","code":"`+e.code(secret)+`"}`, ck)
	if w.Code != 200 {
		t.Fatalf("enable: %d %s", w.Code, w.Body)
	}
	var codes []string
	for _, c := range decode(t, w)["data"].(map[string]any)["recovery_codes"].([]any) {
		codes = append(codes, c.(string))
	}
	if len(codes) != 10 {
		t.Fatalf("kurtarma kodları: %v", codes)
	}
	return secret, codes, ck
}

func (e *env) challenge(t *testing.T, user string) string {
	t.Helper()
	w := e.do("POST", "/api/auth/login", jsonCT, `{"username":"`+user+`","password":"dogru"}`, nil)
	if w.Code != 200 || cookieOf(w) != nil {
		t.Fatalf("login: %d %s cookie=%v", w.Code, w.Body, cookieOf(w))
	}
	d := decode(t, w)["data"].(map[string]any)
	if d["totp_required"] != true || len(d["challenge"].(string)) != 64 {
		t.Fatalf("gövde: %s", w.Body)
	}
	return d["challenge"].(string)
}

func (e *env) totpLogin(ch, code string) *httptest.ResponseRecorder {
	b, _ := json.Marshal(map[string]string{"challenge": ch, "code": code})
	return e.do("POST", "/api/auth/login/totp", jsonCT, string(b), nil)
}

func TestTOTP_EnableFlowAndTwoStepLogin(t *testing.T) {
	e := newEnv(t)
	secret, codes, ck := e.enableTOTP(t, "izle")

	// me ve kullanıcı listesi 2FA durumunu gösterir.
	w := e.do("GET", "/api/auth/me", "", "", ck)
	if !strings.Contains(w.Body.String(), `"totp_enabled":true`) {
		t.Fatalf("me: %s", w.Body)
	}
	if u, _ := e.users.get("izle"); !u.TOTPEnabled || u.TOTPSecret != secret || len(u.TOTPRecovery) != 10 ||
		strings.Contains(strings.Join(u.TOTPRecovery, ","), codes[0]) {
		t.Fatalf("kayıt: %+v", u)
	}
	adm := e.login(t)
	w = e.do("GET", "/api/users", "", "", adm)
	for _, r := range decode(t, w)["data"].([]any) {
		m := r.(map[string]any)
		if m["totp_enabled"] != (m["username"] == "izle") {
			t.Fatalf("liste: %v", m)
		}
	}

	// Parola tek başına çerez vermez; kod 204 + çerez verir.
	ch := e.challenge(t, "izle")
	e.clock = e.clock.Add(30 * time.Second) // kurulumda tüketilen adım yerine yeni adım
	if w := e.totpLogin(ch, "000000"); w.Code != 401 || cookieOf(w) != nil {
		t.Fatalf("yanlış kod: %d %s", w.Code, w.Body)
	}
	w = e.totpLogin(ch, e.code(secret))
	if w.Code != 204 || cookieOf(w) == nil {
		t.Fatalf("kod: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/auth/me", "", "", cookieOf(w)); w.Code != 200 {
		t.Fatalf("yeni oturum: %d", w.Code)
	}
	// Meydan okuma tek kullanımlık.
	if w := e.totpLogin(ch, e.code(secret)); w.Code != 401 {
		t.Fatalf("tekrar: %d", w.Code)
	}
}

func TestTOTP_RecoveryCodeLoginOnce(t *testing.T) {
	e := newEnv(t)
	_, codes, _ := e.enableTOTP(t, "izle")
	if w := e.totpLogin(e.challenge(t, "izle"), strings.ToUpper(codes[3])); w.Code != 204 || cookieOf(w) == nil {
		t.Fatalf("kurtarma: %d %s", w.Code, w.Body)
	}
	if w := e.totpLogin(e.challenge(t, "izle"), codes[3]); w.Code != 401 {
		t.Fatalf("ikinci kullanım: %d", w.Code)
	}
	if u, _ := e.users.get("izle"); len(u.TOTPRecovery) != 9 {
		t.Fatalf("kalan %d", len(u.TOTPRecovery))
	}
}

func TestTOTP_RecoveryCodeConcurrentUseConsumedOnce(t *testing.T) {
	e := newEnv(t)
	_, codes, _ := e.enableTOTP(t, "izle")
	const n = 4
	chs := make([]string, n)
	for i := range chs {
		chs[i] = e.challenge(t, "izle")
		e.do("POST", "/api/auth/logout", "", "", nil)
		// Her denemeyi ayrı IP'den yap: IP sınırına takılmasın.
	}
	res := make(chan int, n)
	for i := range chs {
		go func() {
			b, _ := json.Marshal(map[string]string{"challenge": chs[i], "code": codes[0]})
			r := httptest.NewRequest("POST", "/api/auth/login/totp", strings.NewReader(string(b)))
			r.Header.Set("Content-Type", jsonCT)
			r.RemoteAddr = "10.1.0." + string(rune('1'+i)) + ":1"
			w := httptest.NewRecorder()
			e.h.ServeHTTP(w, r)
			res <- w.Code
		}()
	}
	ok := 0
	for range chs {
		if <-res == 204 {
			ok++
		}
	}
	if ok != 1 {
		t.Fatalf("kurtarma kodu %d kez geçti", ok)
	}
}

func TestTOTP_LoginBruteForceAndRate(t *testing.T) {
	e := newEnv(t)
	secret, _, _ := e.enableTOTP(t, "izle")
	e.clock = e.clock.Add(30 * time.Second)
	ch := e.challenge(t, "izle")
	for i := 0; i < 4; i++ {
		if w := e.totpLogin(ch, "000000"); w.Code != 401 {
			t.Fatalf("deneme %d: %d", i, w.Code)
		}
	}
	// IP sınırı doldu (parola adımı + 4 yanlış kod).
	if w := e.totpLogin(ch, e.code(secret)); w.Code != 429 || cookieOf(w) != nil {
		t.Fatalf("sınır: %d %s", w.Code, w.Body)
	}
}

func TestTOTP_NonTOTPLoginUnchanged(t *testing.T) {
	e := newEnv(t)
	w := e.do("POST", "/api/auth/login", jsonCT, `{"username":"admin","password":"dogru"}`, nil)
	if w.Code != 204 || w.Body.Len() != 0 || cookieOf(w) == nil {
		t.Fatalf("%d %q", w.Code, w.Body)
	}
}

func TestTOTP_EnableRequiresPasswordAndValidCode(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("POST", "/api/auth/totp/enable", jsonCT, `{"password":"dogru","code":"123456"}`, ck); w.Code != 400 {
		t.Fatalf("kurulumsuz: %d", w.Code)
	}
	w := e.do("POST", "/api/auth/totp/setup", "", "", ck)
	secret := decode(t, w)["data"].(map[string]any)["secret"].(string)
	if w := e.do("POST", "/api/auth/totp/enable", jsonCT, `{"password":"yanlis","code":"`+e.code(secret)+`"}`, ck); w.Code != 400 {
		t.Fatalf("yanlış parola: %d", w.Code)
	}
	if w := e.do("POST", "/api/auth/totp/enable", jsonCT, `{"password":"dogru","code":"000000"}`, ck); w.Code != 400 {
		t.Fatalf("yanlış kod: %d", w.Code)
	}
	if u, _ := e.users.get("admin"); u.TOTPEnabled {
		t.Fatal("açılmamalıydı")
	}
	// Bekleyen sır 10 dk sonra düşer.
	e.clock = e.clock.Add(11 * time.Minute)
	ck = e.login(t)
	if w := e.do("POST", "/api/auth/totp/enable", jsonCT, `{"password":"dogru","code":"`+e.code(secret)+`"}`, ck); w.Code != 400 {
		t.Fatalf("süresi dolmuş kurulum: %d", w.Code)
	}
}

func TestTOTP_EnableDropsOtherSessions(t *testing.T) {
	e := newEnv(t)
	other := e.loginAs(t, "izle", "dogru")
	_, _, ck := e.enableTOTP(t, "izle")
	if w := e.do("GET", "/api/auth/me", "", "", other); w.Code != 401 {
		t.Fatalf("diğer oturum düşmeliydi: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", "", "", ck); w.Code != 200 {
		t.Fatalf("geçerli oturum kalmalı: %d", w.Code)
	}
	// Zaten açıkken tekrar kurulum 409.
	if w := e.do("POST", "/api/auth/totp/setup", "", "", ck); w.Code != 409 {
		t.Fatalf("setup: %d", w.Code)
	}
}

func TestTOTP_DisableAndRegenerate(t *testing.T) {
	e := newEnv(t)
	secret, codes, ck := e.enableTOTP(t, "izle")
	e.clock = e.clock.Add(30 * time.Second)
	// Yeniden üretim: eski kodlar geçersiz olur.
	w := e.do("POST", "/api/auth/totp/recovery", jsonCT, `{"password":"dogru","code":"`+codes[0]+`"}`, ck)
	if w.Code != 200 {
		t.Fatalf("recovery: %d %s", w.Code, w.Body)
	}
	fresh := decode(t, w)["data"].(map[string]any)["recovery_codes"].([]any)
	if len(fresh) != 10 {
		t.Fatalf("yeni kodlar: %v", fresh)
	}
	if w := e.totpLogin(e.challenge(t, "izle"), codes[1]); w.Code != 401 {
		t.Fatalf("eski kod geçmemeli: %d", w.Code)
	}
	if w := e.totpLogin(e.challenge(t, "izle"), fresh[0].(string)); w.Code != 204 {
		t.Fatalf("yeni kod geçmeli: %d", w.Code)
	}
	// Kapatma: yanlış kod 400, doğru kod 204; sonra parolayla normal giriş.
	if w := e.do("POST", "/api/auth/totp/disable", jsonCT, `{"password":"dogru","code":"000000"}`, ck); w.Code != 400 {
		t.Fatalf("yanlış kod: %d", w.Code)
	}
	e.clock = e.clock.Add(30 * time.Second)
	if w := e.do("POST", "/api/auth/totp/disable", jsonCT, `{"password":"dogru","code":"`+e.code(secret)+`"}`, ck); w.Code != 204 {
		t.Fatalf("disable: %d %s", w.Code, w.Body)
	}
	if u, _ := e.users.get("izle"); u.TOTPEnabled || u.TOTPSecret != "" || len(u.TOTPRecovery) != 0 {
		t.Fatalf("temizlenmedi: %+v", u)
	}
	e.loginAs(t, "izle", "dogru")
	if w := e.do("POST", "/api/auth/totp/disable", jsonCT, `{"password":"dogru","code":"`+e.code(secret)+`"}`, ck); w.Code != 409 {
		t.Fatalf("zaten kapalı: %d", w.Code)
	}
}

func TestTOTP_DisableWithRecoveryCode(t *testing.T) {
	e := newEnv(t)
	_, codes, ck := e.enableTOTP(t, "izle")
	if w := e.do("POST", "/api/auth/totp/disable", jsonCT, `{"password":"dogru","code":"`+codes[2]+`"}`, ck); w.Code != 204 {
		t.Fatalf("disable: %d %s", w.Code, w.Body)
	}
}

func TestTOTP_AdminReset(t *testing.T) {
	e := newEnv(t)
	_, _, _ = e.enableTOTP(t, "izle")
	adm := e.login(t)
	if w := e.do("POST", "/api/users/admin/reset-totp", "", "", adm); w.Code != 400 {
		t.Fatalf("kendi: %d", w.Code)
	}
	if w := e.do("POST", "/api/users/yok/reset-totp", "", "", adm); w.Code != 404 {
		t.Fatalf("yok: %d", w.Code)
	}
	izleSess := e.loginAsTOTP(t)
	if w := e.do("POST", "/api/users/izle/reset-totp", "", "", adm); w.Code != 204 {
		t.Fatalf("reset: %d %s", w.Code, w.Body)
	}
	if u, _ := e.users.get("izle"); u.TOTPEnabled || u.TOTPSecret != "" || len(u.TOTPRecovery) != 0 {
		t.Fatalf("temizlenmedi: %+v", u)
	}
	if w := e.do("GET", "/api/auth/me", "", "", izleSess); w.Code != 401 {
		t.Fatalf("oturumları düşmeli: %d", w.Code)
	}
	e.loginAs(t, "izle", "dogru") // artık yalnız parola
}

// loginAsTOTP izle için kurulu 2FA ile ikinci adımdan geçip çerez alır.
func (e *env) loginAsTOTP(t *testing.T) *http.Cookie {
	t.Helper()
	u, _ := e.users.get("izle")
	e.clock = e.clock.Add(30 * time.Second)
	w := e.totpLogin(e.challenge(t, "izle"), e.code(u.TOTPSecret))
	if w.Code != 204 {
		t.Fatalf("2. adım: %d %s", w.Code, w.Body)
	}
	return cookieOf(w)
}

func TestSessionsAPI(t *testing.T) {
	e := newEnv(t)
	a1 := e.login(t)
	a2 := e.login(t)
	iz := e.loginAs(t, "izle", "dogru")

	w := e.do("GET", "/api/auth/sessions", "", "", a1)
	rows := decode(t, w)["data"].([]any)
	if w.Code != 200 || len(rows) != 2 {
		t.Fatalf("liste: %d %s", w.Code, w.Body)
	}
	cur := 0
	var otherID string
	for _, r := range rows {
		m := r.(map[string]any)
		for _, k := range []string{"id", "created_at", "last_seen", "ip", "user_agent", "current"} {
			if _, ok := m[k]; !ok {
				t.Fatalf("alan yok %s: %v", k, m)
			}
		}
		if _, leak := m["username"]; leak {
			t.Fatalf("kendi listesinde username olmamalı")
		}
		if m["current"] == true {
			cur++
			if m["id"] != auth.SessionID(a1.Value) {
				t.Fatalf("mevcut id")
			}
		} else {
			otherID = m["id"].(string)
		}
	}
	if cur != 1 || strings.Contains(w.Body.String(), a1.Value) {
		t.Fatalf("current=%d veya token sızıyor", cur)
	}

	// Başkasının oturumu 404 (kendi uç noktasında).
	if w := e.do("DELETE", "/api/auth/sessions/"+auth.SessionID(iz.Value), "", "", a1); w.Code != 404 {
		t.Fatalf("başkasının: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", "", "", iz); w.Code != 200 {
		t.Fatal("izle oturumu etkilenmemeli")
	}
	// Diğer oturumu sil.
	if w := e.do("DELETE", "/api/auth/sessions/"+otherID, "", "", a1); w.Code != 204 || cookieOf(w) != nil {
		t.Fatalf("diğer: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", "", "", a2); w.Code != 401 {
		t.Fatalf("a2 düşmeli: %d", w.Code)
	}
	// Kendi oturumunu sil: çerez temizlenir.
	w = e.do("DELETE", "/api/auth/sessions/"+auth.SessionID(a1.Value), "", "", a1)
	var cleared bool
	for _, c := range w.Result().Cookies() {
		cleared = cleared || (c.Name == auth.CookieName && c.MaxAge < 0)
	}
	if w.Code != 204 || !cleared {
		t.Fatalf("kendi: %d cleared=%v", w.Code, cleared)
	}
	if w := e.do("GET", "/api/auth/me", "", "", a1); w.Code != 401 {
		t.Fatalf("a1 düşmeli: %d", w.Code)
	}
}

func TestSessionsRevokeOthers(t *testing.T) {
	e := newEnv(t)
	a1, a2, a3 := e.login(t), e.login(t), e.login(t)
	iz := e.loginAs(t, "izle", "dogru")
	if w := e.do("POST", "/api/auth/sessions/revoke-others", "", "", a2); w.Code != 204 {
		t.Fatalf("revoke-others: %d", w.Code)
	}
	for name, c := range map[string]*http.Cookie{"a1": a1, "a3": a3} {
		if w := e.do("GET", "/api/auth/me", "", "", c); w.Code != 401 {
			t.Fatalf("%s düşmeli", name)
		}
	}
	for name, c := range map[string]*http.Cookie{"a2": a2, "izle": iz} {
		if w := e.do("GET", "/api/auth/me", "", "", c); w.Code != 200 {
			t.Fatalf("%s kalmalı", name)
		}
	}
	// Yanlış yöntem 405.
	if w := e.do("GET", "/api/auth/sessions/revoke-others", "", "", a2); w.Code != 405 && w.Code != 404 {
		t.Fatalf("GET revoke-others: %d", w.Code)
	}
}

func TestAdminSessions(t *testing.T) {
	e := newEnv(t)
	adm := e.login(t)
	iz := e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/sessions", "", "", iz); w.Code != 403 {
		t.Fatalf("izleyici: %d", w.Code)
	}
	if w := e.do("DELETE", "/api/sessions/"+auth.SessionID(adm.Value), "", "", iz); w.Code != 403 {
		t.Fatalf("izleyici silme: %d", w.Code)
	}
	w := e.do("GET", "/api/sessions", "", "", adm)
	rows := decode(t, w)["data"].([]any)
	users := map[string]bool{}
	for _, r := range rows {
		users[r.(map[string]any)["username"].(string)] = true
	}
	if w.Code != 200 || len(rows) != 2 || !users["admin"] || !users["izle"] {
		t.Fatalf("liste: %d %s", w.Code, w.Body)
	}
	if w := e.do("DELETE", "/api/sessions/"+auth.SessionID(iz.Value), "", "", adm); w.Code != 204 {
		t.Fatalf("sil: %d", w.Code)
	}
	if w := e.do("GET", "/api/auth/me", "", "", iz); w.Code != 401 {
		t.Fatalf("izle düşmeli: %d", w.Code)
	}
	if w := e.do("DELETE", "/api/sessions/"+auth.SessionID(iz.Value), "", "", adm); w.Code != 404 {
		t.Fatalf("yeniden: %d", w.Code)
	}
}
