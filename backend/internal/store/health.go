package store

import (
	"context"
	"fmt"
	"strconv"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// FlowPoint bir cihazın bir kovadaki log sayısı ve hata düzeyindeki sistem olayı sayısıdır.
type FlowPoint struct {
	Devid        string
	T            time.Time
	Logs, Errors uint64
}

// DeviceSpan bir cihazın aralıkta log gönderdiği ilk ve son kova ile aradaki sessiz dönemlerdir.
// Kapsanan süre [First, Last); her Gap [bitiş, yeniden başlangıç) biçimindedir, eskiden yeniye sıralı.
type DeviceSpan struct {
	Devid       string
	First, Last time.Time
	Gaps        [][2]time.Time
}

// flowTable dakikalık ya da saatlik özeti ve zaman kolonunu verir.
func flowTable(src query.Source) (table, col string, unit time.Duration) {
	if src == query.Hour {
		return "events_1h", "hour", time.Hour
	}
	return "events_1m", "minute", time.Minute
}

func flowWhere(f query.Filter, col string) (string, []any) {
	w, args := col+" >= toDateTime(?, 'UTC') AND "+col+" < toDateTime(?, 'UTC')", []any{f.From.Unix(), f.To.Unix()}
	if len(f.Devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, f.Devids)
	}
	return w, args
}

func seconds(d time.Duration) string { return strconv.FormatInt(int64(d/time.Second), 10) }

// DeviceFlow cihaz başına log akışıdır (src: Minute ya da Hour).
func (r *Reader) DeviceFlow(ctx context.Context, f query.Filter, src query.Source, step time.Duration) ([]FlowPoint, error) {
	table, col, unit := flowTable(src)
	w, args := flowWhere(f, col)
	rows, err := r.conn.Query(ctx, "SELECT devid, toStartOfInterval("+col+", INTERVAL "+seconds(max(step, unit))+" SECOND) AS t, sum(cnt), "+
		"sumIf(cnt, type = 'event' AND subtype = 'system' AND level IN ('error', 'critical', 'alert', 'emergency')) "+
		"FROM "+table+" WHERE "+w+" GROUP BY devid, t ORDER BY devid, t", args...)
	if err != nil {
		return nil, fmt.Errorf("cihaz akışı: %w", err)
	}
	defer rows.Close()
	var out []FlowPoint
	for rows.Next() {
		var p FlowPoint
		if err := rows.Scan(&p.Devid, &p.T, &p.Logs, &p.Errors); err != nil {
			return nil, err
		}
		p.T = p.T.UTC()
		out = append(out, p)
	}
	return out, rows.Err()
}

// DeviceSpans en az min süren sessiz dönemleri bulur. Aralığın başındaki ve sonundaki sessizlik
// First/Last'tan anlaşılır; hiç log göndermeyen cihaz listede yoktur.
func (r *Reader) DeviceSpans(ctx context.Context, f query.Filter, src query.Source, min time.Duration) ([]DeviceSpan, error) {
	table, col, unit := flowTable(src)
	w, args := flowWhere(f, col)
	rows, err := r.conn.Query(ctx, "WITH arraySort(groupUniqArray(toUnixTimestamp("+col+"))) AS s, "+
		"arrayFilter(i -> s[i + 1] - s[i] >= "+seconds(min+unit)+", range(1, length(s))) AS g "+
		"SELECT devid, s[1], s[-1], arrayMap(i -> s[i], g), arrayMap(i -> s[i + 1], g) FROM "+table+" WHERE "+w+" GROUP BY devid ORDER BY devid", args...)
	if err != nil {
		return nil, fmt.Errorf("sessiz dönemler: %w", err)
	}
	defer rows.Close()
	at := func(v uint32) time.Time { return time.Unix(int64(v), 0).UTC() }
	var out []DeviceSpan
	for rows.Next() {
		var d DeviceSpan
		var first, last uint32
		var from, to []uint32
		if err := rows.Scan(&d.Devid, &first, &last, &from, &to); err != nil {
			return nil, err
		}
		d.First, d.Last = at(first), at(last).Add(unit)
		for i := range from {
			d.Gaps = append(d.Gaps, [2]time.Time{at(from[i]).Add(unit), at(to[i])})
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

// PerfPoint FortiGate perf-stats kayıtlarının bir kovadaki özetidir. Last* kovadaki son kayıttır.
type PerfPoint struct {
	Devid                              string
	T, LastAt                          time.Time
	CPU, CPUMax, Mem, Sessions         float64
	LastCPU, LastMem, LastSess, Uptime float64
}

// DevicePerf işlemci, bellek ve oturum serisidir (ham loglardan). Palo Alto bu kaydı göndermez.
func (r *Reader) DevicePerf(ctx context.Context, f query.Filter, step time.Duration) ([]PerfPoint, error) {
	w, args := "type = 'event' AND action = 'perf-stats' AND "+tsRange, []any{f.From.UnixMilli(), f.To.UnixMilli()}
	if len(f.Devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, f.Devids)
	}
	num := func(k string) string { return "toFloat64OrZero(extra['" + k + "'])" }
	rows, err := r.conn.Query(ctx, "SELECT devid, toStartOfInterval(ts, INTERVAL "+seconds(step)+" SECOND) AS t, max(ts), "+
		"avg("+num("cpu")+"), max("+num("cpu")+"), avg("+num("mem")+"), avg("+num("totalsession")+"), "+
		"argMax("+num("cpu")+", ts), argMax("+num("mem")+", ts), argMax("+num("totalsession")+", ts), argMax("+num("sysuptime")+", ts) "+
		"FROM logs WHERE "+w+" GROUP BY devid, t ORDER BY devid, t", args...)
	if err != nil {
		return nil, fmt.Errorf("performans serisi: %w", err)
	}
	defer rows.Close()
	var out []PerfPoint
	for rows.Next() {
		var p PerfPoint
		if err := rows.Scan(&p.Devid, &p.T, &p.LastAt, &p.CPU, &p.CPUMax, &p.Mem, &p.Sessions, &p.LastCPU, &p.LastMem, &p.LastSess, &p.Uptime); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
