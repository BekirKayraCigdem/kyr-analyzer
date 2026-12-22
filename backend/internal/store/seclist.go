package store

import (
	"context"
	"fmt"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// SecurityItem izleme listesi (watch) ya da istisna (exception) kaydıdır. İstisnada boş Kind,
// Devid ve Value "hepsi" demektir.
type SecurityItem struct {
	ID, Type, Kind, Devid, Value, Note, CreatedBy string
	CreatedAt                                     time.Time
}

// SecurityListStore security_list tablosunu okur ve yazar.
type SecurityListStore struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

// NewSecurityListStore yazma yetkili bağlantıdan depo üretir.
func NewSecurityListStore(conn driver.Conn) *SecurityListStore { return &SecurityListStore{conn: conn} }

// List silinmemiş kayıtları en yeniden eskiye verir.
func (s *SecurityListStore) List(ctx context.Context) ([]SecurityItem, error) {
	rows, err := s.conn.Query(ctx, "SELECT id, type, kind, devid, value, note, created_by, created_at FROM security_list FINAL WHERE deleted = 0 ORDER BY created_at DESC, id")
	if err != nil {
		return nil, fmt.Errorf("güvenlik listesi: %w", err)
	}
	defer rows.Close()
	out := []SecurityItem{}
	for rows.Next() {
		var i SecurityItem
		if err := rows.Scan(&i.ID, &i.Type, &i.Kind, &i.Devid, &i.Value, &i.Note, &i.CreatedBy, &i.CreatedAt); err != nil {
			return nil, fmt.Errorf("güvenlik listesi tarama: %w", err)
		}
		i.CreatedAt = i.CreatedAt.UTC()
		out = append(out, i)
	}
	return out, rows.Err()
}

// Put kayıtları yazar.
func (s *SecurityListStore) Put(ctx context.Context, items ...SecurityItem) error {
	return s.write(ctx, 0, items)
}

// Delete kaydın mezar taşını yazar.
func (s *SecurityListStore) Delete(ctx context.Context, item SecurityItem) error {
	return s.write(ctx, 1, []SecurityItem{item})
}

func (s *SecurityListStore) write(ctx context.Context, deleted uint8, items []SecurityItem) error {
	if len(items) == 0 {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO security_list (id, type, kind, devid, value, note, created_by, created_at, deleted, updated_at)")
	if err != nil {
		return fmt.Errorf("güvenlik listesi yazma: %w", err)
	}
	for _, i := range items {
		if err := b.Append(i.ID, i.Type, i.Kind, i.Devid, i.Value, i.Note, i.CreatedBy, i.CreatedAt, deleted, t); err != nil {
			_ = b.Abort()
			return fmt.Errorf("güvenlik listesi satırı: %w", err)
		}
	}
	return b.Send()
}
