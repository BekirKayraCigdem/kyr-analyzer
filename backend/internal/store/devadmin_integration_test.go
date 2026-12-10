package store

import (
	"net/netip"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestDeviceList_MergesMeta(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	ip := netip.MustParseAddr
	w := NewWriter(conn)
	if err := w.UpsertDevices(ctx, []model.Device{
		{DevID: "A", DevName: "fw-a", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: now, LastSeen: now},
		{DevID: "B", DevName: "fw-b", SourceIP: ip("10.0.0.2"), Transport: "udp", FirstSeen: now, LastSeen: now.Add(-time.Hour)},
	}); err != nil {
		t.Fatal(err)
	}
	da := NewDeviceAdmin(conn)
	for _, m := range []DeviceMeta{
		{DevID: "A", SourceIP: ip("10.0.0.1"), DevName: "Merkez FW", Note: "ana", Status: "active", Origin: "auto"},
		{DevID: "B", SourceIP: ip("10.0.0.2"), Status: "active", Origin: "auto"},
		{DevID: "B", SourceIP: ip("10.0.0.2"), Note: "arızalı", Status: "blocked", Origin: "auto"}, // son yazım kazanır
		{DevID: "ip:192.168.1.254", SourceIP: ip("192.168.1.254"), Note: "yeni", Status: "active", Origin: "manual"},
	} {
		if err := da.Put(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	got, err := NewReader(conn).Devices(ctx, now)
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]DeviceRow{}
	for _, d := range got {
		by[d.Devid] = d
	}
	if len(got) != 3 {
		t.Fatalf("%d satır: %+v", len(got), got)
	}
	if a := by["A"]; a.Devname != "Merkez FW" || a.Note != "ana" || a.Status != "active" || a.KeyType != "devid" || a.SourceIP != "10.0.0.1" || a.Transport != "udp" {
		t.Errorf("A = %+v", a)
	}
	if b := by["B"]; b.Status != "blocked" || b.Note != "arızalı" || b.Devname != "fw-b" {
		t.Errorf("B = %+v", b)
	}
	m := by["ip:192.168.1.254"]
	if m.KeyType != "ip" || m.Origin != "manual" || m.SourceIP != "192.168.1.254" || m.Logs24h != 0 || m.Bytes24h != 0 || !m.LastSeen.Equal(time.Unix(0, 0)) && !m.LastSeen.IsZero() {
		t.Errorf("meta-only = %+v", m)
	}
	// Meta'sı olmayan cihaz: origin auto, status active.
	if err := w.UpsertDevices(ctx, []model.Device{{DevID: "C", DevName: "fw-c", SourceIP: ip("10.0.0.3"), Transport: "udp", FirstSeen: now, LastSeen: now}}); err != nil {
		t.Fatal(err)
	}
	got, _ = NewReader(conn).Devices(ctx, now)
	for _, d := range got {
		if d.Devid == "C" && (d.Origin != "auto" || d.Status != "active" || d.Note != "") {
			t.Errorf("C = %+v", d)
		}
	}
}

func TestDeviceAdmin_GetAndDelete(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	ip := netip.MustParseAddr
	if err := NewWriter(conn).UpsertDevices(ctx, []model.Device{{DevID: "A", DevName: "fw-a", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: now, LastSeen: now}}); err != nil {
		t.Fatal(err)
	}
	da := NewDeviceAdmin(conn)
	if _, ok, err := da.Get(ctx, "YOK"); err != nil || ok {
		t.Fatalf("yok: %v %v", ok, err)
	}
	m, ok, err := da.Get(ctx, "A") // yalnız devices'ta
	if err != nil || !ok || m.Origin != "auto" || m.Status != "active" || m.SourceIP != ip("10.0.0.1") {
		t.Fatalf("auto: %+v %v %v", m, ok, err)
	}
	if err := da.Put(ctx, DeviceMeta{DevID: "ip:1.2.3.4", SourceIP: ip("1.2.3.4"), DevName: "x", Note: "n", Status: "blocked", Origin: "manual"}); err != nil {
		t.Fatal(err)
	}
	m, ok, err = da.Get(ctx, "ip:1.2.3.4")
	if err != nil || !ok || m.Status != "blocked" || m.Origin != "manual" || m.Note != "n" || m.SourceIP != ip("1.2.3.4") {
		t.Fatalf("meta: %+v %v %v", m, ok, err)
	}
	if err := da.Delete(ctx, "A"); err != nil {
		t.Fatal(err)
	}
	if err := da.Delete(ctx, "ip:1.2.3.4"); err != nil {
		t.Fatal(err)
	}
	// Mutasyonlar asenkron; kısa süre bekle.
	deadline := time.Now().Add(15 * time.Second)
	for {
		var n uint64
		q1(t, ctx, conn, `SELECT (SELECT count() FROM devices) + (SELECT count() FROM device_meta)`, &n)
		if n == 0 {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("silme tamamlanmadı: %d satır", n)
		}
		time.Sleep(200 * time.Millisecond)
	}
}

func TestDeviceAdmin_PurgeIssuesMutations(t *testing.T) {
	conn, ctx := migrated(t)
	da := NewDeviceAdmin(conn)
	if err := da.Purge(ctx, "FGT1", netip.Addr{}); err != nil {
		t.Fatal(err)
	}
	if err := da.Purge(ctx, "ip:10.1.1.1", netip.MustParseAddr("10.1.1.1")); err != nil {
		t.Fatal(err)
	}
	rows, err := conn.Query(ctx, `SELECT table, command FROM system.mutations WHERE database = currentDatabase()`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	cmds := map[string][]string{}
	for rows.Next() {
		var tb, cmd string
		if err := rows.Scan(&tb, &cmd); err != nil {
			t.Fatal(err)
		}
		cmds[tb] = append(cmds[tb], cmd)
	}
	for _, tb := range []string{"logs", "events_1m", "events_1h", "apps_1h", "countries_1h", "threats_1h", "ips_1h", "ips_1d"} {
		found := false
		for _, c := range cmds[tb] {
			if strings.Contains(c, "FGT1") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s için FGT1 mutasyonu yok: %v", tb, cmds[tb])
		}
	}
	ipFound := false
	for _, c := range cmds["logs"] {
		if strings.Contains(c, "10.1.1.1") && strings.Contains(c, "devid") {
			ipFound = true
		}
	}
	if !ipFound {
		t.Errorf("logs için ip mutasyonu yok: %v", cmds["logs"])
	}
	for tb, c := range cmds {
		if tb != "logs" {
			for _, cmd := range c {
				if strings.Contains(cmd, "10.1.1.1") {
					t.Errorf("ip kaydı %s tablosuna dokunmamalı: %s", tb, cmd)
				}
			}
		}
	}
}

func TestUnknownSenders(t *testing.T) {
	conn, ctx := migrated(t)
	w := NewWriter(conn)
	ip := netip.MustParseAddr
	now := time.Now().UTC().Truncate(time.Millisecond)
	day := func(d int) time.Time { return time.Now().UTC().AddDate(0, 0, -d).Truncate(24 * time.Hour) }
	if err := w.InsertUnknownSenders(ctx, []model.UnknownSender{
		{Day: day(1), SourceIP: ip("10.5.5.5"), DevID: "FGX", DevName: "x", Count: 3, FirstSeen: now.Add(-30 * time.Hour), LastSeen: now.Add(-29 * time.Hour), Sample: "s1"},
		{Day: day(0), SourceIP: ip("10.5.5.5"), DevID: "FGX", DevName: "x", Count: 4, FirstSeen: now.Add(-2 * time.Hour), LastSeen: now.Add(-time.Hour), Sample: "s2"},
		{Day: day(0), SourceIP: ip("10.6.6.6"), DevID: "", Count: 1, FirstSeen: now, LastSeen: now, Sample: "ip-only"},
	}); err != nil {
		t.Fatal(err)
	}
	got, err := NewReader(conn).UnknownSenders(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("%d satır: %+v", len(got), got)
	}
	if got[0].SourceIP != ip("10.6.6.6") || got[0].DevID != "" { // last_seen azalan
		t.Errorf("sıra: %+v", got)
	}
	g := got[1]
	if g.SourceIP != ip("10.5.5.5") || g.DevID != "FGX" || g.Count != 7 || !g.FirstSeen.Equal(now.Add(-30*time.Hour)) || !g.LastSeen.Equal(now.Add(-time.Hour)) {
		t.Errorf("birleşik = %+v", g)
	}
}
