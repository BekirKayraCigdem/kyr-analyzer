package store

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/migrations"
)

func TestUploads(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	var db string
	q1(t, ctx, conn, "SELECT currentDatabase()", &db)
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	for _, q := range []string{"INSERT INTO geo_asn VALUES ('::ffff:81.0.0.0/104', 100, 'Bulut AS'), ('::ffff:82.0.0.0/104', 200, 'Yeni Barindirma')", "INSERT INTO geo_country VALUES ('::ffff:82.0.0.0/104', 'NL')"} {
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	for _, d := range []string{"geo_asn_dict", "geo_country_dict"} {
		if err := r.ReloadGeoDict(ctx, d); err != nil {
			t.Fatal(err)
		}
	}
	const D, MB = 24 * time.Hour, uint64(1 << 20)
	now := time.Now().UTC().Truncate(D).Add(12 * time.Hour) // gün sınırından uzak
	if now.After(time.Now()) {
		now = now.Add(-D)
	}
	var logs []model.Log
	add := func(ago time.Duration, src, dst string, port uint16, sent uint64, f func(*model.Log)) {
		l := model.Log{Ts: now.Add(-ago), DevID: "FG1", Type: "traffic", Subtype: "forward", Action: "close", LogID: "0000000013", SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst), DstPort: port,
			Proto: 6, SentByte: sent, SentDelta: sent, RcvdDelta: 10, SessionID: uint64(len(logs) + 1), Raw: "x"}
		l.ReceivedAt = l.Ts
		if f != nil {
			f(&l)
		}
		logs = append(logs, l)
	}
	for d := 1; d <= 9; d++ {
		add(time.Duration(d)*D, "10.0.0.5", "81.1.1.1", 443, 20*MB, func(l *model.Log) { l.User = "ali" })
	}
	add(20*time.Minute, "10.0.0.5", "81.9.9.9", 443, 200*MB, nil)                                                                                 // aynı kurumun başka adresi: yeni değil
	add(20*time.Minute, "10.0.0.5", "82.1.1.1", 443, 150*MB, func(l *model.Log) { l.App, l.AppCat, l.User = "Dropbox", "Storage.Backup", "ali" }) // yeni kurum
	add(3*D, "10.0.0.5", "82.1.1.1", 443, MB, nil)                                                                                                // küçük tanışıklık
	add(20*time.Minute, "10.0.0.6", "83.1.1.1", 22, 300*MB, nil)                                                                                  // kurumu bilinmeyen, geçmişsiz cihaz
	add(4*D, "10.0.0.7", "82.1.1.1", 443, 60*MB, nil)                                                                                             // başka cihaz aynı kuruma göndermiş
	add(time.Hour, "10.0.0.5", "85.1.1.1", 443, 1000, nil)                                                                                        // küçük: hedefi tutulmaz
	// Dışarıya gönderim olmayanlar
	add(time.Hour, "10.0.0.5", "10.0.0.6", 445, 900*MB, nil)
	add(time.Hour, "81.1.1.1", "10.0.0.6", 443, 900*MB, nil)
	add(time.Hour, "10.0.0.5", "82.1.1.1", 443, 900*MB, func(l *model.Log) { l.Action = "deny" })
	utm := func(sub, app, action, dir, file string) {
		add(time.Hour, "10.0.0.5", "82.1.1.1", 443, 0, func(l *model.Log) {
			l.Type, l.Subtype, l.App, l.Action = "utm", sub, app, action
			l.Extra = map[string]string{"filename": file, "direction": dir, "filesize": "2048"}
		})
	}
	utm("dlp", "", "block", "outgoing", "maas.xlsx")
	utm("app-ctrl", "Dropbox_File.Upload", "pass", "outgoing", "plan.pdf")
	utm("app-ctrl", "Dropbox", "pass", "outgoing", "gezinme")
	utm("file-filter", "", "block", "incoming", "indirilen.exe")
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		p, err := r.UploadReport(ctx, now.Add(-7*D), now, []string{"FG1"})
		if err != nil {
			t.Fatal(err)
		}
		// Dönem bugün dahil 7 gündür: 6 eski gün × 20 MB.
		if want := (120+200+150+1+300+60)*MB + 1000; p.Total != want || p.Prev != 60*MB || p.HostCount != 3 || len(p.Days) != 7 || len(p.Hosts) != 3 {
			t.Fatalf("%s: toplam %d (beklenen %d), önceki %d, cihaz %d, gün %d", when, p.Total, want, p.Prev, p.HostCount, len(p.Days))
		}
		for i, d := range p.Days {
			if want := now.Truncate(D).Add(time.Duration(i-6) * D); d.Day.UnixMilli() != want.UnixMilli() {
				t.Errorf("%s: gün %d = %v, beklenen %v", when, i, d.Day, want)
			}
		}
		if want := now.Truncate(D).Add(-9 * D); !p.Since.Equal(want) {
			t.Errorf("%s: ilk gün = %v, beklenen %v", when, p.Since, want)
		}
		h := p.Hosts[0]
		if h.IP != "10.0.0.5" || h.Prev != 60*MB || h.Dests != 2 || h.Days != 7 || len(h.Users) != 1 || h.Users[0] != "ali" || h.TopDest != "Bulut AS" || len(h.Channels) != 2 || h.Channels[0] != (Named{"web", 321*MB + 1000}) || h.Channels[1] != (Named{"storage", 150 * MB}) {
			t.Errorf("%s: cihaz = %+v", when, h)
		}
		by := map[string]UploadDest{}
		for _, d := range p.Dests {
			by[d.Key] = d
		}
		if d := by["AS200"]; len(by) != 4 || d.Org != "Yeni Barindirma" || d.Hosts != 2 || d.Bytes != 211*MB || len(d.Countries) != 1 || d.Countries[0] != "NL" || len(d.Apps) != 1 || !d.First.Equal(now.Add(-4*D)) {
			t.Errorf("%s: hedef = %+v (%d)", when, d, len(by))
		}
		if d := by["83.1.1.1"]; d.Bytes != 300*MB || d.Channels[0].Name != "transfer" || !d.First.Equal(now.Add(-20*time.Minute)) {
			t.Errorf("%s: adres hedefi = %+v", when, d)
		}
		if d := by[""]; d.Bytes != 1000 || len(d.IPs) != 0 {
			t.Errorf("%s: küçük aktarımlar = %+v", when, d)
		}
	}
	check("canlı")

	det, err := r.UploadDetail(ctx, "10.0.0.6", now.Add(-7*D), now, nil)
	if err != nil || len(det.Days) != 1 || len(det.Dests) != 1 || det.Dests[0].Key != "83.1.1.1" {
		t.Errorf("ayrıntı = %+v %v", det, err)
	}
	files, err := r.FileEvents(ctx, "10.0.0.5", now.Add(-7*D), now, nil, 10)
	if err != nil || len(files) != 2 || files[0].Size != 2048 || files[0].Org != "Yeni Barindirma" || files[0].File == "gezinme" || files[1].File == "gezinme" {
		t.Errorf("dosyalar = %+v %v", files, err)
	}
	nu, err := r.NewUploads(ctx, now.Add(-30*D), now.Add(-time.Hour), now, 100*MB)
	if err != nil || len(nu) != 2 {
		t.Fatalf("yeni hedefler = %+v %v", nu, err)
	}
	if u := nu[0]; u.IP != "10.0.0.6" || u.Days != 0 || u.Channel != "transfer" || u.Org != "" || u.Dst != "83.1.1.1" {
		t.Errorf("geçmişsiz cihaz = %+v", u)
	}
	if u := nu[1]; u.IP != "10.0.0.5" || u.Days != 9 || u.Others != 1 || u.Channel != "storage" || u.Org != "Yeni Barindirma" || u.Bytes != 150*MB || len(u.Users) != 1 {
		t.Errorf("yeni hedef = %+v", u)
	}
	slow, err := r.SlowUploads(ctx, now.Add(-time.Second), 320*MB)
	if err != nil || len(slow) != 1 || slow[0].IP != "10.0.0.5" || slow[0].PastPeak != 21*MB || slow[0].Days != 9 || slow[0].Bytes != 350*MB+1000 || slow[0].TopHour < 350*MB {
		t.Errorf("gün = %+v %v", slow, err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version = '0038_uploads.sql' SETTINGS mutations_sync = 1"); err != nil {
		t.Fatal(err)
	}
	if a, err := Migrate(ctx, conn, migrations.FS); err != nil || len(a) != 1 {
		t.Fatalf("yeniden migration = %v %v", a, err)
	}
	check("geriye dönük")
}

