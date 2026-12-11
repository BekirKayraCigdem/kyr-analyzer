package store

import (
	"context"
	"errors"
	"net/netip"
	"reflect"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

// seedLogSearch 7 satır yazar: ilk üçü aynı ts'ye sahiptir (keyset eşitlik dalı).
func seedLogSearch(t *testing.T, conn driver.Conn) (time.Time, query.Filter) {
	t.Helper()
	base := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	ip := netip.MustParseAddr
	mk := func(off time.Duration, sid uint64, action, msg string) model.Log {
		return model.Log{
			Ts: base.Add(off), ReceivedAt: base.Add(off),
			DevID: "FGTA", DevName: "fw-a", VD: "root", LogID: "0000000013", Type: "traffic", Subtype: "forward",
			Level: "notice", Action: action, SessionID: sid, Msg: msg,
			SrcIP: ip("192.168.1.10"), DstIP: ip("8.8.8.8"), SrcPort: 1234, DstPort: 443,
			Raw:   "devid=FGTA action=" + action + " sid=" + string(rune('a'+sid)),
			Extra: map[string]string{"k": "v"},
		}
	}
	logs := []model.Log{
		mk(1*time.Minute, 1, "accept", "one"),
		mk(2*time.Minute, 2, "deny", "two"),
		mk(10*time.Minute, 3, "accept", "same-a"),
		mk(10*time.Minute, 4, "accept", "same-b"),
		mk(10*time.Minute, 5, "deny", "same-c"),
		mk(20*time.Minute, 6, "accept", "100% sure 'quoted'"),
		{Ts: base.Add(30 * time.Minute), ReceivedAt: base.Add(30 * time.Minute), DevID: "FGTA", Type: "unparsed", Raw: "garbage needle-xyz"},
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	return base, query.Filter{From: base, To: base.Add(time.Hour)}
}

func TestSearchLogs_Pagination(t *testing.T) {
	conn, ctx := migrated(t)
	_, f := seedLogSearch(t, conn)
	r := NewReader(conn)

	var ids []string
	var tss []int64
	cursor := ""
	var sizes []int
	for i := 0; i < 5; i++ {
		p, err := r.SearchLogs(ctx, LogQuery{Filter: f, Limit: 3, Cursor: cursor})
		if err != nil {
			t.Fatal(err)
		}
		sizes = append(sizes, len(p.Rows))
		for _, row := range p.Rows {
			ids = append(ids, row["id"].(string))
			tss = append(tss, row["ts"].(int64))
		}
		cursor = p.Next
		if cursor == "" {
			break
		}
	}
	if len(sizes) != 3 || sizes[0] != 3 || sizes[1] != 3 || sizes[2] != 1 {
		t.Fatalf("sayfa boyutları = %v, want [3 3 1]", sizes)
	}
	if cursor != "" {
		t.Fatalf("son sayfada Next = %q", cursor)
	}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			t.Fatalf("yinelenen id %s", id)
		}
		seen[id] = true
	}
	if len(ids) != 7 {
		t.Fatalf("toplam %d, want 7", len(ids))
	}
	if !sort.SliceIsSorted(tss, func(i, j int) bool { return tss[i] > tss[j] }) {
		t.Fatalf("ts azalan değil: %v", tss)
	}
}

