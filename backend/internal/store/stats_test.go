package store

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

// seedStats migrate edilmiş test veritabanına bilinen satırları yazar ve
// base'i döndürür. Satırlar base..base+2h arasındadır (Task 3-5 paylaşır).
//
//	FGTA traffic accept  base+10m  sent 100 rcvd 10  srcip 192.168.1.5  dstip 8.8.8.8  app HTTPS
//	FGTA traffic deny    base+20m  0/0               srcip 10.1.1.1
//	FGTB traffic accept  base+30m  sent 400 rcvd 40  srcip 192.168.2.7
//	FGTB traffic accept  base+31m  sent 50 rcvd 5    srcip 192.168.1.20 logid 0000000020 (ara log)
//	FGTA unparsed        base+40m  (istatistiklerde yok)
//	FGTA traffic accept  base+70m  sent 200 rcvd 20  srcip 192.168.1.9
//	FGTB utm ips dropped base+90m  attack "Bad.Thing" dstip 203.0.113.7
//	FGTB utm virus detected base+95m virus "EICAR" severity high srcip 10.9.9.9
//	FGTB utm webfilter detected base+100m hostname "evil.example" severity high (srcip yok) dstip 203.0.113.7
//
// İstatistik toplamları (unparsed hariç): logs 8, sessions 7, sent 750, rcvd 75,
// blocked 2 (deny + dropped), threats 3.
func seedStats(t *testing.T, conn driver.Conn) time.Time {
	t.Helper()
	base := time.Now().UTC().Truncate(time.Hour).Add(-3 * time.Hour)
	ip := netip.MustParseAddr
	mk := func(off time.Duration, dev, typ, sub, action, logid string, sent, rcvd uint64, src string) model.Log {
		l := model.Log{
			Ts: base.Add(off), ReceivedAt: base.Add(off),
			DevID: dev, VD: "root", LogID: logid, Type: typ, Subtype: sub, Action: action, Level: "notice",
			SentDelta: sent, RcvdDelta: rcvd, SentByte: sent, RcvdByte: rcvd,
			Raw: "devid=" + dev + " type=" + typ + " action=" + action,
		}
		if src != "" {
			l.SrcIP, l.DstIP = ip(src), ip("8.8.8.8")
		}
		return l
	}
	logs := []model.Log{
		mk(10*time.Minute, "FGTA", "traffic", "forward", "accept", "0000000013", 100, 10, "192.168.1.5"),
		mk(20*time.Minute, "FGTA", "traffic", "forward", "deny", "0000000013", 0, 0, "10.1.1.1"),
		mk(30*time.Minute, "FGTB", "traffic", "forward", "accept", "0000000013", 400, 40, "192.168.2.7"),
		mk(31*time.Minute, "FGTB", "traffic", "forward", "accept", "0000000020", 50, 5, "192.168.1.20"),
		mk(40*time.Minute, "FGTA", "unparsed", "", "", "", 0, 0, ""),
		mk(70*time.Minute, "FGTA", "traffic", "forward", "accept", "0000000013", 200, 20, "192.168.1.9"),
		mk(90*time.Minute, "FGTB", "utm", "ips", "dropped", "0000000001", 0, 0, ""),
		mk(95*time.Minute, "FGTB", "utm", "virus", "detected", "0000000002", 0, 0, "10.9.9.9"),
		mk(100*time.Minute, "FGTB", "utm", "webfilter", "detected", "0000000003", 0, 0, ""),
	}
	logs[1].Msg = "policy denied"
	logs[6].Attack = "Bad.Thing"
	logs[7].Virus, logs[7].Severity = "EICAR", "high"
	logs[8].Hostname, logs[8].Severity = "evil.example", "high"
	// utm hedef IP'leri: dstip boyutu için ayrık değerler; logs[7] mk'nin 8.8.8.8'i kalır.
	logs[6].DstIP, logs[8].DstIP = ip("203.0.113.7"), ip("203.0.113.7")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	return base
}

var wantAll = Summary{Logs: 8, Sessions: 7, SentBytes: 750, RcvdBytes: 75, Blocked: 2, Threats: 3, Attacks: 2}