func TestUploadChannel(t *testing.T) {
	conn, ctx := migrated(t)
	for _, c := range []struct {
		app, cat string
		port     uint16
		want     string
	}{{"Google.Drive_File.Upload", "Storage.Backup", 443, "storage"}, {"mega", "", 443, "storage"}, {"Omega.App", "Business", 443, "web"}, {"Xbox", "Game", 443, "web"}, {"BitTorrent", "P2P", 0, "p2p"},
		{"SSH", "Network.Service", 22, "transfer"}, {"", "", 21, "transfer"}, {"AnyDesk", "Remote.Access", 443, "remote"}, {"SMTPS", "Email", 465, "mail"}, {"IPSEC", "Network.Service", 4500, "tunnel"},
		{"Tor", "Proxy", 443, "tunnel"}, {"Monitor.Tool", "", 443, "web"}, {"Zoom", "Video/Audio", 8801, "other"}, {"dropbox-uploading", "file-sharing", 443, "storage"}} {
		var got string
		if err := conn.QueryRow(ctx, "SELECT "+uploadChannel+" FROM (SELECT ? AS app, ? AS appcat, toUInt16(?) AS port)", c.app, c.cat, c.port).Scan(&got); err != nil {
			t.Fatal(err)
		}
		if got != c.want {
			t.Errorf("%s/%s/%d = %s, beklenen %s", c.app, c.cat, c.port, got, c.want)
		}
	}
}
