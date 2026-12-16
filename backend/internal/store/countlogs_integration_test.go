package store

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

func TestCountLogs_Integration(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	for i := 0; i < 30; i++ {
		ts := now.Add(-time.Duration(i) * time.Minute)
		typ, src := "traffic", "10.0.0.1"
		if i%3 == 0 {
			typ, src = "utm", "10.0.0.2"
		}
		logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: typ, Subtype: "forward", Action: "accept",
			SessionID: uint64(i + 1), SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr("10.0.0.9"), Raw: "x"})
	}
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Filter{From: now.Add(-time.Hour), To: now.Add(time.Minute)}
	n, ok, err := r.CountLogs(ctx, f)
	if err != nil || !ok || n != 30 {
		t.Fatalf("hepsi: n=%d ok=%v err=%v", n, ok, err)
	}
	f.Types = []string{"utm"}
	n, ok, err = r.CountLogs(ctx, f)
	if err != nil || !ok || n != 10 {
		t.Fatalf("utm: n=%d ok=%v err=%v", n, ok, err)
	}
	// Sayım ve sayfa aynı süzgeci kullanır: tam sayfa aynı satır sayısını döndürmeli.
	page, err := r.SearchLogs(ctx, LogQuery{Filter: f, Limit: 500})
	if err != nil || uint64(len(page.Rows)) != n {
		t.Fatalf("sayfa %d satır, sayım %d, err=%v", len(page.Rows), n, err)
	}
	f.Fields = []query.FieldCond{{Field: "srcip", Values: []string{"10.0.0.2"}}}
	if n, ok, err = r.CountLogs(ctx, f); err != nil || !ok || n != 10 {
		t.Fatalf("srcip: n=%d ok=%v err=%v", n, ok, err)
	}
	f.Fields = []query.FieldCond{{Field: "srcip", Values: []string{"10.0.0.1"}}}
	if n, _, err = r.CountLogs(ctx, f); err != nil || n != 0 {
		t.Fatalf("utm+srcip .1: n=%d err=%v", n, err)
	}
	// Bağlam iptali zaman aşımı değildir: hata döner.
	cctx, cancel := context.WithCancel(ctx)
	cancel()
	if _, ok, err := r.CountLogs(cctx, f); err == nil || ok {
		t.Fatalf("iptal: ok=%v err=%v", ok, err)
	}
}
