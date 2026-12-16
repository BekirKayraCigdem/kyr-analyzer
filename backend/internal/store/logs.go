package store

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strconv"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"kyr-analyzer/backend/internal/query"
)

// LogQuery log arama isteğidir. Limit 1–500 (0 → 100); Columns boşsa
// defaultLogColumns kullanılır.
type LogQuery struct {
	Filter  query.Filter
	Limit   int
	Cursor  string
	Columns []string
}

// LogPage bir sayfa sonucudur; her satırda "id" ve "ts" (unix ms) vardır.
// Next son satırın id'sidir; sonuç Limit'ten azsa "" olur.
type LogPage struct {
	Rows []map[string]any
	Next string
}

const (
	defaultLogLimit = 100
	maxLogLimit     = 500
	// rowHash satır kimliğinin ikinci yarısıdır (tabloda benzersiz anahtar yok).
	rowHash = "cityHash64(devid, received_at, logid, sessionid, raw)"
)

var defaultLogColumns = strings.Fields("ts devname vd type subtype level action srcip srcport dstip dstport service app msg")

// logColKinds allowlist'tir (docs/schema/logs-columns.md eksi extra/raw) ve
// kolonun Go tipini belirler; SQL'e yalnızca buradaki adlar gömülür.
var logColKinds = map[string]string{}

func init() {
	for _, n := range strings.Fields("ts received_at") {
		logColKinds[n] = "time"
	}
	for n := range ipCols {
		logColKinds[n] = "ip"
	}
	for n, bits := range uintCols {
		logColKinds[n] = "u" + strconv.Itoa(bits)
	}
	for _, n := range strings.Fields("crscore craction duration") {
		logColKinds[n] = "u32"
	}
	for _, n := range strings.Fields("sentbyte rcvdbyte sentpkt rcvdpkt sentdelta rcvddelta") {
		logColKinds[n] = "u64"
	}
	for _, n := range strings.Fields(`devid devname vd logid type subtype level action policyname poluuid service
		srcintf dstintf srcintfrole dstintfrole srccountry dstcountry app appcat user hostname url attack severity
		virus crlevel msg trandisp transport`) {
		logColKinds[n] = "str"
	}
}

// logColumns istenen kolonları doğrular; "ts" her zaman ilk sıradadır.
func logColumns(req []string) ([]string, error) {
	if len(req) == 0 {
		req = defaultLogColumns
	}
	cols := []string{"ts"}
	seen := map[string]bool{"ts": true}
	for _, c := range req {
		if _, ok := colKind(c); !ok {
			return nil, &query.Error{Msg: fmt.Sprintf("geçersiz kolon: %q", c)}
		}
		if !seen[c] {
			seen[c] = true
			cols = append(cols, c)
		}
	}
	return cols, nil
}

// scanDest kolon türüne uygun tarama hedefi üretir; conv ham değeri API
// değerine çevirir.
func scanDest(kind string) (dest any, conv func() any) {
	switch kind {
	case "time":
		var v time.Time
		return &v, func() any { return v.UnixMilli() }
	case "ip":
		var v netip.Addr
		return &v, func() any { return ipString(v) }
	case "u8":
		var v uint8
		return &v, func() any { return v }
	case "u16":
		var v uint16
		return &v, func() any { return v }
	case "u32":
		var v uint32
		return &v, func() any { return v }
	case "u64":
		var v uint64
		return &v, func() any { return v }
	case "map":
		var v map[string]string
		return &v, func() any {
			if v == nil {
				return map[string]string{}
			}
			return v
		}
	}
	var v string
	return &v, func() any { return v }
}

// parseRowID "<ts_ms>-<16 küçük hex>" biçimini katı biçimde çözer.
func parseRowID(id string) (ms int64, h uint64, err error) {
	bad := &query.Error{Msg: "geçersiz kimlik"}
	i := strings.IndexByte(id, '-')
	if i <= 0 || len(id)-i-1 != 16 {
		return 0, 0, bad
	}
	for _, c := range id[:i] {
		if c < '0' || c > '9' {
			return 0, 0, bad
		}
	}
	for _, c := range id[i+1:] {
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return 0, 0, bad
		}
	}
	ms, err1 := strconv.ParseInt(id[:i], 10, 64)
	h, err2 := strconv.ParseUint(id[i+1:], 16, 64)
	if err1 != nil || err2 != nil {
		return 0, 0, bad
	}
	return ms, h, nil
}

func rowID(ms int64, h uint64) string {
	return fmt.Sprintf("%d-%016x", ms, h)
}