func statsDB(t *testing.T) (*Reader, time.Time, context.Context) {
	t.Helper()
	conn, ctx := migrated(t)
	base := seedStats(t, conn)
	return NewReader(conn), base, ctx
}

func TestSummary_SourcesAgree(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	want := wantAll
	want.EPS = 8.0 / (2 * time.Hour).Seconds()
	for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
		got, err := r.Summary(ctx, query.Snap(f, src), src)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if got != want {
			t.Errorf("%s: %+v, beklenen %+v", src, got, want)
		}
	}
}

func TestSummary_Filters(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	cases := []struct {
		name string
		mod  func(*query.Filter)
		want Summary
	}{
		{"devid B", func(f *query.Filter) { f.Devids = []string{"FGTB"} },
			Summary{Logs: 5, Sessions: 4, SentBytes: 450, RcvdBytes: 45, Blocked: 1, Threats: 3, Attacks: 2}},
		{"devid yok", func(f *query.Filter) { f.Devids = []string{"YOK"} }, Summary{}},
		{"iki devid", func(f *query.Filter) { f.Devids = []string{"FGTA", "FGTB"} }, wantAll},
		{"action deny", func(f *query.Filter) { f.Actions = []string{"deny"} }, Summary{Logs: 1, Sessions: 1, Blocked: 1}},
		{"type utm", func(f *query.Filter) { f.Types = []string{"utm"} }, Summary{Logs: 3, Sessions: 3, Blocked: 1, Threats: 3, Attacks: 2}},
	}
	for _, c := range cases {
		for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
			ff := f
			c.mod(&ff)
			ff = query.Snap(ff, src)
			got, err := r.Summary(ctx, ff, src)
			if err != nil {
				t.Fatalf("%s/%s: %v", c.name, src, err)
			}
			got.EPS = 0
			if got != c.want {
				t.Errorf("%s/%s: %+v, beklenen %+v", c.name, src, got, c.want)
			}
		}
	}
}

func TestSummary_RawFieldAndQ(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	count := func(f query.Filter) uint64 {
		t.Helper()
		s, err := r.Summary(ctx, f, query.Raw)
		if err != nil {
			t.Fatal(err)
		}
		return s.Logs
	}
	fc := func(field string, neg bool, v ...string) query.Filter {
		g := f
		g.Fields = []query.FieldCond{{Field: field, Negate: neg, Values: v}}
		return g
	}
	if n := count(fc("srcip", false, "192.168.1.0/24")); n != 3 {
		t.Errorf("srcip /24: %d, beklenen 3", n)
	}
	if n := count(fc("srcip", true, "192.168.1.0/24")); n != 5 {
		t.Errorf("srcip !/24: %d, beklenen 5", n)
	}
	if n := count(fc("srcip", false, "192.168.1.5", "10.1.1.1")); n != 2 {
		t.Errorf("srcip tekil OR: %d, beklenen 2", n)
	}
	if n := count(fc("dstip", false, "8.8.8.0/24")); n != 6 {
		t.Errorf("dstip /24: %d, beklenen 6", n)
	}
	if n := count(fc("srcip", false, "192.168.0.0/16")); n != 4 {
		t.Errorf("srcip /16: %d, beklenen 4", n)
	}
	if n := count(fc("attack", false, "Bad.Thing")); n != 1 {
		t.Errorf("attack: %d, beklenen 1", n)
	}
	if n := count(fc("proto", false, "0")); n != 8 {
		t.Errorf("proto=0: %d, beklenen 8", n)
	}
	g := f
	g.Q = "' OR 1=1 --"
	if n := count(g); n != 0 {
		t.Errorf("enjeksiyon Q: %d, beklenen 0", n)
	}
	// Ters bölü: Q ve alan değeri (regresyon koruması); eşleşme yok ama sorgu geçerli olmalı.
	g = f
	g.Q = `C:\temp\x`
	if n := count(g); n != 0 {
		t.Errorf("ters bölü Q: %d, beklenen 0", n)
	}
	g = fc("user", false, `user:a\b`)
	if n := count(g); n != 0 {
		t.Errorf("ters bölü alan: %d, beklenen 0", n)
	}
	g = fc("user", true, `user:a\b`)
	if n := count(g); n != 8 {
		t.Errorf("ters bölü alan !=: %d, beklenen 8", n)
	}
	g = f
	g.Q = "POLICY DENIED"
	if n := count(g); n != 1 {
		t.Errorf("Q büyük/küçük harf: %d, beklenen 1", n)
	}
	// Ham-only filtre rollup ile verilirse programlama hatası (query.Error değil).
	_, err := r.Summary(ctx, g, query.Minute)
	var qe *query.Error
	if err == nil || errors.As(err, &qe) {
		t.Errorf("rollup + Q: sıradan hata bekleniyordu, %v", err)
	}
}

