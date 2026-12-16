package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestThreatCount(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	mk := func(ts time.Time, sid uint64, typ string) model.Log {
		return model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: typ, Subtype: "ips", Action: "dropped", SessionID: sid,
			SrcIP: netip.MustParseAddr("8.8.8.8"), DstIP: netip.MustParseAddr("10.0.0.3"), Raw: "u"}
	}
	logs := []model.Log{
		mk(now.Add(-2*time.Minute), 1, "utm"),
		mk(now.Add(-3*time.Minute), 2, "utm"),
		mk(now.Add(-1*time.Minute), 3, "traffic"),
		mk(now.Add(-30*time.Minute), 4, "utm"),
	}
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	if n, err := r.ThreatCount(ctx, now.Add(-5*time.Minute)); err != nil || n != 2 {
		t.Errorf("5 dk: n=%d err=%v, want 2", n, err)
	}
	if n, err := r.ThreatCount(ctx, now.Add(-time.Hour)); err != nil || n != 3 {
		t.Errorf("1 sa: n=%d err=%v, want 3", n, err)
	}
}
