package store

import (
	"context"
	"fmt"
	"net/netip"
	"reflect"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/parser"
	"kyr-analyzer/backend/migrations"
)

const sampleLine = `<189>date=2026-12-08 time=10:11:12 devname="FW1" devid="FGT60F0000000001" eventtime=1796717472000000000 tz="+0300" logid="0000000013" type="traffic" subtype="forward" level="notice" vd="root" srcip=10.110.120.20 srcport=51000 dstip=8.8.8.8 dstport=443 proto=6 action="accept" policyid=5 sentbyte=100 rcvdbyte=200 foo=bar`

func TestWriter_InsertLogs_RoundTrip(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(conn)
	l := parser.Parse(model.Message{
		Data: []byte(sampleLine), Source: netip.MustParseAddr("192.0.2.1"),
		Received: time.Now(), Transport: "udp",
	}, time.UTC)
	if l.DevID == "" || l.DstPort != 443 {
		t.Fatalf("parse beklenmedik: %+v", l)
	}
	if err := w.InsertLogs(ctx, []model.Log{l}); err != nil {
		t.Fatal(err)
	}
	var (
		devid    string
		srcip    netip.Addr
		dstport  uint16
		ts       time.Time
		extra    map[string]string
		sourceIP netip.Addr
		transip  netip.Addr
	)
	row := conn.QueryRow(ctx, "SELECT devid, srcip, dstport, ts, extra, source_ip, transip FROM logs")
	if err := row.Scan(&devid, &srcip, &dstport, &ts, &extra, &sourceIP, &transip); err != nil {
		t.Fatal(err)
	}
	if devid != l.DevID || dstport != l.DstPort || !ts.Equal(l.Ts) {
		t.Fatalf("alanlar farklı: %s %d %v vs %+v", devid, dstport, ts, l)
	}
	if srcip.Unmap() != netip.MustParseAddr("10.110.120.20") {
		t.Fatalf("srcip = %v", srcip)
	}
	if sourceIP.Unmap() != netip.MustParseAddr("192.0.2.1") {
		t.Fatalf("source_ip = %v", sourceIP)
	}
	if transip != netip.IPv6Unspecified() {
		t.Fatalf("transip = %v", transip)
	}
	if extra["foo"] != "bar" {
		t.Fatalf("extra = %v", extra)
	}
}

func TestWriter_InsertLogs_EmptyAndZone(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(conn)
	if err := w.InsertLogs(ctx, nil); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	l := model.Log{Ts: now, ReceivedAt: now, DevID: "X", SrcIP: netip.MustParseAddr("fe80::1%eth0")}
	if err := w.InsertLogs(ctx, []model.Log{l}); err != nil {
		t.Fatal(err)
	}
	var srcip netip.Addr
	if err := conn.QueryRow(ctx, "SELECT srcip FROM logs").Scan(&srcip); err != nil {
		t.Fatal(err)
	}
	if srcip != netip.MustParseAddr("fe80::1") {
		t.Fatalf("srcip = %v", srcip)
	}
}

func TestWriter_Insert10k(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(conn)
	now := time.Now().UTC()
	logs := make([]model.Log, 10000)
	for i := range logs {
		logs[i] = model.Log{
			Ts: now, ReceivedAt: now, DevID: "FGT1", Type: "traffic",
			SrcIP: netip.MustParseAddr("10.0.0.1"), DstIP: netip.MustParseAddr("8.8.8.8"),
			SessionID: uint64(i), Raw: fmt.Sprintf("raw line %d", i),
		}
	}
	start := time.Now()
	if err := w.InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	d := time.Since(start)
	t.Logf("10k insert: %v", d)
	if d > 2*time.Second && !raceEnabled {
		t.Fatalf("10k insert %v > 2s", d)
	}
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM logs").Scan(&n); err != nil || n != 10000 {
		t.Fatalf("count=%d err=%v", n, err)
	}
}