func TestSummary_SubSecondBounds(t *testing.T) {
	r, base, ctx := statsDB(t)
	// 10m satırı tam base+10m'de; To = base+10m (hariç) → o satır yok.
	f := query.Filter{From: base, To: base.Add(10 * time.Minute)}
	if s, err := r.Summary(ctx, f, query.Raw); err != nil || s.Logs != 0 {
		t.Errorf("To hariç: %+v %v", s, err)
	}
	f.To = base.Add(10*time.Minute + 500*time.Millisecond)
	if s, err := r.Summary(ctx, f, query.Raw); err != nil || s.Logs != 1 {
		t.Errorf("ms sınırı: %+v %v", s, err)
	}
}

func TestTimeseries_Group(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Snap(query.Filter{From: base, To: base.Add(2 * time.Hour)}, query.Minute)
	pts, err := r.Timeseries(ctx, f, query.Minute, time.Hour, "action")
	if err != nil {
		t.Fatal(err)
	}
	type k struct {
		t   time.Time
		key string
	}
	got := map[k]uint64{}
	for _, p := range pts {
		got[k{p.T, p.Key}] = p.Logs
	}
	want := map[k]uint64{
		{base, "accept"}: 3, {base, "deny"}: 1,
		{base.Add(time.Hour), "accept"}: 1, {base.Add(time.Hour), "dropped"}: 1, {base.Add(time.Hour), "detected"}: 2,
	}
	if len(got) != len(want) {
		t.Fatalf("%v, beklenen %v", got, want)
	}
	for kk, v := range want {
		if got[kk] != v {
			t.Errorf("%v: %d, beklenen %d", kk, got[kk], v)
		}
	}
	for i := 1; i < len(pts); i++ {
		if pts[i].T.Before(pts[i-1].T) {
			t.Error("T artan değil")
		}
	}

	// grup yok: Raw ve Hour aynı iki kovayı vermeli.
	for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
		pts, err := r.Timeseries(ctx, query.Snap(f, src), src, time.Hour, "")
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		if len(pts) != 2 || pts[0].T != base || pts[0].Logs != 4 || pts[0].Sessions != 3 ||
			pts[0].SentBytes != 550 || pts[0].RcvdBytes != 55 || pts[1].Logs != 4 || pts[1].Key != "" {
			t.Errorf("%s: %+v", src, pts)
		}
	}

	_, err = r.Timeseries(ctx, f, query.Minute, time.Hour, "bogus")
	var qe *query.Error
	if !errors.As(err, &qe) {
		t.Errorf("bogus group: %v, *query.Error bekleniyordu", err)
	}
}

func TestIPRange(t *testing.T) {
	cases := []struct{ in, first, last string }{
		{"192.168.1.0/24", "::ffff:192.168.1.0", "::ffff:192.168.1.255"},
		{"192.168.1.77/24", "::ffff:192.168.1.0", "::ffff:192.168.1.255"},
		{"10.0.0.1/32", "::ffff:10.0.0.1", "::ffff:10.0.0.1"},
		{"2001:db8::/32", "2001:db8::", "2001:db8:ffff:ffff:ffff:ffff:ffff:ffff"},
	}
	for _, c := range cases {
		f, l := prefixRange(netip.MustParsePrefix(c.in))
		if f.String() != c.first || l.String() != c.last {
			t.Errorf("%s: %s-%s", c.in, f, l)
		}
	}
	if s := ipString(netip.MustParseAddr("::ffff:10.0.0.1")); s != "10.0.0.1" {
		t.Error(s)
	}
	if s := ipString(netip.IPv6Unspecified()); s != "" {
		t.Error(s)
	}
}