func TestSearchLogs_QAndFields(t *testing.T) {
	conn, ctx := migrated(t)
	_, f := seedLogSearch(t, conn)
	r := NewReader(conn)
	count := func(f query.Filter) int {
		t.Helper()
		p, err := r.SearchLogs(ctx, LogQuery{Filter: f, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		return len(p.Rows)
	}

	g := f
	g.Q = "' OR 1=1 --"
	if n := count(g); n != 0 {
		t.Errorf("enjeksiyon Q: %d satır", n)
	}
	g.Q = "100% sure 'quoted'"
	if n := count(g); n != 1 {
		t.Errorf("tırnak/%% Q: %d satır, want 1", n)
	}
	// Ters bölü: q ve alan değerinde kaçışlanmalı (regresyon koruması).
	bs := model.Log{
		Ts: f.From.Add(40 * time.Minute), ReceivedAt: f.From.Add(40 * time.Minute),
		DevID: "FGTA", VD: "root", Type: "traffic", Subtype: "forward", Action: "accept",
		SessionID: 99, Msg: `C:\temp\x`, User: `user:a\b`, Raw: "devid=FGTA backslash-row",
	}
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{bs}); err != nil {
		t.Fatal(err)
	}
	g = f
	g.Q = `C:\temp\x`
	if n := count(g); n != 1 {
		t.Errorf("ters bölü Q: %d satır, want 1", n)
	}
	g.Q = `C:\temp\y`
	if n := count(g); n != 0 {
		t.Errorf("ters bölü Q (eşleşmez): %d satır, want 0", n)
	}
	g = f
	g.Fields = []query.FieldCond{{Field: "user", Values: []string{`user:a\b`}}}
	if n := count(g); n != 1 {
		t.Errorf("ters bölü alan değeri: %d satır, want 1", n)
	}
	g.Fields = []query.FieldCond{{Field: "user", Negate: true, Values: []string{`user:a\b`}}}
	if n := count(g); n != 7 {
		t.Errorf("ters bölü alan != : %d satır, want 7", n)
	}
	g = f
	g.Fields = []query.FieldCond{{Field: "action", Negate: true, Values: []string{"accept"}}}
	// deny x2 + unparsed (action boş, accept değil) = 3
	if n := count(g); n != 3 {
		t.Errorf("action!=accept: %d satır, want 3", n)
	}
	g = f
	g.Q = "needle-xyz"
	p, err := r.SearchLogs(ctx, LogQuery{Filter: g})
	if err != nil || len(p.Rows) != 1 {
		t.Fatalf("unparsed Q: %v %v", p.Rows, err)
	}
}

func TestSearchLogs_QTurkishCase(t *testing.T) {
	conn, ctx := migrated(t)
	base := time.Now().UTC().Truncate(time.Hour).Add(-2 * time.Hour)
	l := model.Log{
		Ts: base.Add(time.Minute), ReceivedAt: base.Add(time.Minute),
		DevID: "FGTA", VD: "root", Type: "traffic", Subtype: "forward", Action: "deny",
		SessionID: 1, Msg: "ŞUBE politika DENY", Raw: "devid=FGTA sid=tr",
	}
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{l}); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Filter{From: base, To: base.Add(time.Hour)}
	for _, c := range []struct {
		q    string
		want int
	}{
		{"şube", 1}, {"ŞUBE", 1}, {"deny", 1}, {"xyz", 0},
	} {
		g := f
		g.Q = c.q
		p, err := r.SearchLogs(ctx, LogQuery{Filter: g, Limit: 100})
		if err != nil {
			t.Fatal(err)
		}
		if len(p.Rows) != c.want {
			t.Errorf("Q=%q: %d satır, want %d", c.q, len(p.Rows), c.want)
		}
	}
}

