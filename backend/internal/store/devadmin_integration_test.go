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
	for _, id := range []string{"A", "ip:1.2.3.4"} {
		if _, ok, err := da.Get(ctx, id); err != nil || ok {
			t.Errorf("silinen %s hâlâ bulunuyor: %v %v", id, ok, err)
		}
	}
	// devices satırı silinir; device_meta'da yalnız mezar taşı kalır.
	deadline := time.Now().Add(15 * time.Second)
	for {
		var n uint64
		q1(t, ctx, conn, `SELECT (SELECT count() FROM devices) + (SELECT count() FROM device_meta FINAL WHERE deleted = 0)`, &n)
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
			// Hafif DELETE yalnız _row_exists maskesini yazar (§7.1); tüm sütunları yeniden yazan
			// klasik ALTER DELETE değil.
			if strings.Contains(c, "FGT1") && strings.Contains(c, "_row_exists") {
				found = true
			}
		}
		if !found {
			t.Errorf("%s için FGT1 mutasyonu yok: %v", tb, cmds[tb])
		}
	}
	ipFound := false
	for _, c := range cmds["logs"] {
		if strings.Contains(c, "10.1.1.1") && strings.Contains(c, "devid") && strings.Contains(c, "_row_exists") {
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

// Silme ile collector'ın kayıt defteri yenilemesi arasındaki pencerede collector cihazı
// eski bellek kaydıyla (eski first_seen) devices'a yeniden yazabilir. Mezar taşı bu satırı
// kayıt defterinde, listede ve Get'te gizler; silmeden sonra ilk kez görülen (yeni
// first_seen) kayıt ise auto modundaki yeniden kaydolmadır ve görünür.
func TestDeviceAdmin_DeleteTombstoneBeatsCollectorUpsert(t *testing.T) {
	conn, ctx := migrated(t)
	w := NewWriter(conn)
	da := NewDeviceAdmin(conn)
	ip := netip.MustParseAddr
	old := time.Now().UTC().Add(-time.Hour).Truncate(time.Millisecond)
	dev := model.Device{DevID: "A", DevName: "fw-a", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: old, LastSeen: old}
	if err := w.UpsertDevices(ctx, []model.Device{dev}); err != nil {
		t.Fatal(err)
	}
	if err := da.Put(ctx, DeviceMeta{DevID: "A", SourceIP: ip("10.0.0.1"), Note: "eski not", Status: "active", Origin: "auto"}); err != nil {
		t.Fatal(err)
	}
	if err := da.Delete(ctx, "A"); err != nil {
		t.Fatal(err)
	}
	// Pencere: collector'ın eski kaydıyla yenileme upsert'i (silme mutasyonundan sonra yazılan parça).
	dev.LastSeen = time.Now().UTC().Truncate(time.Millisecond)
	if err := w.UpsertDevices(ctx, []model.Device{dev}); err != nil {
		t.Fatal(err)
	}
	reg, err := w.LoadRegistry(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Active["A"]; ok {
		t.Fatal("silinen cihaz collector upsert'iyle yeniden kayıtlı oldu")
	}
	if _, ok := reg.ActiveIPs[ip("10.0.0.1")]; ok {
		t.Error("silinen cihazın IP'si ActiveIPs'te")
	}
	if !reg.Tombstoned("A", old) {
		t.Errorf("Deleted = %v", reg.Deleted)
	}
	rows, err := NewReader(conn).Devices(ctx, time.Now())
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range rows {
		if r.Devid == "A" {
			t.Fatalf("silinen cihaz listede: %+v", r)
		}
	}
	if _, ok, err := da.Get(ctx, "A"); err != nil || ok {
		t.Fatalf("silinen cihaz Get: %v %v", ok, err)
	}

	// auto modunda yeniden kaydolma: first_seen silmeden sonra.
	time.Sleep(5 * time.Millisecond)
	fresh := time.Now().UTC().Truncate(time.Millisecond)
	if err := w.UpsertDevices(ctx, []model.Device{{DevID: "A", DevName: "fw-a", SourceIP: ip("10.0.0.1"), Transport: "udp", FirstSeen: fresh, LastSeen: fresh}}); err != nil {
		t.Fatal(err)
	}
	if reg, err = w.LoadRegistry(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Active["A"]; !ok {
		t.Fatal("yeniden kaydolan cihaz aktif olmalı")
	}
	if rows, err = NewReader(conn).Devices(ctx, time.Now()); err != nil {
		t.Fatal(err)
	}
	found := false
	for _, r := range rows {
		if r.Devid == "A" {
			found = true
			if r.Status != "active" || r.Origin != "auto" || r.Note != "" {
				t.Errorf("yeniden kaydolan = %+v", r)
			}
		}
	}
	if !found {
		t.Fatal("yeniden kaydolan cihaz listede yok")
	}
	if m, ok, err := da.Get(ctx, "A"); err != nil || !ok || m.Origin != "auto" || m.Status != "active" {
		t.Fatalf("yeniden kaydolan Get: %+v %v %v", m, ok, err)
	}

	// Elle yeniden ekleme mezar taşını ezer.
	if err := da.Put(ctx, DeviceMeta{DevID: "B", Note: "elle", Status: "active", Origin: "manual"}); err != nil {
		t.Fatal(err)
	}
	if err := da.Delete(ctx, "B"); err != nil {
		t.Fatal(err)
	}
	if err := da.Put(ctx, DeviceMeta{DevID: "B", Note: "yeniden", Status: "active", Origin: "manual"}); err != nil {
		t.Fatal(err)
	}
	if m, ok, err := da.Get(ctx, "B"); err != nil || !ok || m.Note != "yeniden" {
		t.Fatalf("yeniden eklenen B: %+v %v %v", m, ok, err)
	}
	if reg, err = w.LoadRegistry(ctx); err != nil {
		t.Fatal(err)
	}
	if _, ok := reg.Active["B"]; !ok || reg.Tombstoned("B", time.Time{}) {
		t.Fatalf("yeniden eklenen B aktif olmalı: %v %v", reg.Active, reg.Deleted)
	}
}

// Reddedilme geçmişi 30 gün durur; sonradan kaydedilen gönderici listede kalmaz. Engelli
// gönderici kalır (listeden engeli kaldırılabilir). Silinen cihazın silmeden önceki
// geçmişi geri gelmez, silmeden sonra yeniden reddedilirse görünür.
func TestUnknownSenders_HidesRegistered(t *testing.T) {
	conn, ctx := migrated(t)
	w, da, r := NewWriter(conn), NewDeviceAdmin(conn), NewReader(conn)
	ip := netip.MustParseAddr
	now := time.Now().UTC().Truncate(time.Millisecond)
	us := func(addr, id string, at time.Time) model.UnknownSender {
		return model.UnknownSender{Day: at.Truncate(24 * time.Hour), SourceIP: ip(addr), DevID: id, Count: 1, FirstSeen: at, LastSeen: at}
	}
	old := now.Add(-time.Hour)
	if err := w.InsertUnknownSenders(ctx, []model.UnknownSender{
		us("10.0.0.1", "MANUAL", old), us("10.0.0.2", "AUTO", old), us("10.0.0.3", "BLOCKED", old),
		us("10.0.0.4", "", old), us("10.0.0.5", "NEW", old), us("10.0.0.6", "", old), us("10.0.0.7", "DELETED", old),
		us("10.0.0.4", "SERIAL", old), // IP ile kayıtlı adresten seri numaralı satır
	}); err != nil {
		t.Fatal(err)
	}
	if err := w.UpsertDevices(ctx, []model.Device{{DevID: "AUTO", SourceIP: ip("10.0.0.2"), Transport: "tcp", FirstSeen: now, LastSeen: now}}); err != nil {
		t.Fatal(err)
	}
	for _, m := range []DeviceMeta{
		{DevID: "MANUAL", Status: "active", Origin: "manual"}, // elle ekleme: kaynak IP yok
		{DevID: "BLOCKED", Status: "blocked", Origin: "manual"},
		{DevID: "ip:10.0.0.4", SourceIP: ip("10.0.0.4"), Status: "active", Origin: "manual"},
		{DevID: "DELETED", Status: "active", Origin: "manual"},
	} {
		if err := da.Put(ctx, m); err != nil {
			t.Fatal(err)
		}
	}
	if err := da.Delete(ctx, "DELETED"); err != nil {
		t.Fatal(err)
	}
	check := func(want ...string) {
		t.Helper()
		list, err := r.UnknownSenders(ctx)
		if err != nil {
			t.Fatal(err)
		}
		got := map[string]bool{}
		for _, u := range list {
			got[u.SourceIP.String()+"|"+u.DevID] = true
		}
		if len(got) != len(want) {
			t.Errorf("liste = %v, beklenen %v", got, want)
		}
		for _, k := range want {
			if !got[k] {
				t.Errorf("%s listede yok: %v", k, got)
			}
		}
	}
	check("10.0.0.3|BLOCKED", "10.0.0.5|NEW", "10.0.0.6|")
	if err := w.InsertUnknownSenders(ctx, []model.UnknownSender{us("10.0.0.7", "DELETED", now.Add(time.Minute))}); err != nil {
		t.Fatal(err)
	}
	check("10.0.0.3|BLOCKED", "10.0.0.5|NEW", "10.0.0.6|", "10.0.0.7|DELETED")
}

// IP ile eklenen cihaz log gönderince seri numarasıyla tek satır görünür; ad ve not korunur.
func TestDevices_IPRowMergesIntoSerial(t *testing.T) {
	conn, ctx := migrated(t)
	w, da, r := NewWriter(conn), NewDeviceAdmin(conn), NewReader(conn)
	ip := netip.MustParseAddr
	now := time.Now().UTC().Truncate(time.Millisecond)
	for id, a := range map[string]string{"10.0.0.4": "10.0.0.4", "ip:10.0.0.5": "10.0.0.5"} { // ilki kimlik alanına yazılmış adres
		if err := da.Put(ctx, DeviceMeta{DevID: id, SourceIP: ip(a), DevName: "ad " + a, Note: "not " + a, Status: "active", Origin: "manual"}); err != nil {
			t.Fatal(err)
		}
	}
	if reg, err := w.LoadRegistry(ctx); err != nil || !reg.ActiveByIP(ip("10.0.0.4")) || !reg.ActiveByIP(ip("10.0.0.5")) {
		t.Fatalf("LoadRegistry: %+v %v", reg, err)
	}
	if err := w.UpsertDevices(ctx, []model.Device{{DevID: "SERIAL", DevName: "PA", Vendor: model.VendorPaloAlto, SourceIP: ip("10.0.0.4"), Transport: "udp", FirstSeen: now.Add(-time.Hour), LastSeen: now}}); err != nil {
		t.Fatal(err)
	}
	got, err := r.Devices(ctx, now)
	if err != nil || len(got) != 2 || got[0].Devid != "SERIAL" || got[0].Devname != "ad 10.0.0.4" || got[0].Note != "not 10.0.0.4" || got[1].Devid != "ip:10.0.0.5" || got[1].LastSeen.Unix() > 0 {
		t.Fatalf("Devices: %+v %v", got, err)
	}
	if err := da.Delete(ctx, "SERIAL"); err != nil {
		t.Fatal(err)
	}
	if got, err = r.Devices(ctx, now); err != nil || len(got) != 2 || got[0].LastSeen.Unix() > 0 || got[1].LastSeen.Unix() > 0 {
		t.Fatalf("silince IP kaydı dönmeli: %+v %v", got, err)
	}
}
