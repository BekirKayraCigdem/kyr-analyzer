package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func ipLog(ts time.Time, sid uint64, src, dst string, dport uint16, action string) model.Log {
	return model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", VD: "root", LogID: "0000000013", Type: "traffic", Subtype: "forward",
		Action: action, SessionID: sid, SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst), DstPort: dport,
		SrcCountry: "Reserved", DstCountry: "Germany", SentDelta: 100, RcvdDelta: 10, Raw: "x"}
}

func TestIPInfo_PublicWithActivity(t *testing.T) {
	r, conn, _ := geoReader(t)
	now := time.Now().UTC().Truncate(time.Second)
	t1, t2 := now.Add(-3*time.Hour), now.Add(-90*time.Minute)
	logs := []model.Log{
		ipLog(t1, 1, "10.0.0.1", "8.8.8.8", 443, "accept"),
		ipLog(t1.Add(time.Second), 2, "10.0.0.1", "8.8.8.8", 443, "accept"),
		ipLog(t1.Add(2*time.Second), 3, "10.0.0.1", "8.8.8.8", 53, "deny"),
		ipLog(t2, 4, "8.8.8.8", "10.0.0.2", 80, "accept"),
		{Ts: t2, ReceivedAt: t2, DevID: "FGTA", Type: "utm", Subtype: "ips", Action: "dropped", SessionID: 5,
			SrcIP: netip.MustParseAddr("8.8.8.8"), DstIP: netip.MustParseAddr("10.0.0.3"), Raw: "u"},
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	got, err := r.IPInfo(ctx, netip.MustParseAddr("8.8.8.8"), now)
	if err != nil {
		t.Fatal(err)
	}
	s := got.Seen
	if got.Scope != "public" || got.IP != "8.8.8.8" {
		t.Errorf("kimlik = %+v", got)
	}
	if s.Count != 5 || s.AsDst != 3 || s.AsSrc != 2 || s.Allowed != 3 || s.Blocked != 1 {
		t.Errorf("seen = %+v", s)
	}
	if s.First == nil || !s.First.Equal(t1.Truncate(24*time.Hour)) {
		t.Errorf("first = %v", s.First)
	}
	if s.Last == nil || !s.Last.Equal(t2) {
		t.Errorf("last = %v, want %v", s.Last, t2)
	}
	if got.Threats != 1 {
		t.Errorf("threats = %d", got.Threats)
	}
	if got.FGTCountry != "Germany" {
		t.Errorf("fgt = %q", got.FGTCountry)
	}
	// 8.8.8.8 yalnız utm olmayan kaynak satırında port 80 (utm satırı dstport 0).
	if len(got.TopPorts) != 1 || got.TopPorts[0] != (PortCount{80, 1}) {
		t.Errorf("ports = %+v", got.TopPorts)
	}
	if len(got.TopPeers) != 3 || got.TopPeers[0] != (PeerCount{"10.0.0.1", 3}) {
		t.Errorf("peers = %+v", got.TopPeers)
	}
	// 10.0.0.1 kaynak: portlar sayıya göre sıralı.
	g2, err := r.IPInfo(ctx, netip.MustParseAddr("10.0.0.1"), now)
	if err != nil {
		t.Fatal(err)
	}
	if len(g2.TopPorts) != 2 || g2.TopPorts[0] != (PortCount{443, 2}) || g2.TopPorts[1] != (PortCount{53, 1}) {
		t.Errorf("ports = %+v", g2.TopPorts)
	}
	if g2.Scope != "private" || g2.CC != "XL" {
		t.Errorf("özel = %s %s", g2.Scope, g2.CC)
	}
}

func TestIPInfo_NoGeoData(t *testing.T) {
	r, _, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	got, err := r.IPInfo(ctx, netip.MustParseAddr("8.8.8.8"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.CC != "" || got.ASN != 0 || got.Org != "" || got.Scope != "public" || got.Seen.Count != 0 || got.Seen.First != nil || got.Seen.Last != nil {
		t.Errorf("got = %+v", got)
	}
}

func TestIPInfo_Private(t *testing.T) {
	r, _, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	got, err := r.IPInfo(ctx, netip.MustParseAddr("192.168.1.20"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	if got.Scope != "private" || got.CC != "XL" {
		t.Errorf("got = %+v", got)
	}
	got, err = r.IPInfo(ctx, netip.MustParseAddr("224.0.0.5"), time.Now())
	if err != nil || got.Scope != "reserved" || got.CC != "XR" {
		t.Errorf("got = %+v err = %v", got, err)
	}
}

func TestIPInfo_DictionaryMissing(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn) // sözlük yok
	got, err := r.IPInfo(ctx, netip.MustParseAddr("192.168.1.20"), time.Now())
	if err != nil || got.CC != "" || got.Scope != "private" {
		t.Errorf("got = %+v err = %v", got, err)
	}
}

func TestTypeCounts(t *testing.T) {
	r, conn, _ := geoReader(t)
	now := time.Now().UTC()
	mk := func(ts time.Time, typ, sub string, sid uint64) model.Log {
		return model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: typ, Subtype: sub, SessionID: sid, Raw: "x"}
	}
	logs := []model.Log{
		mk(now.Add(-time.Hour), "traffic", "forward", 1), mk(now.Add(-2*time.Hour), "traffic", "forward", 2),
		mk(now.Add(-time.Hour), "event", "system", 3), mk(now.Add(-25*time.Hour), "traffic", "forward", 4),
	}
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	got, err := r.TypeCounts(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 || got[0] != (TypeCount{"event", "system", 1}) || got[1] != (TypeCount{"traffic", "forward", 2}) {
		t.Errorf("got = %+v", got)
	}
}
