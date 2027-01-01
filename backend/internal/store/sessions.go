package store

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/auth"
)

// SessionStore panel oturumlarını sessions tablosunda tutar; auth.SessionStore uygular.
type SessionStore struct{ conn driver.Conn }

var _ auth.SessionStore = (*SessionStore)(nil)

// NewSessionStore yazma yetkili bağlantıdan SessionStore üretir.
func NewSessionStore(conn driver.Conn) *SessionStore { return &SessionStore{conn} }

// LoadSessions süresi dolmamış ve kapatılmamış oturumları okur.
func (s *SessionStore) LoadSessions(ctx context.Context, now time.Time) ([]auth.SessionRecord, error) {
	rows, err := s.conn.Query(ctx, "SELECT hash, any(username), any(issued), any(expires), any(ip), any(user_agent) FROM sessions "+
		"WHERE expires > fromUnixTimestamp64Milli(?, 'UTC') GROUP BY hash HAVING max(dropped) = 0", now.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("oturumlar: %w", err)
	}
	defer rows.Close()
	var out []auth.SessionRecord
	for rows.Next() {
		var r auth.SessionRecord
		if err := rows.Scan(&r.Hash, &r.Username, &r.Issued, &r.Expires, &r.IP, &r.UserAgent); err != nil {
			return nil, fmt.Errorf("oturumlar: %w", err)
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// PutSessions açılan ve kapatılan oturumları yazar.
func (s *SessionStore) PutSessions(ctx context.Context, list []auth.SessionRecord) error {
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO sessions (hash, username, issued, expires, ip, user_agent, dropped)")
	if err != nil {
		return err
	}
	for _, r := range list {
		if err := b.Append(r.Hash, r.Username, toDB(r.Issued), toDB(r.Expires), r.IP, r.UserAgent, b2u(r.Dropped)); err != nil {
			_ = b.Abort()
			return err
		}
	}
	return b.Send()
}
