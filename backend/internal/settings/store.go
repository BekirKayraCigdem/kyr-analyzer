package settings

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"sync"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// AppliedPrefix uygulanan değerlerin settings tablosundaki anahtar önekidir.
const AppliedPrefix = "_applied."

type Store struct {
	conn driver.Conn
	mu   sync.Mutex
	last time.Time
}

func NewStore(conn driver.Conn) *Store { return &Store{conn: conn} }

// next bu Store için kesin artan bir updated_at üretir (ReplacingMergeTree
// aynı updated_at'te yazılanlar arasında belirsiz seçim yapar). Yalnız Store
// örneği başına garanti verir; API ve collector aynı ms'de yazarsa eşitlik mümkündür.
func (s *Store) next() time.Time {
	s.mu.Lock()
	defer s.mu.Unlock()
	t := time.Now().UTC().Truncate(time.Millisecond)
	if !t.After(s.last) {
		t = s.last.Add(time.Millisecond)
	}
	s.last = t
	return t
}

// Load kayıtlı ayarları FINAL ile okur ve varsayılanlarla birleştirir.
// Bilinmeyen anahtarlar (_applied.* dahil) ve çözülemeyen değerler atlanır.
func (s *Store) Load(ctx context.Context) (Values, error) {
	rows, err := s.conn.Query(ctx, "SELECT key, value FROM settings FINAL")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	stored := Values{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		if _, ok := Lookup(k); !ok {
			continue
		}
		val, err := Normalize(k, json.RawMessage(v))
		if err != nil {
			slog.Warn("ayar değeri geçersiz, varsayılan kullanılıyor", "key", k, "error", err)
			continue
		}
		stored[k] = val
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	return Merge(Defaults(), stored), nil
}

// Applied uygulanmış değerleri döner; anahtarlardaki _applied. öneki atılır.
func (s *Store) Applied(ctx context.Context) (map[string]string, error) {
	rows, err := s.conn.Query(ctx, "SELECT key, value FROM settings FINAL WHERE startsWith(key, ?)", AppliedPrefix)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var k, v string
		if err := rows.Scan(&k, &v); err != nil {
			return nil, err
		}
		out[strings.TrimPrefix(k, AppliedPrefix)] = v
	}
	return out, rows.Err()
}

// Put değerleri (Normalize'ın döndüğü tiplerde) tek INSERT ile yazar; hepsi
// aynı updated_at'i taşır. Bilinmeyen anahtar ya da geçersiz değer varsa
// hiçbir şey yazılmaz.
func (s *Store) Put(ctx context.Context, changes map[string]any) error {
	rows := make(map[string]string, len(changes))
	for k, v := range changes {
		b, err := json.Marshal(v)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		norm, err := Normalize(k, b)
		if err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		if b, err = json.Marshal(norm); err != nil {
			return fmt.Errorf("%s: %w", k, err)
		}
		rows[k] = string(b)
	}
	return s.insert(ctx, rows)
}

// MarkApplied bir ayarın uygulanan değerini _applied.<key> olarak yazar.
func (s *Store) MarkApplied(ctx context.Context, key, value string) error {
	return s.insert(ctx, map[string]string{AppliedPrefix + key: value})
}

func (s *Store) insert(ctx context.Context, rows map[string]string) error {
	if len(rows) == 0 {
		return nil
	}
	batch, err := s.conn.PrepareBatch(ctx, "INSERT INTO settings (key, value, updated_at)")
	if err != nil {
		return err
	}
	ts := s.next()
	for k, v := range rows {
		if err := batch.Append(k, v, ts); err != nil {
			_ = batch.Abort()
			return err
		}
	}
	return batch.Send()
}
