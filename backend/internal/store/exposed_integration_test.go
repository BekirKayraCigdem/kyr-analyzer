package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/migrations"
)

func TestExposed(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	add := func(ago time.Duration, src, dst string, port uint16, rcvd uint64, f func(*model.Log)) {
		l := model.Log{Ts: now.Add(-ago), DevID: "FG1", VD: "root", Type: "traffic", Subtype: "forward", Action: "close", SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst), DstPort: port,
			Proto: 6, RcvdByte: rcvd, RcvdDelta: rcvd, SrcCountry: "Brazil", SrcIntf: "wan1", DstIntf: "dmz", SrcIntfRole: "wan", DstIntfRole: "dmz", PolicyID: 12, PolicyName: "web", Service: "X", SessionID: uint64(len(logs) + 1), Raw: "x"}
		l.ReceivedAt = l.Ts
		if f != nil {
			f(&l)
		}
		logs = append(logs, l)
	}
	vip := func(l *model.Log) {
		l.TranDisp = "dnat"
		l.Extra = map[string]string{"tranip": "10.0.0.5", "tranport": "3389"}
	}
	const D = 24 * time.Hour
	add(20*D, "8.8.8.8", "10.0.0.7", 443, 5000, nil)                                                                                                // eski servis
	add(time.Hour, "8.8.8.8", "10.0.0.7", 443, 5000, nil)                                                                                           //
	add(20*time.Minute, "8.8.8.8", "203.0.113.5", 50389, 5000, vip)                                                                                 // yeni, yönlendirilmiş RDP
	add(20*time.Minute, "8.8.4.4", "203.0.113.5", 50389, 60, vip)                                                                                   // yanıtsız deneme
	add(5*time.Hour, "8.8.4.4", "203.0.113.5", 50389, 60, vip)                                                                                      // servis açılmadan önceki deneme "yeni"yi gizlemez
	add(time.Hour, "8.8.8.8", "203.0.113.9", 25, 900, nil)                                                                                          // NAT'sız genel adresli sunucu
	add(time.Hour, "8.8.8.8", "203.0.113.1", 10443, 900, func(l *model.Log) { l.Subtype, l.DstIntf, l.DstIntfRole = "local", "root", "undefined" }) // cihazın kendisi
	// Servis olmayanlar
	add(time.Hour, "203.0.113.1", "8.8.8.8", 53, 900, func(l *model.Log) {
		l.Subtype, l.SrcIntf, l.SrcIntfRole, l.DstIntfRole = "local", "root", "undefined", "wan"
	})
	add(time.Hour, "8.8.8.8", "10.0.0.8", 445, 0, func(l *model.Log) { l.Action = "deny" })
	add(time.Hour, "10.0.0.9", "10.0.0.8", 445, 900, nil)
	add(time.Hour, "10.0.0.9", "8.8.8.8", 443, 900, nil)
	add(time.Hour, "8.8.8.8", "10.0.0.8", 0, 900, func(l *model.Log) { l.Proto = 1 })
	for p := uint16(9000); p < 9020; p++ { // yanıtsız portlar toplanır
		add(time.Hour, "8.8.8.8", "10.0.0.30", p, 0, nil)
	}
	attack := func(dst string, port uint16, action string) {
		add(time.Hour, "9.9.9.9", dst, port, 0, func(l *model.Log) { l.Type, l.Subtype, l.Action, l.Attack = "utm", "ips", action, "Imza" })
	}
	attack("10.0.0.5", 3389, "dropped")
	attack("203.0.113.5", 50389, "detected")
	attack("10.0.0.99", 80, "dropped") // servisi olmayan hedef
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		l, since, err := r.Exposed(ctx, now.Add(-7*D), now, nil)
		if err != nil {
			t.Fatal(err)
		}
		by := map[string]ExposedService{}
		for _, s := range l {
			by[s.IP] = s
		}
		if len(l) != 5 || len(by) != 5 {
			t.Fatalf("%s: %d servis: %+v", when, len(l), l)
		}
		rdp := by["10.0.0.5"]
		if rdp.Port != 3389 || len(rdp.Public) != 1 || rdp.Public[0] != "203.0.113.5:50389" || rdp.Sessions != 3 || rdp.Answered != 1 || rdp.Srcs != 2 || rdp.Attacks != 2 || rdp.AttacksPassed != 1 ||
			len(rdp.Signatures) != 1 || len(rdp.Policies) != 1 || rdp.Policies[0] != "12|web" || len(rdp.Countries) != 1 {
			t.Errorf("%s: rdp = %+v", when, rdp)
		}
		if w := by["10.0.0.7"]; w.Sessions != 1 || now.Sub(w.First) < 19*D || w.Attacks != 0 {
			t.Errorf("%s: web = %+v", when, w)
		}
		if !by["203.0.113.1"].Local || by["203.0.113.9"].Local {
			t.Errorf("%s: cihazın kendi servisi", when)
		}
		if m := by["10.0.0.30"]; m.Ports != 20 || m.Port != 0 || m.Sessions != 20 {
			t.Errorf("%s: toplanan = %+v", when, m)
		}
		if now.Sub(since["FG1"]) < 19*D {
			t.Errorf("%s: cihaz başlangıcı %v", when, since)
		}
	}
	check("canlı")
	if l, _, err := r.Exposed(ctx, now.Add(-7*D), now, []string{"yok"}); err != nil || len(l) != 0 {
		t.Errorf("cihaz süzgeci = %v %v", l, err)
	}
	n, err := r.NewExposed(ctx, now.Add(-30*D), now.Add(-30*time.Minute), now)
	if err != nil || len(n) != 1 || n[0].Value != "10.0.0.5:3389" || n[0].Extra != RiskRemote || n[0].Count != 1 {
		t.Errorf("yeni açılan = %+v %v", n, err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version = '0036_exposed.sql' SETTINGS mutations_sync = 1"); err != nil {
		t.Fatal(err)
	}
	if a, err := Migrate(ctx, conn, migrations.FS); err != nil || len(a) != 1 {
		t.Fatalf("yeniden migration = %v %v", a, err)
	}
	check("geriye dönük")
}
