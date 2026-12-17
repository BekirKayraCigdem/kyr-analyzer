package auth

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 HMAC-SHA1 zorunlu
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"net/url"
	"strings"
)

const (
	totpStep       = 30 // saniye
	totpDigits     = 6
	totpSecretLen  = 20
	totpIssuer     = "kyr-analyzer"
	recoveryCount  = 10
	recoveryLen    = 10
	recoveryAlphab = "abcdefghjkmnpqrstuvwxyz23456789"
)

var b32 = base32.StdEncoding.WithPadding(base32.NoPadding)

// GenerateTOTPSecret 20 rastgele baytı dolgusuz base32 olarak döndürür.
func GenerateTOTPSecret() (string, error) {
	b := make([]byte, totpSecretLen)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return b32.EncodeToString(b), nil
}

// TOTPURL kimlik doğrulama uygulamalarının içe aktardığı otpauth adresini üretir.
func TOTPURL(username, secret string) string {
	return fmt.Sprintf("otpauth://totp/%s:%s?secret=%s&issuer=%s&algorithm=SHA1&digits=6&period=30",
		totpIssuer, url.PathEscape(username), secret, totpIssuer)
}

// hotp RFC 4226 noktalı kısaltmasıyla digits haneli kod üretir (digits <= 9).
func hotp(key []byte, counter uint64, digits int) string {
	var msg [8]byte
	binary.BigEndian.PutUint64(msg[:], counter)
	m := hmac.New(sha1.New, key)
	m.Write(msg[:])
	sum := m.Sum(nil)
	off := sum[len(sum)-1] & 0x0f
	bin := binary.BigEndian.Uint32(sum[off:off+4]) & 0x7fffffff
	mod := uint32(1)
	for i := 0; i < digits; i++ {
		mod *= 10
	}
	return fmt.Sprintf("%0*d", digits, bin%mod)
}

// totpCode unix saniyesi için (secret base32) digits haneli TOTP kodunu üretir.
func totpCode(secret string, unix int64, digits int) (string, error) {
	key, err := b32.DecodeString(strings.ToUpper(secret))
	if err != nil {
		return "", err
	}
	return hotp(key, uint64(unix/totpStep), digits), nil
}

// totpMatchStep girilen kodun t-1, t, t+1 adımlarından hangisine uyduğunu döndürür.
func totpMatchStep(secret, code string, unix int64) (int64, bool) {
	if len(code) != totpDigits {
		return 0, false
	}
	cur := unix / totpStep
	found, step := false, int64(0)
	for _, d := range []int64{0, -1, 1} {
		c, err := totpCode(secret, (cur+d)*totpStep, totpDigits)
		if err != nil {
			return 0, false
		}
		// Sabit zamanlı karşılaştırma; tüm adımlar her zaman denenir.
		if subtle.ConstantTimeCompare([]byte(c), []byte(code)) == 1 && !found {
			found, step = true, cur+d
		}
	}
	return step, found
}

// GenerateRecoveryCodes 10 kurtarma kodu üretir: gösterim biçimi "xxxxx-xxxxx", ikinci dönüş SHA-256 özetleridir.
func GenerateRecoveryCodes() (codes, hashes []string, err error) {
	for i := 0; i < recoveryCount; i++ {
		b := make([]byte, recoveryLen)
		if _, err := rand.Read(b); err != nil {
			return nil, nil, err
		}
		out := make([]byte, recoveryLen)
		for j, v := range b {
			// 31 harf; 256 % 31 != 0 olduğundan sapmayı reddetme örneklemesiyle gider.
			for v >= 248 { // 248 = 31*8
				var r [1]byte
				if _, err := rand.Read(r[:]); err != nil {
					return nil, nil, err
				}
				v = r[0]
			}
			out[j] = recoveryAlphab[int(v)%len(recoveryAlphab)]
		}
		c := string(out)
		codes = append(codes, c[:5]+"-"+c[5:])
		hashes = append(hashes, hashRecovery(c))
	}
	return codes, hashes, nil
}

func hashRecovery(normalized string) string {
	h := sha256.Sum256([]byte(normalized))
	return hex.EncodeToString(h[:])
}

// normalizeRecovery girdiyi küçük harfe çevirir, tire ve boşlukları atar.
func normalizeRecovery(s string) string {
	s = strings.ToLower(s)
	return strings.Map(func(r rune) rune {
		if r == '-' || r == ' ' || r == '\t' {
			return -1
		}
		return r
	}, s)
}

// isTOTPShape girdi (boşluklar atıldıktan sonra) 6 haneli sayı mı.
func isTOTPShape(s string) bool {
	if len(s) != totpDigits {
		return false
	}
	for i := 0; i < len(s); i++ {
		if s[i] < '0' || s[i] > '9' {
			return false
		}
	}
	return true
}

// TOTPCode t anı için 6 haneli kodu üretir (istemci simülasyonu ve testler için).
func TOTPCode(secret string, unix int64) string {
	c, _ := totpCode(secret, unix, totpDigits)
	return c
}
