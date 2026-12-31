package store

import (
	"context"
	"fmt"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// PostureDay bir günün güvenlik puanıdır. Devid boşsa bütün cihazların ortak puanı.
type PostureDay struct {
	Day   string // YYYY-AA-GG
	Devid string
	Score int
}

// PostureStore posture_1d tablosunu okur ve yazar.
type PostureStore struct{ conn driver.Conn }

// NewPostureStore yazma yetkili bağlantıdan depo üretir.
func NewPostureStore(conn driver.Conn) *PostureStore { return &PostureStore{conn: conn} }

// Put günün puanlarını yazar; aynı günün son yazımı geçerlidir.
func (s *PostureStore) Put(ctx context.Context, list []PostureDay, now time.Time) error {
	if len(list) == 0 {
		return nil
	}
	b, err := s.conn.PrepareBatch(ctx, "INSERT INTO posture_1d (day, devid, score, updated_at)")
	if err != nil {
		return fmt.Errorf("puan yazma: %w", err)
	}
	for _, d := range list {
		if err := b.Append(d.Day, d.Devid, uint8(d.Score), now.UTC()); err != nil {
			_ = b.Abort()
			return fmt.Errorf("puan satırı: %w", err)
		}
	}
	return b.Send()
}

// History fromDay (YYYY-AA-GG) ve sonrasının puanlarını eskiden yeniye verir.
func (s *PostureStore) History(ctx context.Context, devid, fromDay string) ([]PostureDay, error) {
	rows, err := s.conn.Query(ctx, "SELECT toString(day) AS d, devid, score FROM posture_1d FINAL WHERE devid = ? AND day >= toDate(?) ORDER BY day", devid, fromDay)
	if err != nil {
		return nil, fmt.Errorf("puan geçmişi: %w", err)
	}
	defer rows.Close()
	var out []PostureDay
	for rows.Next() {
		var d PostureDay
		var n uint8
		if err := rows.Scan(&d.Day, &d.Devid, &n); err != nil {
			return nil, fmt.Errorf("puan tarama: %w", err)
		}
		d.Score = int(n)
		out = append(out, d)
	}
	return out, rows.Err()
}
