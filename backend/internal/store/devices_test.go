package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestDevices(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	ip := netip.MustParseAddr
	w := NewWriter(conn)

	devs := []model.Device{
		{DevID: "A", DevName: "fw-a", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: now.Add(-48 * time.Hour), LastSeen: now.Add(-time.Minute)},
		{DevID: "B", DevName: "fw-b", SourceIP: ip("10.0.0.2"), Transport: "tcp", FirstSeen: now.Add(-48 * time.Hour), LastSeen: now.Add(-time.Hour)},
		{DevID: "C", DevName: "fw-c", SourceIP: ip("10.0.0.3"), Transport: "udp", FirstSeen: now.Add(-72 * time.Hour), LastSeen: now.Add(-30 * time.Hour)},
		// A için eski sürüm: FINAL en yeni last_seen'i seçmeli.
		{DevID: "A", DevName: "fw-a-old", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: now.Add(-48 * time.Hour), LastSeen: now.Add(-5 * time.Hour)},
	}
	if err := w.UpsertDevices(ctx, devs); err != nil {
		t.Fatal(err)
	}
	mk := func(dev string, off time.Duration, sent, rcvd uint64) model.Log {
		return model.Log{Ts: now.Add(off), ReceivedAt: now.Add(off), DevID: dev, VD: "root", Type: "traffic",
			Action: "accept", LogID: "0000000013", SentDelta: sent, RcvdDelta: rcvd, Raw: "x"}
	}
	logs := []model.Log{
		mk("A", -10*time.Minute, 100, 10),
		mk("A", -30*time.Minute, 200, 20),
		mk("A", -3*time.Hour, 300, 30),  // 24 sa içinde, 60 dk dışında
		mk("A", -30*time.Hour, 999, 99), // 24 sa dışında
		mk("B", -20*time.Minute, 5, 5),
	}
	// VPN birikimli sayacı log sayılır, baytı trafiğe girmez.
	vpn := mk("B", -20*time.Minute, 5_000_000, 5_000_000)
	vpn.Type, vpn.Subtype, vpn.Action = "event", "vpn", "tunnel-stats"
	logs = append(logs, vpn)
	if err := w.InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}

	got, err := NewReader(conn).Devices(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 3 {
		t.Fatalf("%d cihaz: %+v", len(got), got)
	}
	if got[0].Devid != "A" || got[1].Devid != "B" || got[2].Devid != "C" {
		t.Fatalf("sıra (LastSeen azalan): %+v", got)
	}
	a := got[0]
	if a.Devname != "fw-a" || a.SourceIP != "10.0.0.1" || a.Transport != "udp" {
		t.Errorf("A = %+v", a)
	}
	if a.Logs24h != 3 || a.Bytes24h != 660 {
		t.Errorf("A 24h = %d/%d, want 3/660", a.Logs24h, a.Bytes24h)
	}
	if want := 2.0 / 3600; a.EPS1h != want {
		t.Errorf("A EPS1h = %v, want %v", a.EPS1h, want)
	}
	if got[1].Logs24h != 2 || got[1].Bytes24h != 10 {
		t.Errorf("B = %+v", got[1])
	}
	c := got[2]
	if c.Logs24h != 0 || c.Bytes24h != 0 || c.EPS1h != 0 {
		t.Errorf("C sıfır olmalı: %+v", c)
	}
	if !a.LastSeen.Equal(now.Add(-time.Minute)) {
		t.Errorf("A.LastSeen = %v", a.LastSeen)
	}
}