func TestSearchLogs_Columns(t *testing.T) {
	conn, ctx := migrated(t)
	_, f := seedLogSearch(t, conn)
	r := NewReader(conn)

	p, err := r.SearchLogs(ctx, LogQuery{Filter: f, Columns: []string{"srcip", "dstport"}, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	row := p.Rows[0]
	if len(row) != 4 {
		t.Fatalf("anahtarlar = %v", row)
	}
	for _, k := range []string{"id", "ts", "srcip", "dstport"} {
		if _, ok := row[k]; !ok {
			t.Errorf("%s yok: %v", k, row)
		}
	}
	// en yeni satır unparsed (srcip yok); srcip'li bir satır için ara.
	g := f
	g.Types = []string{"traffic"}
	p, err = r.SearchLogs(ctx, LogQuery{Filter: g, Columns: []string{"srcip", "dstport"}, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if p.Rows[0]["srcip"] != "192.168.1.10" || p.Rows[0]["dstport"] != uint16(443) {
		t.Errorf("değerler = %v", p.Rows[0])
	}

	// varsayılan kolonlar
	p, err = r.SearchLogs(ctx, LogQuery{Filter: g, Limit: 1})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows[0]) != 15 { // id + 14 varsayılan
		t.Errorf("varsayılan kolon sayısı = %d: %v", len(p.Rows[0]), p.Rows[0])
	}

	for _, q := range []LogQuery{
		{Filter: f, Columns: []string{"raw"}},
		{Filter: f, Columns: []string{"extra"}},
		{Filter: f, Columns: []string{"nope; DROP TABLE logs"}},
		{Filter: f, Cursor: "xx"},
		{Filter: f, Cursor: "123-ZZZZZZZZZZZZZZZZ"},
		{Filter: f, Limit: 501},
	} {
		_, err := r.SearchLogs(ctx, q)
		var qe *query.Error
		if !errors.As(err, &qe) {
			t.Errorf("%+v: err = %v, want *query.Error", q, err)
		}
	}
}

func TestGetLog(t *testing.T) {
	conn, ctx := migrated(t)
	_, f := seedLogSearch(t, conn)
	r := NewReader(conn)

	g := f
	g.Types = []string{"traffic"}
	p, err := r.SearchLogs(ctx, LogQuery{Filter: g, Limit: 10})
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range p.Rows {
		got, ok, err := r.GetLog(ctx, row["id"].(string))
		if err != nil || !ok {
			t.Fatalf("GetLog(%v): %v %v", row["id"], ok, err)
		}
		if got["id"] != row["id"] || got["ts"] != row["ts"] {
			t.Errorf("id/ts uyuşmuyor: %v vs %v", got["id"], row["id"])
		}
		if s, _ := got["raw"].(string); s == "" {
			t.Errorf("raw boş: %v", got)
		}
		if m, _ := got["extra"].(map[string]string); m["k"] != "v" {
			t.Errorf("extra = %v", got["extra"])
		}
		if got["srcip"] != "192.168.1.10" {
			t.Errorf("srcip = %v", got["srcip"])
		}
	}
	ts := p.Rows[0]["ts"].(int64)
	if _, ok, err := r.GetLog(ctx, itoa(ts)+"-0123456789abcdef"); err != nil || ok {
		t.Errorf("olmayan id: ok=%v err=%v", ok, err)
	}
	for _, bad := range []string{"", "abc", "1-xyz", "1-0123456789ABCDEF", "x-0123456789abcdef", "1-0123456789abcde"} {
		_, _, err := r.GetLog(ctx, bad)
		var qe *query.Error
		if !errors.As(err, &qe) {
			t.Errorf("%q: err = %v, want *query.Error", bad, err)
		}
	}
}

func itoa(n int64) string { return strconv.FormatInt(n, 10) }

func ctxT(t *testing.T) (context.Context, context.CancelFunc) {
	t.Helper()
	return context.WithTimeout(context.Background(), 30*time.Second)
}

func TestLogColumns_Virtual(t *testing.T) {
	cols, err := logColumns([]string{"src_cc", "dst_org", "extra.remip", "raw_head"})
	if err != nil || len(cols) != 5 {
		t.Fatalf("cols = %v err = %v", cols, err)
	}
	for _, bad := range []string{"extra.bogus", "extra", "src_cc; DROP"} {
		var qe *query.Error
		if _, err := logColumns([]string{bad}); !errors.As(err, &qe) {
			t.Errorf("%q: err = %v", bad, err)
		}
	}
}

func TestBuildWhere_VirtualField(t *testing.T) {
	f := query.Filter{From: time.Unix(0, 0), To: time.Unix(10, 0), Fields: []query.FieldCond{
		{Field: "dst_cc", Values: []string{"DE"}},
		{Field: "src_asn", Values: []string{"64500"}},
		{Field: "extra.vpntunnel", Values: []string{"hq"}},
	}}
	sql, args, err := buildWhere(f, query.Raw, false)
	if err != nil {
		t.Fatal(err)
	}
	for _, w := range []string{
		"dictGetOrDefault('geo_country_dict','cc', dstip, '') IN (?)",
		"dictGetOrDefault('geo_asn_dict','asn', srcip, toUInt32(0)) IN (?)",
		"extra['vpntunnel'] IN (?)",
	} {
		if !strings.Contains(sql, w) {
			t.Errorf("SQL %q içermiyor: %s", w, w)
		}
	}
	if !reflect.DeepEqual(args[2], []string{"DE"}) {
		t.Errorf("args = %v", args)
	}
	if _, _, err := buildWhere(query.Filter{From: f.From, To: f.To, Fields: []query.FieldCond{{Field: "src_org", Values: []string{"x"}}}}, query.Raw, false); err == nil {
		t.Error("src_org süzgeci hata vermeli")
	}
}
