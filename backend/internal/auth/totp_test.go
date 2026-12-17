package auth

import (
	"errors"
	"strings"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"
)

func TestTOTP_RFC6238Vectors(t *testing.T) {
	secret := b32.EncodeToString([]byte("12345678901234567890"))
	for unix, want := range map[int64]string{
		59: "94287082", 1111111109: "07081804", 1111111111: "14050471",
		1234567890: "89005924", 2000000000: "69279037",
	} {
		got, err := totpCode(secret, unix, 8)
		if err != nil || got != want {
			t.Errorf("t=%d: %q %v, want %q", unix, got, err, want)
		}
		// 6 haneli kod, 8 haneli kodun son 6 hanesidir (aynı kısaltma).
		if g6 := TOTPCode(secret, unix); g6 != want[2:] {
			t.Errorf("t=%d 6 hane: %q, want %q", unix, g6, want[2:])
		}
	}
}

func TestTOTP_SecretAndURL(t *testing.T) {
	s, err := GenerateTOTPSecret()
	if err != nil || len(s) != 32 || strings.Contains(s, "=") {
		t.Fatalf("sır %q %v", s, err)
	}
	want := "otpauth://totp/kyr-analyzer:ali?secret=" + s + "&issuer=kyr-analyzer&algorithm=SHA1&digits=6&period=30"
	if got := TOTPURL("ali", s); got != want {
		t.Fatalf("url %q", got)
	}
}

func TestRecoveryCodes(t *testing.T) {
	codes, hashes, err := GenerateRecoveryCodes()
	if err != nil || len(codes) != 10 || len(hashes) != 10 {
		t.Fatal(codes, hashes, err)
	}
	seen := map[string]bool{}
	for i, c := range codes {
		if len(c) != 11 || c[5] != '-' {
			t.Fatalf("biçim %q", c)
		}
		for _, r := range strings.ReplaceAll(c, "-", "") {
			if !strings.ContainsRune(recoveryAlphab, r) {
				t.Fatalf("alfabe dışı %q in %q", r, c)
			}
		}
		if hashes[i] != hashRecovery(normalizeRecovery(c)) || seen[c] {
			t.Fatalf("özet/yineleme %q", c)
		}
		seen[c] = true
	}
	if normalizeRecovery(" ABCDE-fghjk ") != "abcdefghjk" {
		t.Fatal("normalize")
	}
}

const secretT = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"

func totpEnv(t *testing.T) (*Auth, *clock, *fakeStore, []string) {
	t.Helper()
	a, clk, fs := newTestStore(t, false)
	codes, hashes, _ := GenerateRecoveryCodes()
	u := fs.users["admin"]
	u.TOTPSecret, u.TOTPEnabled, u.TOTPRecovery = secretT, true, hashes
	fs.users["admin"] = u
	if err := a.RefreshUsers(bg); err != nil {
		t.Fatal(err)
	}
	return a, clk, fs, codes
}

func challengeFor(t *testing.T, a *Auth, ip string) string {
	t.Helper()
	r, err := a.LoginWith(bg, "admin", "dogru", ip, "ua")
	if err != nil || r.Challenge == "" || r.Token != "" {
		t.Fatalf("meydan okuma beklenirdi: %+v %v", r, err)
	}
	return r.Challenge
}

func TestTOTPLogin_PasswordOnlyGivesNoSession(t *testing.T) {
	a, _, _, _ := totpEnv(t)
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrTOTPRequired) {
		t.Fatalf("err = %v", err)
	}
	if n := len(a.ListSessions("", true, "")); n != 0 {
		t.Fatalf("oturum açıldı: %d", n)
	}
}

