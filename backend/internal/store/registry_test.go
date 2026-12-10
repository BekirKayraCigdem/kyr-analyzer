package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestLoadRegistry(t *testing.T) {
	conn, ctx := migrated(t)
	w := NewWriter(conn)
	ip := netip.MustParseAddr
	now := time.Now().UTC().Truncate(time.Millisecond)

	if err := w.UpsertDevices(ctx, []model.Device{
		{DevID: "A", DevName: "fw-a", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: now, LastSeen: now},
		{DevID: "C", DevName: "fw-c", SourceIP: ip("10.0.0.3"), Transport: "udp", FirstSeen: now, LastSeen: now},
	}); err != nil {
		t.Fatal(err)
	}
	// device_meta: C engellenir (devices'ta da var: blocked kazanır), D manuel aktif,
	// ip:10.0.0.8 aktif IP kaydı, ip:10.0.0.9 engelli IP kaydı.
	ins := func(devid, sip, status string, at time.Time) {
		t.Helper()
		if err := conn.Exec(ctx, `INSERT INTO device_meta (devid, source_ip, devname, note, status, origin, updated_at) VALUES (?, ?, '', '', ?, 'manual', ?)`,
			devid, toV6(ip(sip)), status, at); err != nil {
			t.Fatal(err)
		}
	}
	ins("C", "10.0.0.3", "active", now.Add(-time.Minute)) // eski sürüm, FINAL ile ezilir
	ins("C", "10.0.0.3", "blocked", now)
	ins("D", "10.0.0.4", "active", now)
	ins("ip:10.0.0.8", "10.0.0.8", "active", now)
	ins("ip:10.0.0.9", "10.0.0.9", "blocked", now)

	reg, err := w.LoadRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	has := func(m map[string]struct{}, k string) bool { _, ok := m[k]; return ok }
	hasIP := func(m map[netip.Addr]struct{}, s string) bool { _, ok := m[ip(s)]; return ok }

	for _, id := range []string{"A", "D", "ip:10.0.0.8"} {
		if !has(reg.Active, id) {
			t.Errorf("Active %q yok: %v", id, reg.Active)
		}
	}
	if has(reg.Active, "C") {
		t.Error("engelli C Active'te olmamalı (blocked kazanır)")
	}
	if !has(reg.Blocked, "C") || !has(reg.Blocked, "ip:10.0.0.9") || len(reg.Blocked) != 2 {
		t.Errorf("Blocked = %v", reg.Blocked)
	}
	for _, s := range []string{"10.0.0.1", "10.0.0.4", "10.0.0.8"} {
		if !hasIP(reg.ActiveIPs, s) {
			t.Errorf("ActiveIPs %s yok: %v", s, reg.ActiveIPs)
		}
	}
	if hasIP(reg.ActiveIPs, "10.0.0.3") {
		t.Error("engelli C'nin IP'si ActiveIPs'te olmamalı")
	}
	if !hasIP(reg.BlockedIPs, "10.0.0.9") || len(reg.BlockedIPs) != 1 {
		t.Errorf("BlockedIPs yalnız ip: kayıtlarından gelir: %v", reg.BlockedIPs)
	}
}

func TestInsertUnknownSenders(t *testing.T) {
	conn, ctx := migrated(t)
	w := NewWriter(conn)
	now := time.Now().UTC().Truncate(time.Millisecond)
	day := now.Truncate(24 * time.Hour)
	mk := func(n uint64, first, last time.Time, sample string) model.UnknownSender {
		return model.UnknownSender{Day: day, SourceIP: netip.MustParseAddr("10.1.1.1"), DevID: "Z", DevName: "fw-z",
			Count: n, FirstSeen: first, LastSeen: last, Sample: sample}
	}
	if err := w.InsertUnknownSenders(ctx, nil); err != nil {
		t.Fatal(err)
	}
	if err := w.InsertUnknownSenders(ctx, []model.UnknownSender{mk(3, now.Add(-time.Hour), now.Add(-30*time.Minute), "s1")}); err != nil {
		t.Fatal(err)
	}
	if err := w.InsertUnknownSenders(ctx, []model.UnknownSender{mk(4, now.Add(-2*time.Hour), now, "s2")}); err != nil {
		t.Fatal(err)
	}
	var cnt uint64
	var first, last time.Time
	var sample string
	q1(t, ctx, conn, `SELECT sum(cnt), min(first_seen), max(last_seen), any(sample) FROM unknown_senders FINAL`, &cnt, &first, &last, &sample)
	if cnt != 7 || !first.Equal(now.Add(-2*time.Hour)) || !last.Equal(now) || sample != "s2" {
		t.Fatalf("cnt=%d first=%v last=%v sample=%q", cnt, first, last, sample)
	}
}
