package store

import (
	"context"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/auth"
)

// UserStore users tablosunu yazıcı bağlantıyla okur ve yazar; auth.UserStore uygular.
type UserStore struct {
	conn driver.Conn
	wmu  sync.Mutex // tüm yazımları (oku-değiştir-yaz dahil) sıralar
	mu   sync.Mutex
	last time.Time
}

var _ auth.UserStore = (*UserStore)(nil)

// NewUserStore bağlantıdan UserStore üretir.
func NewUserStore(conn driver.Conn) *UserStore { return &UserStore{conn: conn} }

// next kesin artan updated_at üretir (ReplacingMergeTree eşit sürümde belirsiz seçer).
func (s *UserStore) next() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	return t
}

// DateTime64 sıfır Go zamanını (yıl 1) taşıyamaz; sıfır zaman unix epoch olarak saklanır.
func toDB(t time.Time) time.Time {
	if t.IsZero() {
		return time.Unix(0, 0).UTC()
	}
	return t.UTC().Truncate(time.Millisecond)
}

func fromDB(t time.Time) time.Time {
	if t.UnixMilli() == 0 {
		return time.Time{}
	}
	return t.UTC()
}

type userRow struct {
	auth.User
	deleted bool
}

const userCols = "username, password_hash, toString(role), disabled, deleted, created_at, password_changed_at, last_login, totp_secret, totp_enabled, totp_recovery"

func (s *UserStore) read(ctx context.Context, where string, args ...any) ([]userRow, error) {
	rows, err := s.conn.Query(ctx, "SELECT "+userCols+" FROM users FINAL "+where+" ORDER BY username", args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []userRow
	for rows.Next() {
		var (
			r            userRow
			role         string
			dis, del     uint8
			cr, pw, last time.Time
			tenabled     uint8
		)
		if err := rows.Scan(&r.Username, &r.PasswordHash, &role, &dis, &del, &cr, &pw, &last, &r.TOTPSecret, &tenabled, &r.TOTPRecovery); err != nil {
			return nil, err
		}
		r.Role, r.Disabled, r.deleted, r.TOTPEnabled = auth.Role(role), dis != 0, del != 0, tenabled != 0
		r.CreatedAt, r.PasswordChangedAt, r.LastLogin = fromDB(cr), fromDB(pw), fromDB(last)
		out = append(out, r)
	}
	return out, rows.Err()
}

// ListUsers silinmemiş kullanıcıları kullanıcı adına göre sıralı döndürür.
func (s *UserStore) ListUsers(ctx context.Context) ([]auth.User, error) {
	rows, err := s.read(ctx, "WHERE deleted = 0")
	if err != nil {
		return nil, err
	}
	out := make([]auth.User, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.User)
	}
	return out, nil
}

func b2u(b bool) uint8 {
	if b {
		return 1
	}
	return 0
}

func (s *UserStore) insert(ctx context.Context, u auth.User, deleted bool) error {
	batch, err := s.conn.PrepareBatch(ctx, "INSERT INTO users (username, password_hash, role, disabled, deleted, created_at, updated_at, password_changed_at, last_login, totp_secret, totp_enabled, totp_recovery)")
	if err != nil {
		return err
	}
	created := u.CreatedAt
	if created.IsZero() {
		created = time.Now()
	}
	recovery := u.TOTPRecovery
	if recovery == nil {
		recovery = []string{}
	}
	if err := batch.Append(u.Username, u.PasswordHash, string(u.Role), b2u(u.Disabled), b2u(deleted),
		toDB(created), s.next(), toDB(u.PasswordChangedAt), toDB(u.LastLogin),
		u.TOTPSecret, b2u(u.TOTPEnabled), recovery); err != nil {
		_ = batch.Abort()
		return err
	}
	return batch.Send()
}

// PutUser kullanıcının tüm alanlarını yeni bir sürüm olarak yazar.
func (s *UserStore) PutUser(ctx context.Context, u auth.User) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return s.insert(ctx, u, false)
}

// DeleteUser deleted=1 satırı yazar; mevcut alanlar korunur.
func (s *UserStore) DeleteUser(ctx context.Context, username string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	rows, err := s.read(ctx, "WHERE username = ?", username)
	if err != nil {
		return err
	}
	if len(rows) == 0 {
		return nil
	}
	return s.insert(ctx, rows[0].User, true)
}

// TouchLogin son giriş zamanını, diğer alanları koruyarak yeni sürümle yazar.
func (s *UserStore) TouchLogin(ctx context.Context, username string, at time.Time) error {
	// Yazım kilidi altında güncel (FINAL) durumdan okunur; böylece eşzamanlı bir
	// devre dışı bırakma/silme/parola sıfırlama geri alınmaz. Silinmiş ya da yoksa yazılmaz.
	s.wmu.Lock()
	defer s.wmu.Unlock()
	rows, err := s.read(ctx, "WHERE username = ?", username)
	if err != nil {
		return err
	}
	if len(rows) == 0 || rows[0].deleted {
		return nil
	}
	u := rows[0].User
	u.LastLogin = at
	return s.insert(ctx, u, false)
}