func TestTOTPLogin_StepWindowAndReplay(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	now := clk.now().Unix()
	// t-1 kabul, t+1 kabul, t-2 ve t+2 ret.
	for i, c := range []struct {
		delta int64
		ok    bool
	}{{-2 * 30, false}, {2 * 30, false}, {-30, true}, {30, true}} {
		ip := "9.9.9." + string(rune('1'+i))
		ch := challengeFor(t, a, ip)
		tok, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, now+c.delta), ip, "ua")
		if c.ok != (err == nil) || (c.ok && tok == "") {
			t.Fatalf("delta %d: tok=%q err=%v", c.delta, tok, err)
		}
	}
	// Aynı adımdaki kod yeniden kullanılamaz (t-1 ve t+1 adımları yukarıda tüketildi).
	ch := challengeFor(t, a, "8.8.8.1")
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, now-30), "8.8.8.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("tekrar kullanım: %v", err)
	}
	// Henüz tüketilmemiş t adımı geçer, ikinci kez geçmez.
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, now), "8.8.8.1", "ua"); err != nil {
		t.Fatalf("t adımı: %v", err)
	}
	ch = challengeFor(t, a, "8.8.8.2")
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, now), "8.8.8.2", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("t tekrar: %v", err)
	}
	// 60 sn sonra t+1 -> yeni t+2 penceresi: yeni adım kabul edilir.
	clk.advance(60 * time.Second)
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "8.8.8.2", "ua"); err != nil {
		t.Fatalf("yeni adım: %v", err)
	}
}

func TestTOTPLogin_ChallengeIsSingleUse(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	ch := challengeFor(t, a, "1.1.1.1")
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); err != nil {
		t.Fatal(err)
	}
	clk.advance(30 * time.Second)
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("ikinci kullanım: %v", err)
	}
}

func TestTOTPLogin_ChallengeExpires(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	ch := challengeFor(t, a, "1.1.1.1")
	clk.advance(5*time.Minute - time.Second)
	// Henüz geçerli (kod doğruysa).
	ch2 := challengeFor(t, a, "1.1.1.1")
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); err != nil {
		t.Fatalf("5 dk dolmadan: %v", err)
	}
	clk.advance(time.Second)
	clk.advance(5 * time.Minute)
	if _, err := a.CompleteLogin(bg, ch2, TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("süresi dolmuş: %v", err)
	}
}

func TestTOTPLogin_FiveAttemptsInvalidatesChallenge(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	ch := challengeFor(t, a, "1.1.1.1")
	// Her yanlış kod için farklı IP: IP sınırı değil, meydan okuma sınırı sınanır.
	for i := 0; i < 5; i++ {
		ip := "10.0.0." + string(rune('1'+i))
		if _, err := a.CompleteLogin(bg, ch, "000000", ip, "ua"); !errors.Is(err, ErrBadCode) {
			t.Fatalf("deneme %d: %v", i, err)
		}
	}
	// Doğru kod bile artık geçmez.
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "10.0.1.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("geçersiz meydan okuma: %v", err)
	}
}

func TestTOTPLogin_FourBadThenGoodWorks(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	ch := challengeFor(t, a, "1.1.1.1")
	for i := 0; i < 4; i++ {
		ip := "10.0.0." + string(rune('1'+i))
		if _, err := a.CompleteLogin(bg, ch, "000000", ip, "ua"); !errors.Is(err, ErrBadCode) {
			t.Fatal(err)
		}
	}
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "10.0.2.1", "ua"); err != nil {
		t.Fatalf("5. deneme doğru: %v", err)
	}
}

func TestTOTPLogin_BadCodesCountTowardIPLimit(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	// Parola adımı 1 hak, 4 yanlış kod 4 hak: sınır dolar.
	ch := challengeFor(t, a, "1.1.1.1")
	for i := 0; i < 4; i++ {
		if _, err := a.CompleteLogin(bg, ch, "000000", "1.1.1.1", "ua"); !errors.Is(err, ErrBadCode) {
			t.Fatalf("deneme %d: %v", i, err)
		}
	}
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("IP sınırı: %v", err)
	}
	if _, err := a.Login(bg, "admin", "dogru", "1.1.1.1"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("parola da sınırlı: %v", err)
	}
}