// SearchLogs filtreye uyan logları (unparsed dahil) ts azalan, h azalan
// sırada keyset sayfalamayla döndürür.
func (r *Reader) SearchLogs(ctx context.Context, q LogQuery) (LogPage, error) {
	limit := q.Limit
	if limit == 0 {
		limit = defaultLogLimit
	}
	if limit < 1 || limit > maxLogLimit {
		return LogPage{}, &query.Error{Msg: "limit 1 ile 500 arasında olmalı"}
	}
	cols, err := logColumns(q.Columns)
	if err != nil {
		return LogPage{}, err
	}
	var curTs int64
	var curH uint64
	if q.Cursor != "" {
		if curTs, curH, err = parseRowID(q.Cursor); err != nil {
			return LogPage{}, &query.Error{Msg: "geçersiz imleç"}
		}
	}
	where, args, err := buildWhere(q.Filter, query.Raw, false)
	if err != nil {
		return LogPage{}, err
	}
	lim := strconv.Itoa(limit)

	// Faz 1: yalnızca ts ile en az `limit` aday sağlayan alt sınır T.
	w1, a1 := where, append([]any(nil), args...)
	if q.Cursor != "" {
		w1 += " AND ts < fromUnixTimestamp64Milli(?, 'UTC')"
		a1 = append(a1, curTs)
	}
	rows, err := r.conn.Query(ctx, "SELECT toUnixTimestamp64Milli(ts) FROM logs WHERE "+w1+" ORDER BY ts DESC LIMIT "+lim, a1...)
	if err != nil {
		return LogPage{}, fmt.Errorf("log arama (faz 1): %w", err)
	}
	var phase1 []int64
	for rows.Next() {
		var ms int64
		if err := rows.Scan(&ms); err != nil {
			_ = rows.Close()
			return LogPage{}, fmt.Errorf("log arama (faz 1) tarama: %w", err)
		}
		phase1 = append(phase1, ms)
	}
	if err := rows.Err(); err != nil {
		_ = rows.Close()
		return LogPage{}, fmt.Errorf("log arama (faz 1): %w", err)
	}
	_ = rows.Close()

	// Faz 2: küçük dilimde h hesaplanır ve tam sıralama yapılır.
	w2, a2 := where, append([]any(nil), args...)
	if len(phase1) == limit {
		w2 += " AND ts >= fromUnixTimestamp64Milli(?, 'UTC')"
		a2 = append(a2, phase1[limit-1])
	}
	if q.Cursor != "" {
		w2 += " AND (ts < fromUnixTimestamp64Milli(?, 'UTC') OR (ts = fromUnixTimestamp64Milli(?, 'UTC') AND " + rowHash + " < ?))"
		a2 = append(a2, curTs, curTs, curH)
	}
	sql := "SELECT " + selectExprs(cols) + ", " + rowHash + " AS h FROM logs WHERE " + w2 +
		" ORDER BY ts DESC, h DESC LIMIT " + lim
	out, err := r.queryRows(ctx, sql, a2, cols, nil)
	if err != nil {
		return LogPage{}, err
	}
	page := LogPage{Rows: out}
	if len(out) == limit {
		page.Next = out[len(out)-1]["id"].(string)
	}
	return page, nil
}

// queryRows cols kolonlarını (ardından h) tarar ve "id" ekler. extra
// verilirse (GetLog) sondaki extra/raw kolonları da taranır.
func (r *Reader) queryRows(ctx context.Context, sql string, args []any, cols []string, extra []string) ([]map[string]any, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("log sorgusu: %w", err)
	}
	defer rows.Close()
	names := append(append([]string(nil), cols...), extra...)
	var out []map[string]any
	for rows.Next() {
		dests := make([]any, 0, len(names)+1)
		convs := make([]func() any, 0, len(names))
		for _, c := range names {
			kind, _ := colKind(c)
			switch c {
			case "extra":
				kind = "map"
			case "raw":
				kind = "str"
			}
			d, cv := scanDest(kind)
			dests, convs = append(dests, d), append(convs, cv)
		}
		var h uint64
		dests = append(dests, &h)
		if err := rows.Scan(dests...); err != nil {
			return nil, fmt.Errorf("log tarama: %w", err)
		}
		m := make(map[string]any, len(names)+1)
		for i, c := range names {
			m[c] = convs[i]()
		}
		m["id"] = rowID(m["ts"].(int64), h)
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("log sorgusu: %w", err)
	}
	return out, nil
}

// CountLogs süzgece uyan satır sayısını verir (SearchLogs ile aynı WHERE). 5 sn sınırı aşılırsa
// (ClickHouse 159 TIMEOUT_EXCEEDED) ok=false ve hata nil döner.
func (r *Reader) CountLogs(ctx context.Context, f query.Filter) (uint64, bool, error) {
	where, args, err := buildWhere(f, query.Raw, false)
	if err != nil {
		return 0, false, err
	}
	var n uint64
	if err := r.conn.QueryRow(ctx, "SELECT count() FROM logs WHERE "+where+" SETTINGS max_execution_time = 5", args...).Scan(&n); err != nil {
		var ex *clickhouse.Exception
		if errors.As(err, &ex) && ex.Code == 159 {
			return 0, false, nil
		}
		return 0, false, fmt.Errorf("log sayımı: %w", err)
	}
	return n, true, nil
}

// GetLog tek satırı tüm kolonlar, extra ve raw ile döndürür.
func (r *Reader) GetLog(ctx context.Context, id string) (map[string]any, bool, error) {
	ms, h, err := parseRowID(id)
	if err != nil {
		return nil, false, err
	}
	cols := []string{"ts"}
	for c := range logColKinds {
		if c != "ts" {
			cols = append(cols, c)
		}
	}
	sql := "SELECT " + strings.Join(append(append([]string(nil), cols...), "extra", "raw"), ", ") + ", " + rowHash + " AS h" +
		" FROM logs WHERE ts = fromUnixTimestamp64Milli(?, 'UTC') AND " + rowHash + " = ? LIMIT 1"
	out, err := r.queryRows(ctx, sql, []any{ms, h}, cols, []string{"extra", "raw"})
	if err != nil {
		return nil, false, err
	}
	if len(out) == 0 {
		return nil, false, nil
	}
	return out[0], true, nil
}