func TestTop_SourcesAgree(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	want := []string{"192.168.2.7", "192.168.1.9", "192.168.1.5", "192.168.1.20"}
	for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
		rows, err := r.Top(ctx, query.Snap(f, query.Hour), src, "srcip", "bytes", 10)
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		var keys []string
		for _, x := range rows {
			keys = append(keys, x.Key)
		}
		// 10.1.1.1 (deny, 0 bayt) ve utm satırı (srcip yok) da vardır; baytsızlar sonda.
		if len(keys) < 4 || fmt.Sprint(keys[:4]) != fmt.Sprint(want) {
			t.Errorf("%s: %v, beklenen önek %v", src, keys, want)
		}
		if rows[0].SentBytes != 400 || rows[0].RcvdBytes != 40 || rows[0].Logs != 1 || rows[0].Sessions != 1 {
			t.Errorf("%s: %+v", src, rows[0])
		}
		for _, x := range rows {
			if x.Key == "" || x.Key == "::" {
				t.Errorf("%s: boş anahtar %+v", src, x)
			}
		}
	}
}

// Yarım saatten başlayan aralıkta önceki yarım saatin büyük aktarımı sayılmaz.
func TestTop_Edges(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	day := time.Now().UTC().Truncate(24*time.Hour).AddDate(0, 0, -12)
	add := func(at time.Time, n uint64) model.Log {
		return model.Log{Ts: at, ReceivedAt: at, DevID: "FG1", Type: "traffic", Subtype: "forward", Action: "close", App: "HTTPS", SentByte: n, SentDelta: n,
			SrcIP: netip.MustParseAddr("10.0.0.5"), DstIP: netip.MustParseAddr("192.0.2.1")}
	}
	var logs []model.Log
	for _, x := range []struct {
		h float64
		n uint64
	}{{10.25, 100000}, {10.75, 1}, {12.5, 10}, {20.25, 100}, {20.75, 200000}, {10*24 + 9.5, 1000}, {10*24 + 15.5, 400000}} {
		logs = append(logs, add(day.Add(time.Duration(x.h*float64(time.Hour))), x.n))
	}
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		name     string
		from, to time.Duration
		src      query.Source
		dim      string
		want     uint64
	}{
		{"saat", 10*time.Hour + 30*time.Minute, 20*time.Hour + 30*time.Minute, query.Hour, "srcip", 111},
		{"saat uygulama", 10*time.Hour + 30*time.Minute, 20*time.Hour + 30*time.Minute, query.Hour, "app", 111},
		{"hizalı", 10 * time.Hour, 21 * time.Hour, query.Hour, "srcip", 300111},
		{"gün", 12 * time.Hour, 10*24*time.Hour + 10*time.Hour, query.Day, "dstip", 201110},
	} {
		f := query.Snap(query.Filter{From: day.Add(c.from), To: day.Add(c.to)}, c.src)
		rows, err := r.Top(ctx, f, c.src, c.dim, "bytes", 5)
		if err != nil || len(rows) != 1 || rows[0].SentBytes != c.want {
			t.Errorf("%s: %+v %v, beklenen %d", c.name, rows, err, c.want)
		}
	}
}