func TestTOTPLogin_ChallengeBoundToPasswordAndUser(t *testing.T) {
	a, clk, fs := newTestStore2(t)
	ch := challengeFor(t, a, "1.1.1.1")
	u := fs.users["admin"]
	u.PasswordHash = mustHash(t, "yeni")
	fs.users["admin"] = u
	if err := a.RefreshUsers(bg); err != nil {
		t.Fatal(err)
	}
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("parola değişti: %v", err)
	}
	// Devre dışı kullanıcı.
	u.PasswordHash = fs.users["admin"].PasswordHash
	fs.users["admin"] = User{Username: "admin", PasswordHash: mustHash(t, "dogru"), Role: RoleAdmin, TOTPSecret: secretT, TOTPEnabled: true, PasswordChangedAt: clk.now()}
	a.RefreshUsers(bg)
	ch = challengeFor(t, a, "2.2.2.2")
	d := fs.users["admin"]
	d.Disabled = true
	fs.users["admin"] = d
	a.RefreshUsers(bg)
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "2.2.2.2", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("devre dışı: %v", err)
	}
	// 2FA kapatıldı: eski meydan okuma geçmez.
	d.Disabled, d.TOTPEnabled = false, true
	fs.users["admin"] = d
	a.RefreshUsers(bg)
	ch = challengeFor(t, a, "3.3.3.3")
	d.TOTPEnabled = false
	fs.users["admin"] = d
	a.RefreshUsers(bg)
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "3.3.3.3", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("2FA kapalı: %v", err)
	}
}

func newTestStore2(t *testing.T) (*Auth, *clock, *fakeStore) {
	a, clk, fs, _ := totpEnv(t)
	return a, clk, fs
}

func TestTOTPLogin_UnknownChallenge(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	if _, err := a.CompleteLogin(bg, "nope", TOTPCode(secretT, clk.now().Unix()), "1.1.1.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatal(err)
	}
}

func TestTOTPLogin_RecoveryCodeSingleUse(t *testing.T) {
	a, _, fs, codes := totpEnv(t)
	// Büyük harf, tire ve boşlukla girilir.
	in := strings.ToUpper(codes[0][:5]) + " " + codes[0][6:]
	ch := challengeFor(t, a, "1.1.1.1")
	if _, err := a.CompleteLogin(bg, ch, in, "1.1.1.1", "ua"); err != nil {
		t.Fatalf("kurtarma: %v", err)
	}
	if n := len(fs.users["admin"].TOTPRecovery); n != 9 {
		t.Fatalf("kalan %d", n)
	}
	ch = challengeFor(t, a, "1.1.1.1")
	if _, err := a.CompleteLogin(bg, ch, codes[0], "1.1.1.1", "ua"); !errors.Is(err, ErrBadCode) {
		t.Fatalf("ikinci kullanım: %v", err)
	}
	// Diğer kod hâlâ geçer.
	if _, err := a.CompleteLogin(bg, ch, codes[1], "1.1.1.1", "ua"); err != nil {
		t.Fatalf("diğer kod: %v", err)
	}
}

