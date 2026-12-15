package store

import (
	"context"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// PrefStore user_prefs tablosunu (kullanıcı başına anahtar/değer tercihleri) okur ve yazar.
type PrefStore struct {
	conn driver.Conn
	wmu  sync.Mutex // tüm yazımları sıralar; updated_at çakışmasını önler
	last time.Time
}

// NewPrefStore bağlantıdan PrefStore üretir.
func NewPrefStore(conn driver.Conn) *PrefStore { return &PrefStore{conn: conn} }

// next kesin artan updated_at üretir (ReplacingMergeTree eşit sürümde belirsiz seçer).
// Yalnızca wmu altında çağrılır.
func (s *PrefStore) next() time.Time {
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	return t
}

// Get silinmemiş tercihi okur; yoksa found=false döner.
func (s *PrefStore) Get(ctx context.Context, username, key string) (string, bool, error) {
	rows, err := s.conn.Query(ctx,
		"SELECT value FROM user_prefs FINAL WHERE username = ? AND key = ? AND deleted = 0", username, key)
	if err != nil {
		return "", false, err
	}
	defer rows.Close()
	if !rows.Next() {
		return "", false, rows.Err()
	}
	var v string
	if err := rows.Scan(&v); err != nil {
		return "", false, err
	}
	return v, true, rows.Err()
}

type prefRow struct {
	key, value string
	deleted    uint8
}

func (s *PrefStore) insert(ctx context.Context, username string, rows []prefRow) error {
	batch, err := s.conn.PrepareBatch(ctx, "INSERT INTO user_prefs (username, key, value, deleted, updated_at)")
	if err != nil {
		return err
	}
	for _, r := range rows {
		if err := batch.Append(username, r.key, r.value, r.deleted, s.next()); err != nil {
			_ = batch.Abort()
			return err
		}
	}
	return batch.Send()
}

// Put tercihi yeni bir sürüm olarak yazar (silinmişse geri getirir).
func (s *PrefStore) Put(ctx context.Context, username, key, value string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return s.insert(ctx, username, []prefRow{{key: key, value: value}})
}

// Delete deleted=1 satırı (mezar taşı) yazar.
func (s *PrefStore) Delete(ctx context.Context, username, key string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	return s.insert(ctx, username, []prefRow{{key: key, deleted: 1}})
}

// DeleteUser kullanıcının silinmemiş tüm anahtarlarına mezar taşı yazar.
func (s *PrefStore) DeleteUser(ctx context.Context, username string) error {
	s.wmu.Lock()
	defer s.wmu.Unlock()
	rows, err := s.conn.Query(ctx, "SELECT key FROM user_prefs FINAL WHERE username = ? AND deleted = 0", username)
	if err != nil {
		return err
	}
	var tombs []prefRow
	for rows.Next() {
		var k string
		if err := rows.Scan(&k); err != nil {
			rows.Close()
			return err
		}
		tombs = append(tombs, prefRow{key: k, deleted: 1})
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	if len(tombs) == 0 {
		return nil
	}
	return s.insert(ctx, username, tombs)
}