func TestWriter_UpsertDevices(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(conn)
	t0 := time.Now().UTC().Truncate(time.Millisecond)
	d := model.Device{DevID: "FGT1", DevName: "FW1", Transport: "udp",
		SourceIP: netip.MustParseAddr("192.0.2.1"), FirstSeen: t0, LastSeen: t0}
	if err := w.UpsertDevices(ctx, []model.Device{d}); err != nil {
		t.Fatal(err)
	}
	d.LastSeen = t0.Add(time.Minute)
	if err := w.UpsertDevices(ctx, []model.Device{d}); err != nil {
		t.Fatal(err)
	}
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM devices FINAL").Scan(&n); err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	m, err := w.LoadDevices(ctx)
	if err != nil {
		t.Fatal(err)
	}
	got, ok := m["FGT1"]
	if !ok || len(m) != 1 {
		t.Fatalf("map = %v", m)
	}
	if !got.LastSeen.Equal(d.LastSeen) || got.SourceIP != d.SourceIP || got.DevName != "FW1" || got.Transport != "udp" {
		t.Fatalf("got %+v", got)
	}
	if err := w.UpsertDevices(ctx, nil); err != nil {
		t.Fatal(err)
	}
}

func TestWriter_InsertStats(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	w := NewWriter(conn)
	ts := time.Now().UTC().Truncate(time.Second)
	s := model.Stats{Ts: ts, Host: "h1", Received: 1, Parsed: 2, ParseErrors: 3, Truncated: 4,
		Written: 5, Spooled: 6, SpoolReplayed: 7, Dropped: 8, UDPKernelDrops: 9, Filtered: 10, Rejected: 11, ArchiveFailures: 12}
	if err := w.InsertStats(ctx, s); err != nil {
		t.Fatal(err)
	}
	var g model.Stats
	err := conn.QueryRow(ctx, "SELECT ts, host, received, parsed, parse_errors, truncated, written, spooled, spool_replayed, dropped, udp_kernel_drops, filtered, rejected, archive_failures FROM collector_stats").
		Scan(&g.Ts, &g.Host, &g.Received, &g.Parsed, &g.ParseErrors, &g.Truncated, &g.Written, &g.Spooled, &g.SpoolReplayed, &g.Dropped, &g.UDPKernelDrops, &g.Filtered, &g.Rejected, &g.ArchiveFailures)
	if err != nil {
		t.Fatal(err)
	}
	if !g.Ts.Equal(ts) {
		t.Fatalf("ts %v vs %v", g.Ts, ts)
	}
	g.Ts = ts
	if g != s {
		t.Fatalf("got %+v want %+v", g, s)
	}
}