func TestTOTPLogin_NoTOTPUserUnchanged(t *testing.T) {
	a, _ := newTest(t, false)
	r, err := a.LoginWith(bg, "admin", "dogru", "1.1.1.1", "ua")
	if err != nil || r.Token == "" || r.Challenge != "" {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestSessions_MetaListRevoke(t *testing.T) {
	a, clk := newTest(t, false)
	r1, _ := a.LoginWith(bg, "admin", "dogru", "1.1.1.1", "UA-1")
	clk.advance(time.Second)
	r2, _ := a.LoginWith(bg, "admin", "dogru", "2.2.2.2", strings.Repeat("x", 400))
	list := a.ListSessions("admin", false, r1.Token)
	if len(list) != 2 || list[0].IP != "2.2.2.2" || len(list[0].UserAgent) != maxUserAgent || list[0].Current ||
		!list[1].Current || list[1].UserAgent != "UA-1" || list[1].ID != SessionID(r1.Token) || len(list[1].ID) != 16 {
		t.Fatalf("liste: %+v", list)
	}
	if a.RevokeSession(SessionID(r2.Token), "baska") {
		t.Fatal("başkasının oturumu silinmemeli")
	}
	if !a.RevokeSession(SessionID(r2.Token), "admin") || a.Valid(r2.Token) {
		t.Fatal("silinmedi")
	}
	r3, _ := a.LoginWith(bg, "admin", "dogru", "3.3.3.3", "")
	a.DropOtherSessions("admin", r3.Token)
	if a.Valid(r1.Token) || !a.Valid(r3.Token) {
		t.Fatal("diğerleri düşmedi")
	}
	if a.RevokeSession("deadbeefdeadbeef", "") {
		t.Fatal("olmayan id")
	}
}

func TestSessions_LastSeenThrottled(t *testing.T) {
	a, clk := newTest(t, false)
	r, _ := a.LoginWith(bg, "admin", "dogru", "1.1.1.1", "")
	created := clk.now()
	clk.advance(30 * time.Second)
	a.Valid(r.Token)
	if got := a.ListSessions("admin", false, "")[0].LastSeen; !got.Equal(created) {
		t.Fatalf("30 sn'de güncellenmemeli: %v", got)
	}
	clk.advance(31 * time.Second)
	a.Valid(r.Token)
	if got := a.ListSessions("admin", false, "")[0].LastSeen; !got.Equal(clk.now()) {
		t.Fatalf("1 dk sonra güncellenmeli: %v", got)
	}
}

func TestPendingSetupExpires(t *testing.T) {
	a, clk := newTest(t, false)
	secret, url, err := a.BeginTOTPSetup("admin")
	if err != nil || !strings.Contains(url, secret) {
		t.Fatal(err)
	}
	clk.advance(9 * time.Minute)
	if s, ok := a.PendingTOTPSecret("admin"); !ok || s != secret {
		t.Fatal("hâlâ geçerli olmalı")
	}
	clk.advance(2 * time.Minute)
	if _, ok := a.PendingTOTPSecret("admin"); ok {
		t.Fatal("süresi dolmalı")
	}
}

var _ = bcrypt.MinCost

func TestTOTPLogin_PerUserLimitSurvivesOtherLogins(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	// İki meydan okuma x 5 yanlış kod, her seferinde başka IP: IP sınırı değil kullanıcı sınırı dolar.
	n := 0
	for c := 0; c < 2; c++ {
		ch := challengeFor(t, a, "20.0.0."+string(rune('1'+c)))
		for i := 0; i < 5; i++ {
			n++
			ip := "21.0.0." + string(rune('a'+n))
			if _, err := a.CompleteLogin(bg, ch, "000000", ip, "ua"); !errors.Is(err, ErrBadCode) {
				t.Fatalf("deneme %d: %v", n, err)
			}
		}
	}
	ch := challengeFor(t, a, "20.0.0.9")
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "21.0.1.1", "ua"); !errors.Is(err, ErrRateLimited) {
		t.Fatalf("kullanıcı sınırı (doğru kod bile): %v", err)
	}
	// Pencere dolunca açılır; başarılı giriş sayacı sıfırlar.
	clk.advance(failWindow + time.Second)
	ch = challengeFor(t, a, "20.0.0.9")
	if _, err := a.CompleteLogin(bg, ch, TOTPCode(secretT, clk.now().Unix()), "21.0.1.1", "ua"); err != nil {
		t.Fatalf("pencere sonrası: %v", err)
	}
	if len(a.fails["totp:admin"]) != 0 {
		t.Fatalf("sayaç temizlenmedi: %v", a.fails["totp:admin"])
	}
}

func TestSetUser_NextLoginSeesNewState(t *testing.T) {
	a, _, fs := newTestStore(t, false)
	u := fs.users["admin"]
	u.TOTPSecret, u.TOTPEnabled = secretT, true
	a.SetUser(u) // depo/önbellek yenilemesi olmadan
	if r, err := a.LoginWith(bg, "admin", "dogru", "1.1.1.1", "ua"); err != nil || r.Challenge == "" || r.Token != "" {
		t.Fatalf("meydan okuma beklenirdi: %+v %v", r, err)
	}
}

func TestTOTPLogin_DeadChallengeIsDistinct(t *testing.T) {
	a, clk, _, _ := totpEnv(t)
	if _, err := a.CompleteLogin(bg, "nope", "000000", "1.1.1.1", "ua"); !errors.Is(err, ErrChallengeExpired) || !errors.Is(err, ErrBadCode) {
		t.Fatalf("yok: %v", err)
	}
	ch := challengeFor(t, a, "1.1.1.2")
	if _, err := a.CompleteLogin(bg, ch, "000000", "1.1.1.2", "ua"); errors.Is(err, ErrChallengeExpired) || !errors.Is(err, ErrBadCode) {
		t.Fatalf("yanlış kod ayrı olmalı: %v", err)
	}
	clk.advance(challengeTTL + time.Second)
	if _, err := a.CompleteLogin(bg, ch, "000000", "1.1.1.2", "ua"); !errors.Is(err, ErrChallengeExpired) {
		t.Fatalf("süresi dolmuş: %v", err)
	}
}
