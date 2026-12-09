package store

import (
	"context"
	"errors"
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
//	FGTB utm ips dropped base+90m  attack "Bad.Thing"
//
// İstatistik toplamları (unparsed hariç): logs 6, sessions 5, sent 750, rcvd 75,
// blocked 2 (deny + dropped), threats 1.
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
	}
	logs[1].Msg = "policy denied"
	logs[6].Attack = "Bad.Thing"
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	return base
}

var wantAll = Summary{Logs: 6, Sessions: 5, SentBytes: 750, RcvdBytes: 75, Blocked: 2, Threats: 1}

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
	want.EPS = 6.0 / (2 * time.Hour).Seconds()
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
			Summary{Logs: 3, Sessions: 2, SentBytes: 450, RcvdBytes: 45, Blocked: 1, Threats: 1}},
		{"devid yok", func(f *query.Filter) { f.Devids = []string{"YOK"} }, Summary{}},
		{"iki devid", func(f *query.Filter) { f.Devids = []string{"FGTA", "FGTB"} }, wantAll},
		{"action deny", func(f *query.Filter) { f.Actions = []string{"deny"} }, Summary{Logs: 1, Sessions: 1, Blocked: 1}},
		{"type utm", func(f *query.Filter) { f.Types = []string{"utm"} }, Summary{Logs: 1, Sessions: 1, Blocked: 1, Threats: 1}},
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
	if n := count(fc("srcip", true, "192.168.1.0/24")); n != 3 {
		t.Errorf("srcip !/24: %d, beklenen 3", n)
	}
	if n := count(fc("srcip", false, "192.168.1.5", "10.1.1.1")); n != 2 {
		t.Errorf("srcip tekil OR: %d, beklenen 2", n)
	}
	if n := count(fc("dstip", false, "8.8.8.0/24")); n != 5 {
		t.Errorf("dstip /24: %d, beklenen 5", n)
	}
	if n := count(fc("srcip", false, "192.168.0.0/16")); n != 4 {
		t.Errorf("srcip /16: %d, beklenen 4", n)
	}
	if n := count(fc("attack", false, "Bad.Thing")); n != 1 {
		t.Errorf("attack: %d, beklenen 1", n)
	}
	if n := count(fc("proto", false, "0")); n != 6 {
		t.Errorf("proto=0: %d, beklenen 6", n)
	}
	g := f
	g.Q = "' OR 1=1 --"
	if n := count(g); n != 0 {
		t.Errorf("enjeksiyon Q: %d, beklenen 0", n)
	}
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
		{base.Add(time.Hour), "accept"}: 1, {base.Add(time.Hour), "dropped"}: 1,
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
			pts[0].SentBytes != 550 || pts[0].RcvdBytes != 55 || pts[1].Logs != 2 || pts[1].Key != "" {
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