// TestWriter_InsertLogs_AllColumnsDistinct her kolona farklı bir değer yazar ve
// kolon adına göre geri okur; insertLogsSQL ile cols sırası kayarsa yakalar.
func TestWriter_InsertLogs_AllColumnsDistinct(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	ts := time.Date(2026, 12, 8, 10, 0, 0, 123e6, time.UTC)
	in := model.Log{
		Ts: ts, ReceivedAt: ts.Add(time.Second),
		DevID: "s_devid", DevName: "s_devname", VD: "s_vd", LogID: "s_logid", Type: "s_type", Subtype: "s_subtype",
		Level: "s_level", Action: "s_action", PolicyName: "s_policyname", PolUUID: "s_poluuid", Service: "s_service",
		SrcIntf: "s_srcintf", DstIntf: "s_dstintf", SrcIntfRole: "s_srcintfrole", DstIntfRole: "s_dstintfrole",
		SrcCountry: "s_srccountry", DstCountry: "s_dstcountry", App: "s_app", AppCat: "s_appcat", User: "s_user",
		Hostname: "s_hostname", URL: "s_url", Attack: "s_attack", Severity: "s_severity", Virus: "s_virus",
		CRLevel: "s_crlevel", Msg: "s_msg", Transport: "s_transport", TranDisp: "s_trandisp",
		PolicyID: 1, Duration: 2, CRScore: 3, CRAction: 4,
		SrcIP: netip.MustParseAddr("10.0.0.1"), DstIP: netip.MustParseAddr("10.0.0.2"),
		TransIP: netip.MustParseAddr("10.0.0.3"), SourceIP: netip.MustParseAddr("10.0.0.4"),
		SrcPort: 5, DstPort: 6, TransPort: 7, Proto: 8,
		SentByte: 9, RcvdByte: 10, SentPkt: 11, RcvdPkt: 12, SessionID: 13, SentDelta: 14, RcvdDelta: 15,
		Extra: map[string]string{"k": "s_extra"}, Raw: "s_raw",
	}
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{in}); err != nil {
		t.Fatal(err)
	}
	var g model.Log
	cols := []struct {
		name string
		dst  any
	}{
		{"ts", &g.Ts}, {"received_at", &g.ReceivedAt},
		{"devid", &g.DevID}, {"devname", &g.DevName}, {"vd", &g.VD}, {"logid", &g.LogID}, {"type", &g.Type},
		{"subtype", &g.Subtype}, {"level", &g.Level}, {"action", &g.Action}, {"policyname", &g.PolicyName},
		{"poluuid", &g.PolUUID}, {"service", &g.Service}, {"srcintf", &g.SrcIntf}, {"dstintf", &g.DstIntf},
		{"srcintfrole", &g.SrcIntfRole}, {"dstintfrole", &g.DstIntfRole}, {"srccountry", &g.SrcCountry},
		{"dstcountry", &g.DstCountry}, {"app", &g.App}, {"appcat", &g.AppCat}, {"user", &g.User},
		{"hostname", &g.Hostname}, {"url", &g.URL}, {"attack", &g.Attack}, {"severity", &g.Severity},
		{"virus", &g.Virus}, {"crlevel", &g.CRLevel}, {"msg", &g.Msg}, {"transport", &g.Transport},
		{"trandisp", &g.TranDisp},
		{"policyid", &g.PolicyID}, {"duration", &g.Duration}, {"crscore", &g.CRScore}, {"craction", &g.CRAction},
		{"srcip", &g.SrcIP}, {"dstip", &g.DstIP}, {"transip", &g.TransIP}, {"source_ip", &g.SourceIP},
		{"srcport", &g.SrcPort}, {"dstport", &g.DstPort}, {"trans_port", &g.TransPort}, {"proto", &g.Proto},
		{"sentbyte", &g.SentByte}, {"rcvdbyte", &g.RcvdByte}, {"sentpkt", &g.SentPkt}, {"rcvdpkt", &g.RcvdPkt},
		{"sessionid", &g.SessionID}, {"sentdelta", &g.SentDelta}, {"rcvddelta", &g.RcvdDelta},
		{"extra", &g.Extra}, {"raw", &g.Raw},
	}
	names := make([]string, len(cols))
	dsts := make([]any, len(cols))
	for i, c := range cols {
		names[i], dsts[i] = c.name, c.dst
	}
	if err := conn.QueryRow(ctx, "SELECT "+strings.Join(names, ", ")+" FROM logs").Scan(dsts...); err != nil {
		t.Fatal(err)
	}
	// logs tablosundaki yazılan tüm kolonlar listede olmalı (who hesaplanır)
	var ncol uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM system.columns WHERE database = currentDatabase() AND table = 'logs' AND default_kind != 'MATERIALIZED'").Scan(&ncol); err != nil {
		t.Fatal(err)
	}
	if int(ncol) != len(cols) {
		t.Errorf("logs %d kolon, test %d kolon okuyor", ncol, len(cols))
	}
	var who string
	if err := conn.QueryRow(ctx, "SELECT toString(who) FROM logs").Scan(&who); err != nil || who != "s_user" {
		t.Errorf("who: %q %v", who, err)
	}
	g.SrcIP, g.DstIP, g.TransIP, g.SourceIP = g.SrcIP.Unmap(), g.DstIP.Unmap(), g.TransIP.Unmap(), g.SourceIP.Unmap()
	g.Ts, g.ReceivedAt = g.Ts.UTC(), g.ReceivedAt.UTC()
	if !reflect.DeepEqual(g, in) {
		t.Errorf("round-trip farkı:\n got %+v\nwant %+v", g, in)
	}
}
