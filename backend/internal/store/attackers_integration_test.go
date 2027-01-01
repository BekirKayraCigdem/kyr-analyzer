package store

import (
	"net/netip"
	"os"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestAttackers(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	var db string
	q1(t, ctx, conn, "SELECT currentDatabase()", &db)
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	add := func(ago time.Duration, src, dst string, sport, port uint16, action string, f func(*model.Log)) {
		l := model.Log{Ts: now.Add(-ago), DevID: "FG1", VD: "root", Type: "traffic", Subtype: "forward", Action: action, LogID: "0000000013", DstIP: netip.MustParseAddr(dst), SrcPort: sport, DstPort: port,
			Proto: 6, SrcIntf: "wan1", SrcIntfRole: "wan", SessionID: uint64(len(logs) + 1), Raw: "x"}
		if src != "" {
			l.SrcIP = netip.MustParseAddr(src)
		}
		l.ReceivedAt = l.Ts
		if f != nil {
			f(&l)
		}
		logs = append(logs, l)
	}
	answer := func(l *model.Log) { l.RcvdByte, l.RcvdDelta = 5000, 5000 }
	ips := func(sig string) func(*model.Log) {
		return func(l *model.Log) { l.Type, l.Subtype, l.Attack, l.Severity = "utm", "ips", sig, "high" }
	}
	login := func(ago time.Duration, user, ip string, ok bool) {
		add(ago, "", "::", 0, 0, map[bool]string{true: "tunnel-up", false: "ssl-login-fail"}[ok], func(l *model.Log) {
			l.Type, l.Subtype, l.User, l.Proto, l.Extra = "event", "vpn", user, 0, map[string]string{"remip": ip}
		})
	}
	const M = time.Minute
	for p := uint16(1); p <= 120; p++ { // tarayıp açık servisten yanıt alan
		add(30*M, "81.1.1.1", "90.0.0.1", 50000, 1000+p, "deny", nil)
	}
	add(20*M, "81.1.1.1", "10.0.0.8", 50000, 443, "close", answer)
	for i := 0; i < 60; i++ { // tek porta ısrarlı
		add(26*time.Hour, "81.1.1.2", "90.0.0.1", 50000, 22, "deny", nil)
	}
	for p := uint16(0); p < 60; p++ { // geç kalan yanıtlar
		add(30*M, "81.1.1.3", "90.0.0.1", 443, 40000+p, "deny", nil)
	}
	for i := 0; i < 9; i++ { // az deneme
		add(30*M, "81.1.1.4", "90.0.0.1", 50000, 23, "deny", nil)
	}
	add(25*M, "81.1.1.5", "10.0.0.8", 50000, 443, "dropped", ips("Log4j"))
	add(24*M, "81.1.1.5", "10.0.0.8", 50000, 443, "detected", ips("Struts"))
	for i := 0; i < 90; i++ { // içeriden ve güvenlik duvarının kendisinden
		add(30*M, "10.0.0.9", "90.0.0.1", 50000, 22, "deny", nil)
		add(30*M, "81.1.1.6", "90.0.0.1", 50000, 22, "deny", func(l *model.Log) { l.SrcIntfRole = "lan" })
		add(30*M, "90.0.0.1", "81.9.9.9", 50000, 22, "deny", func(l *model.Log) { l.Subtype, l.SrcIntf = "local", "root" })
	}
	login(20*24*time.Hour, "ali", "88.1.1.1", true)
	for _, u := range []string{"test", "root", "guest"} { // uydurma adlar, sonra giriş
		login(50*M, u, "82.1.1.1", false)
		login(49*M, u, "82.1.1.1", false)
	}
	login(5*M, "ali", "82.1.1.1", true)
	for i := 0; i < 6; i++ { // kendi adını yanlış yazan çalışan ve tek adı deneyen saldırgan
		login(50*M, "ali", "82.1.1.2", false)
	}
	for i := 0; i < 25; i++ {
		login(50*M, "ali", "82.1.1.3", false)
		login(50*M, "ali", "82.1.1.4", false)
	}
	login(5*M, "ali", "82.1.1.4", true)
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	// 5 dakika önceki giriş ile denemeler gün sınırının iki yanına düşebilir: o zaman giriş sayılmaz.
	sameDay := utcDay(now.Add(-50 * M)).Equal(utcDay(now.Add(-5 * M)))

	list, total, more, err := r.Attackers(ctx, now.Add(-7*24*time.Hour), now, []string{"FG1"})
	if err != nil {
		t.Fatal(err)
	}
	by := map[string]Attacker{}
	for _, a := range list {
		by[a.IP] = a
	}
	want := map[string][]string{"81.1.1.1": {ByScan}, "81.1.1.2": {ByProbe}, "81.1.1.5": {ByExploit}, "82.1.1.1": {ByPassword}, "82.1.1.3": {ByPassword}}
	if more || int(total) != len(list) || len(by) != len(want) {
		t.Errorf("%d/%d adres: %+v", total, len(list), list)
	}
	for ip, m := range want {
		if !slices.Equal(by[ip].Methods(), m) {
			t.Errorf("%s = %v %+v", ip, by[ip].Methods(), by[ip])
		}
	}
	if a := by["81.1.1.1"]; a.Denied != 120 || len(a.Ports) != 100 || a.Targets != 1 || a.Reach() != ReachService || !slices.Equal(a.OpenPorts, []uint16{443}) || a.Taken != 5000 || !a.Last.Equal(now.Add(-20*M)) {
		t.Errorf("tarayan = %+v", a)
	}
	if a := by["81.1.1.5"]; a.Attacks != 2 || a.Passed != 1 || a.Reach() != ReachPassed || list[0].IP != a.IP {
		t.Errorf("saldıran = %+v", a)
	}
	if a := by["82.1.1.1"]; a.Fails != 6 || len(a.Users) != 3 || a.Login != sameDay {
		t.Errorf("parola = %+v", a)
	}
	if l, _, _, err := r.Attackers(ctx, now.Add(-7*24*time.Hour), now, []string{"FG2"}); err != nil || len(l) != 0 {
		t.Errorf("başka cihaz = %+v %v", l, err)
	}

	d, err := r.AttackerDetail(ctx, "81.1.1.1", now.Add(-7*24*time.Hour), now, nil)
	if err != nil || len(d.Days) == 0 || len(d.Targets) != 50 || d.Targets[0].Port != 443 || d.Targets[0].Answered != 1 {
		t.Errorf("ayrıntı = %+v %v", d, err)
	}
	if d, err = r.AttackerDetail(ctx, "81.1.1.5", now.Add(-7*24*time.Hour), now, []string{"FG1"}); err != nil || len(d.Sigs) != 2 || d.Sigs[0].Name != "Log4j" || d.Sigs[1].Passed != 1 {
		t.Errorf("imzalar = %+v %v", d, err)
	}
	if d, err = r.AttackerDetail(ctx, "82.1.1.1", now.Add(-7*24*time.Hour), now, nil); err != nil || len(d.Logins) != 4 || d.Logins[0].User != "ali" || d.Logins[0].OK != 1 || !d.Logins[0].Real || d.Logins[1].Real {
		t.Errorf("hesaplar = %+v %v", d, err)
	}
}
