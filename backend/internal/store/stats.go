package store

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// Summary seçili aralığın özet sayaçlarıdır.
type Summary struct {
	Logs, Sessions, SentBytes, RcvdBytes, Blocked, Threats uint64
	EPS                                                    float64
}

// aggregates kaynağa göre (logs, sessions, sent, rcvd, blocked, threats) ifadeleri.
func aggregates(src query.Source) (table, sel string) {
	switch src {
	case query.Minute:
		table = "events_1m"
	case query.Hour:
		table = "events_1h"
	default:
		return "logs", `count(), countIf(logid != '0000000020'), sum(sentdelta), sum(rcvddelta),
countIf(action IN ` + blockedActions + `), countIf(type = 'utm')`
	}
	return table, `sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes),
sumIf(cnt, action IN ` + blockedActions + `), sumIf(cnt, type = 'utm')`
}

// Summary özet sayaçları verilen kaynaktan okur. Rollup kaynakları için
// çağıran Filter'ı query.Snap ile hizalamış olmalıdır.
func (r *Reader) Summary(ctx context.Context, f query.Filter, src query.Source) (Summary, error) {
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return Summary{}, err
	}
	table, sel := aggregates(src)
	var s Summary
	err = r.conn.QueryRow(ctx, "SELECT "+sel+" FROM "+table+" WHERE "+where, args...).
		Scan(&s.Logs, &s.Sessions, &s.SentBytes, &s.RcvdBytes, &s.Blocked, &s.Threats)
	if err != nil {
		return Summary{}, fmt.Errorf("özet sorgusu: %w", err)
	}
	if d := f.To.Sub(f.From).Seconds(); d > 0 {
		s.EPS = float64(s.Logs) / d
	}
	return s, nil
}

// SeriesPoint bir zaman kovasının (ve grup anahtarının) sayaçlarıdır.
type SeriesPoint struct {
	T                                    time.Time
	Key                                  string
	Logs, Sessions, SentBytes, RcvdBytes uint64
}

// groupCols izinli group değerleri → kolon adı.
var groupCols = map[string]string{"": "", "action": "action", "type": "type", "devid": "devid"}

// Timeseries verisi olan kovaları T artan sırada döndürür.
func (r *Reader) Timeseries(ctx context.Context, f query.Filter, src query.Source, step time.Duration, group string) ([]SeriesPoint, error) {
	gcol, ok := groupCols[group]
	if !ok {
		return nil, &query.Error{Msg: "geçersiz group değeri"}
	}
	secs := int64(step / time.Second)
	if secs < 1 {
		return nil, fmt.Errorf("store: step en az 1 sn olmalı: %s", step)
	}
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return nil, err
	}
	key := "''"
	if gcol != "" {
		key = "toString(" + gcol + ")"
	}
	table, sel := "logs", "count(), countIf(logid != '0000000020'), sum(sentdelta), sum(rcvddelta)"
	switch src {
	case query.Minute:
		table, sel = "events_1m", "sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes)"
	case query.Hour:
		table, sel = "events_1h", "sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes)"
	}
	sql := "SELECT toStartOfInterval(" + timeCol(src) + ", INTERVAL " + strconv.FormatInt(secs, 10) +
		" SECOND) AS t, " + key + " AS k, " + sel + " FROM " + table + " WHERE " + where + " GROUP BY t, k ORDER BY t, k"
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("seri sorgusu: %w", err)
	}
	defer rows.Close()
	var out []SeriesPoint
	for rows.Next() {
		var p SeriesPoint
		if err := rows.Scan(&p.T, &p.Key, &p.Logs, &p.Sessions, &p.SentBytes, &p.RcvdBytes); err != nil {
			return nil, fmt.Errorf("seri tarama: %w", err)
		}
		p.T = p.T.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}