func TestTop_ExcludesEmptyAndLimits(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	for _, src := range []query.Source{query.Raw, query.Hour} {
		rows, err := r.Top(ctx, f, src, "srcip", "logs", 100)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 6 { // 6 farklı srcip; '::' (utm/unparsed) hariç, unparsed hariç
			t.Errorf("%s: %d satır %+v, beklenen 6", src, len(rows), rows)
		}
		one, err := r.Top(ctx, f, src, "srcip", "logs", 1)
		if err != nil || len(one) != 1 {
			t.Errorf("%s limit=1: %v %v", src, one, err)
		}
		// string dim: action '' (unparsed) hariç; accept 4, deny 1, dropped 1, detected 2.
		acts, err := r.Top(ctx, f, src, "action", "logs", 10)
		if err != nil || len(acts) != 4 || acts[0].Key != "accept" || acts[0].Logs != 4 {
			t.Errorf("%s action: %+v %v", src, acts, err)
		}
		sess, err := r.Top(ctx, f, src, "devid", "sessions", 10)
		if err != nil || len(sess) != 2 || sess[0].Key != "FGTB" || sess[0].Sessions != 4 {
			t.Errorf("%s devid sessions: %+v %v", src, sess, err)
		}
	}
	var qe *query.Error
	for _, c := range []struct {
		dim, metric string
		limit       int
	}{{"srcip", "logs", 0}, {"srcip", "logs", 101}, {"devid", "logs", 1001}, {"raw", "logs", 5}, {"srcip", "x", 5}} {
		if _, err := r.Top(ctx, f, query.Hour, c.dim, c.metric, c.limit); !errors.As(err, &qe) {
			t.Errorf("%+v: *query.Error bekleniyordu, %v", c, err)
		}
	}
	// Cihaz tablosu limit=1000 ile sorar; reddedilirse sayılar hiç görünmez.
	if _, err := r.Top(ctx, f, query.Hour, "devid", "logs", 1000); err != nil {
		t.Errorf("devid limit=1000: %v", err)
	}
}

func TestThreatTop(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	want := map[string][]TopRow{
		// eşitlikte Key artan; her üç multiIf dalı (attack, virus, hostname)
		"signature": {{Key: "Bad.Thing", Logs: 1}, {Key: "EICAR", Logs: 1}, {Key: "evil.example", Logs: 1}},
		"severity":  {{Key: "high", Logs: 2}}, // boş severity hariç
		"srcip":     {{Key: "10.9.9.9", Logs: 1}},
		"dstip":     {{Key: "203.0.113.7", Logs: 2}, {Key: "8.8.8.8", Logs: 1}},
		"subtype":   {{Key: "ips", Logs: 1}, {Key: "virus", Logs: 1}, {Key: "webfilter", Logs: 1}},
	}
	for _, src := range []query.Source{query.Raw, query.Hour} {
		for dim, w := range want {
			rows, err := r.ThreatTop(ctx, f, src, dim, 10)
			if err != nil || fmt.Sprint(rows) != fmt.Sprint(w) {
				t.Errorf("%s %s: %+v %v, beklenen %+v", src, dim, rows, err, w)
			}
		}
		one, err := r.ThreatTop(ctx, f, src, "signature", 1)
		if err != nil || len(one) != 1 {
			t.Errorf("%s limit=1: %+v %v", src, one, err)
		}
	}
	var qe *query.Error
	if _, err := r.ThreatTop(ctx, f, query.Hour, "bogus", 5); !errors.As(err, &qe) {
		t.Errorf("bogus dim: %v", err)
	}
	if _, err := r.ThreatTop(ctx, f, query.Hour, "signature", 0); !errors.As(err, &qe) {
		t.Errorf("limit 0: %v", err)
	}
}

// severity group'u yalnız ham logs'ta vardır; Minute/Hour istense de ham kaynaktan okunur.
func TestTimeseries_GroupSeverity(t *testing.T) {
	r, base, ctx := statsDB(t)
	f := query.Filter{From: base, To: base.Add(3 * time.Hour), Types: []string{"utm"}}
	for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
		pts, err := r.Timeseries(ctx, f, src, time.Hour, "severity")
		if err != nil {
			t.Fatalf("%s: %v", src, err)
		}
		got := map[string]uint64{}
		for _, p := range pts {
			got[p.Key] += p.Logs
		}
		if got["high"] != 2 || got[""] != 1 || len(got) != 2 {
			t.Errorf("%s: %v, beklenen high=2 (boş)=1", src, got)
		}
	}
	if !NeedsRawSeries("severity") || NeedsRawSeries("devid") {
		t.Error("NeedsRawSeries yanlış")
	}
}
