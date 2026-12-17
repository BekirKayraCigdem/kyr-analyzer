package auth

import (
	"context"
	"crypto/rand"
	"math/big"
	"time"
)

// Role kullanıcı rolüdür.
type Role string

const (
	// RoleAdmin tüm işlemlere yetkilidir.
	RoleAdmin Role = "yonetici"
	// RoleViewer yalnızca okuyabilir.
	RoleViewer Role = "izleyici"
)

// Valid rol bilinen değerlerden biri mi.
func (r Role) Valid() bool { return r == RoleAdmin || r == RoleViewer }

// User panel kullanıcısıdır.
type User struct {
	Username          string
	PasswordHash      string
	Role              Role
	Disabled          bool
	CreatedAt         time.Time
	PasswordChangedAt time.Time
	LastLogin         time.Time
	// TOTPSecret base32 (dolgusuz) TOTP sırrıdır; TOTPEnabled false iken boştur.
	TOTPSecret  string
	TOTPEnabled bool
	// TOTPRecovery kullanılmamış kurtarma kodlarının SHA-256 hex özetleridir.
	TOTPRecovery []string
}

// UserStore kullanıcıların kalıcı deposudur.
type UserStore interface {
	// ListUsers silinmemiş kullanıcıları döndürür.
	ListUsers(ctx context.Context) ([]User, error)
	PutUser(ctx context.Context, u User) error
	// DeleteUser kullanıcıyı siler (mezar taşı yazar).
	DeleteUser(ctx context.Context, username string) error
	TouchLogin(ctx context.Context, username string, at time.Time) error
}

const passwordAlphabet = "ABCDEFGHIJKLMNOPQRSTUVWXYZabcdefghijklmnopqrstuvwxyz0123456789"

// GeneratePassword crypto/rand ile [A-Za-z0-9] alfabesinden 16 karakterlik parola üretir.
func GeneratePassword() string {
	const n = 16
	max := big.NewInt(int64(len(passwordAlphabet)))
	out := make([]byte, n)
	for i := range out {
		v, err := rand.Int(rand.Reader, max)
		if err != nil {
			panic("crypto/rand okunamadı: " + err.Error())
		}
		out[i] = passwordAlphabet[v.Int64()]
	}
	return string(out)
}

// LastAdminViolation işlem sonrası etkin yönetici kalmayacaksa true döner.
// newRole boş ise rol değişmez; disable hedefi devre dışı bırakır, del siler.
func LastAdminViolation(users []User, target string, newRole Role, disable, del bool) bool {
	active := 0
	var tgt *User
	for i := range users {
		u := &users[i]
		if u.Username == target {
			tgt = u
		}
		if u.Role == RoleAdmin && !u.Disabled {
			active++
		}
	}
	if tgt == nil || tgt.Role != RoleAdmin || tgt.Disabled {
		return false
	}
	losesAdmin := del || disable || (newRole != "" && newRole != RoleAdmin)
	return losesAdmin && active <= 1
}
