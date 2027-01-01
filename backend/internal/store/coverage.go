package store

import (
	"context"
	"fmt"
	"time"
)

// CoverageRow cihazın bir log ailesinden gönderdiği kayıt sayısı ve sonuncusunun saatidir.
type CoverageRow struct {
	Devid, Family string
	Count         uint64
	Last          time.Time
}

// Coverage from'dan beri cihaz başına hangi log ailelerinin geldiğini verir: tespitler bu ailelere dayanır,
// gelmeyen aile o tespitlerin kör olduğu anlamına gelir. Engellenen trafik hem traffic hem denied sayılır.
func (r *Reader) Coverage(ctx context.Context, from time.Time) ([]CoverageRow, error) {
	rows, err := r.conn.Query(ctx, `SELECT devid, arrayJoin(multiIf(
  type = 'traffic', if(action IN `+blockedActions+`, ['traffic', 'denied'], ['traffic']),
  type = 'utm' AND subtype IN `+attackSubtypes+`, ['threat'],
  type = 'utm' AND subtype = 'webfilter', ['web'],
  type = 'utm' AND subtype = 'dns', ['dns'],
  type = 'event' AND subtype = 'vpn', ['vpn'],
  type = 'event' AND subtype = 'system', ['system'], [])) AS fam, sum(cnt), max(hour)
FROM events_1h WHERE hour >= toDateTime(?, 'UTC') AND devid != '' GROUP BY devid, fam ORDER BY devid, fam`, from.Unix())
	if err != nil {
		return nil, fmt.Errorf("tespit kapsamı: %w", err)
	}
	defer rows.Close()
	var out []CoverageRow
	for rows.Next() {
		var c CoverageRow
		if err := rows.Scan(&c.Devid, &c.Family, &c.Count, &c.Last); err != nil {
			return nil, fmt.Errorf("tespit kapsamı tarama: %w", err)
		}
		c.Last = c.Last.UTC()
		out = append(out, c)
	}
	return out, rows.Err()
}
