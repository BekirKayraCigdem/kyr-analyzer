package store

import (
	"fmt"
	"maps"
	"net/netip"
	"slices"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

func TestSecuritySignals(t *testing.T) {
	conn, ctx := migrated(t)
	to := time.Now().UTC().Truncate(time.Hour)
	from := to.Add(-3 * time.Hour)
	ip := netip.MustParseAddr
	var logs []model.Log
	add := func(ts time.Time, l model.Log) {
		l.Ts, l.ReceivedAt, l.DevID, l.SessionID = ts, ts, "FG1", uint64(len(logs))
		for _, a := range []*netip.Addr{&l.SrcIP, &l.DstIP} {
			if !a.IsValid() {
				*a = netip.IPv6Unspecified()
			}
		}
		logs = append(logs, l)
	}
	in := from.Add(10 * time.Minute)
	utm := func(sub, act, sev, sig, src, dst string) model.Log {
		l := model.Log{Type: "utm", Subtype: sub, Action: act, Severity: sev, SrcIP: ip(src), DstIP: ip(dst)}
		if sub == "virus" {
			l.Virus = sig
		} else {
			l.Attack = sig
		}
		return l
	}
	add(in, utm("ips", "dropped", "critical", "Botnet.X", "10.0.0.5", "6.6.6.6"))
	add(in, utm("ips", "detected", "critical", "Botnet.X", "10.0.0.5", "6.6.6.7"))
	add(in, utm("virus", "blocked", "", "EICAR", "10.0.0.6", "6.6.6.6"))     // engellenen virüs: ele geçirilmiş sayılmaz
	add(in, utm("virus", "passthrough", "", "EICAR", "10.0.0.7", "6.6.6.6")) // geçen virüs
	add(in, utm("ips", "detected", "low", "Dusuk", "1.1.1.1", "10.0.0.1"))
	add(in, utm("webfilter", "passthrough", "high", "", "10.0.0.8", "8.8.8.8"))
	for i := 0; i < 8; i++ {
		add(in, model.Log{Type: "traffic", Action: "accept", Proto: 6, SrcIP: ip("10.0.0.9"), DstIP: ip(fmt.Sprintf("192.168.1.%d", i+1)), DstPort: uint16([]int{445, 3389}[i%2])})
		add(in, model.Log{Type: "utm", Subtype: "dns", Action: "pass", SrcIP: ip("10.0.0.10"), DstIP: ip("8.8.8.8"), Extra: map[string]string{"qname": fmt.Sprintf("%s%d.x.Tunel.com", strings.Repeat("a", 45), i)}})
		add(in, model.Log{Type: "utm", Subtype: "dns", Action: "pass", SrcIP: ip("10.0.0.11"), DstIP: ip("8.8.8.8"), Extra: map[string]string{"qname": strings.Repeat("1.0.", 16) + fmt.Sprintf("%d.8.b.d.0.1.0.0.2.ip6.arpa", i)}}) // ters DNS
		add(in, model.Log{Type: "utm", Subtype: "dns", Action: "pass", SrcIP: ip("10.0.0.11"), DstIP: ip("8.8.8.8"), Extra: map[string]string{"qname": fmt.Sprintf("%s%d.avqs.mcafee.com", strings.Repeat("b", 45), i)}})
		add(in, model.Log{Type: "utm", Subtype: "dns", Action: "pass", SrcIP: ip("10.0.0.10"), DstIP: ip("8.8.8.8"), Extra: map[string]string{"qname": fmt.Sprintf("w%d.google.com", i)}})
	}
	add(in, model.Log{Type: "event", Subtype: "system", Action: "Delete", User: "admin", Extra: map[string]string{"cfgpath": "system.admin", "cfgobj": "x"}})
	add(in, model.Log{Type: "event", Subtype: "system", Action: "Edit", User: "admin", Extra: map[string]string{"cfgpath": "system.dashboard"}})
	for i := 0; i < 30; i++ {
		at := from.Add(time.Duration(i) * 5 * time.Minute)
		conn := func(src, dst string, ts time.Time) {
			add(ts, model.Log{Type: "traffic", Action: "close", Proto: 6, SrcIP: ip(src), DstIP: ip(dst), DstPort: 443})
		}
		conn("10.0.0.20", "5.5.5.5", at.Add(time.Duration(i%3)*time.Second))
		if i%9 != 4 {
			conn("10.0.0.20", "5.5.5.9", at.Add(time.Duration(i%5-2)*25*time.Second)) // oynak ve arada kaçıran C2
		}
		conn("10.0.0.20", "5.5.5.6", from.Add(time.Duration(i*i*11)*time.Second)) // düzensiz
		conn("10.0.0.20", "5.5.5.7", at)                                          // eskiden bilinen
		for _, s := range []string{"10.0.0.21", "10.0.0.22", "10.0.0.23"} {
			conn(s, "5.5.5.8", at) // yaygın hedef
		}
	}
	add(from.Add(-10*24*time.Hour), model.Log{Type: "traffic", Action: "close", Proto: 6, SrcIP: ip("10.0.0.1"), DstIP: ip("5.5.5.7"), DstPort: 443})
	add(in, model.Log{Type: "traffic", Action: "deny", SrcIP: ip("7.7.7.7"), DstIP: ip("10.0.0.1")})
	add(in, model.Log{Type: "utm", Subtype: "webfilter", Action: "passthrough", SrcIP: ip("10.0.0.30"), DstIP: ip("9.9.9.9"), Hostname: "CDN.kotu.com"})
	add(in, model.Log{Type: "utm", Subtype: "webfilter", Action: "passthrough", SrcIP: ip("10.0.0.30"), DstIP: ip("9.9.9.9"), Hostname: "iyikotu.com"})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	check := func(name string, got []Signal, err error, want ...string) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
			return
		}
		m := map[string]bool{}
		for _, s := range got {
			m[fmt.Sprintf("%s>%s %d/%d/%d", s.Entity, s.Extra, s.Count, s.Passed, s.Distinct)] = true
		}
		if len(m) != len(want) {
			t.Errorf("%s: %+v, beklenen %v", name, got, want)
		}
		for _, w := range want {
			if !m[w] {
				t.Errorf("%s: %q yok: %+v", name, w, got)
			}
		}
	}
	g, err := r.Compromised(ctx, from, to)
	check("Compromised", g, err, "10.0.0.5>Botnet.X 2/1/2", "10.0.0.7>EICAR 1/1/1")
	g, err = r.UnblockedThreats(ctx, from, to)
	check("UnblockedThreats", g, err, "Botnet.X>10.0.0.5 1/1/1", "EICAR>10.0.0.7 1/1/1")
	g, err = r.LateralMoves(ctx, from, to, 5)
	check("LateralMoves", g, err, "10.0.0.9>445, 3389 8/8/8")
	g, err = r.DNSTunnels(ctx, from, to, 5)
	if err != nil || len(g) != 1 || g[0].Target != "tunel.com" || g[0].Distinct != 8 {
		t.Errorf("DNSTunnels: %+v %v", g, err)
	}
	g, err = r.ConfigChanges(ctx, from, to)
	check("ConfigChanges", g, err, "system.admin>Delete 1/1/1")
	g, err = r.Beacons(ctx, from, to, from.Add(-72*time.Hour))
	if err != nil || len(g) != 2 || g[0].Target != "5.5.5.5" || g[0].Value < 295 || g[0].Value > 305 || g[1].Target != "5.5.5.9" {
		t.Errorf("Beacons: %+v %v", g, err)
	}
	g, err = r.WatchHits(ctx, from, to, []netip.Prefix{netip.MustParsePrefix("7.7.7.0/24"), netip.MustParsePrefix("5.5.5.6/32")}, []string{"kotu.com"})
	check("WatchHits", g, err, "7.7.7.7>in 1/0/1", "5.5.5.6>out 30/30/1", "kotu.com>out 1/1/1")

	// Tehdit listeleri: adres özetlerden bulunur, ayrıntı ham loglardan gelir; engellenen gelen bağlantı alınmaz.
	inSet := func(l ...string) (out []netip.Prefix) {
		for _, x := range l {
			out = append(out, netip.MustParsePrefix(x))
		}
		return out
	}
	kotu := func(h string) bool { return h == "cdn.kotu.com" }
	seen, err := r.IntelSeen(ctx, query.Snap(query.Filter{From: from, To: to}, query.Hour), query.Hour, inSet("5.5.5.6/32", "7.7.7.0/24", "10.0.0.5/32", "2001:db8::/32"), kotu)
	if err != nil {
		t.Fatal(err)
	}
	sum := map[string]IntelSeen{}
	for _, x := range seen {
		sum[x.Value] = x
	}
	if a := sum["5.5.5.6"]; a.Out != 30 || a.OutPassed != 30 || a.In != 0 || a.Last.IsZero() {
		t.Errorf("giden: %+v", a)
	}
	if a := sum["7.7.7.7"]; a.In != 1 || a.InPassed != 0 {
		t.Errorf("gelen: %+v", a)
	}
	if _, ok := sum["10.0.0.5"]; ok || len(seen) != 3 {
		t.Errorf("yerel adres alınmamalı, alan adı bulunmalı: %+v", seen)
	}
	day, err := r.IntelSeen(ctx, query.Snap(query.Filter{From: from, To: to, Devids: []string{"FG1"}}, query.Day), query.Day, inSet("5.5.5.0/29"), nil)
	if err != nil || len(day) != 3 || day[1].Value != "5.5.5.6" || day[1].Out != 30 {
		t.Errorf("gün özeti: %+v %v", day, err)
	}
	if day, err = r.IntelSeen(ctx, query.Snap(query.Filter{From: from, To: to, Devids: []string{"YOK"}}, query.Day), query.Day, inSet("5.5.5.0/29"), nil); err != nil || len(day) != 0 {
		t.Errorf("cihaz süzgeci: %+v %v", day, err)
	}
	con, err := r.IntelContacts(ctx, query.Filter{From: from, To: to}, inSet("5.5.5.6/32", "7.7.7.7/32"), kotu, true)
	if err != nil {
		t.Fatal(err)
	}
	at := map[string]IntelContact{}
	for _, x := range con {
		at[x.Value] = x
	}
	if x := at["5.5.5.6"]; !x.Out || x.Sessions != 30 || x.Passed != 30 || x.Real != 30 || !strings.HasPrefix(x.Host, "10.") || x.Last.IsZero() {
		t.Errorf("%+v", x)
	}
	if x := at["cdn.kotu.com"]; !x.Domain || x.Sessions != 1 || x.Weak() {
		t.Errorf("%+v", x)
	}
	if _, ok := at["7.7.7.7"]; ok || len(con) != 2 {
		t.Errorf("engellenen gelen bağlantı alınmamalı: %+v", con)
	}

	// Saldırı özetleri ham ve saatlik kaynakta aynı sonucu verir.
	f := query.Filter{From: from, To: to}
	for _, src := range []query.Source{query.Raw, query.Hour} {
		tot, err := r.ThreatTotals(ctx, f, src)
		if err != nil || tot != (ThreatTotals{Events: 5, Passed: 3, Sources: 4, Targets: 3}) {
			t.Errorf("%v toplam: %+v %v", src, tot, err)
		}
		fl, err := r.ThreatFlows(ctx, f, src, false, 10)
		if err != nil || len(fl) != 5 || fl[0].Severity != "critical" || fl[4].Signature != "Dusuk" || fl[0].Src != "10.0.0.5" {
			t.Errorf("%v akış: %+v %v", src, fl, err)
		}
		if fl, err = r.ThreatFlows(ctx, f, src, true, 10); err != nil || len(fl) != 3 {
			t.Errorf("%v geçen: %+v %v", src, fl, err)
		}
		ips, err := r.ThreatIPs(ctx, f, src, 10)
		if err != nil || len(ips) != 7 || ips[1].IP != "10.0.0.5" || ips[1].Critical != 2 || ips[1].Passed != 1 || ips[1].AsSrc != 2 || ips[1].AsDst != 0 {
			t.Errorf("%v adresler: %+v %v", src, ips, err)
		}
	}
}

func TestSecurityListStore(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewSecurityListStore(conn)
	a := SecurityItem{ID: "a", Type: "watch", Value: "1.2.3.4", CreatedBy: "admin", CreatedAt: time.Now().UTC().Truncate(time.Millisecond)}
	b := a
	b.ID, b.Type, b.Kind, b.Value = "b", "exception", "port_scan", ""
	if err := s.Put(ctx, a, b); err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(ctx); err != nil || len(l) != 2 || l[0] != a || l[1] != b {
		t.Errorf("liste: %+v %v", l, err)
	}
	if err := s.Delete(ctx, a); err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(ctx); err != nil || len(l) != 1 || l[0].ID != "b" {
		t.Errorf("silme sonrası: %+v %v", l, err)
	}
}

// Aynı oturumun kayıtları bir kez sayılır, biri engel diyorsa oturum engellenmiştir; NTP ve ping ayrılır.
func TestIntelContactSessions(t *testing.T) {
	conn, ctx := migrated(t)
	to := time.Now().UTC().Truncate(time.Hour)
	from := to.Add(-time.Hour)
	ip := netip.MustParseAddr
	var logs []model.Log
	add := func(sid uint64, src, dst, typ, sub, act string, proto uint8, port uint16, extra map[string]string) {
		ts := from.Add(time.Duration(len(logs)+1) * time.Minute)
		logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: "FG1", SessionID: sid, Type: typ, Subtype: sub, Action: act, Proto: proto, DstPort: port, SrcIP: ip(src), DstIP: ip(dst), User: "ayse", Extra: extra})
	}
	add(1, "10.0.0.5", "6.6.6.6", "utm", "app-ctrl", "pass", 6, 80, nil)
	add(1, "10.0.0.5", "6.6.6.6", "utm", "webfilter", "blocked", 6, 80, nil)
	add(1, "10.0.0.5", "6.6.6.6", "traffic", "forward", "client-rst", 6, 80, nil)
	add(2, "10.0.0.6", "6.6.6.6", "traffic", "forward", "client-rst", 6, 443, map[string]string{"utmaction": "block"})
	add(3, "10.0.0.7", "6.6.6.6", "traffic", "forward", "accept", 17, 123, nil)
	add(4, "10.0.0.7", "6.6.6.6", "traffic", "forward", "accept", 1, 0, nil)
	add(5, "10.0.0.8", "6.6.6.6", "traffic", "forward", "accept", 17, 123, nil)
	add(6, "10.0.0.8", "6.6.6.6", "traffic", "forward", "close", 6, 443, nil)
	add(7, "6.6.6.6", "10.0.0.9", "traffic", "forward", "accept", 6, 443, nil)
	logs[len(logs)-1].RcvdByte = 900
	add(8, "6.6.6.6", "10.0.0.10", "traffic", "forward", "deny", 6, 443, nil)
	add(9, "6.6.6.6", "10.0.0.11", "traffic", "local", "accept", 17, 500, nil) // yanıtsız tarama
	add(10, "6.6.6.6", "10.0.0.12", "traffic", "local", "accept", 17, 500, nil)
	logs[len(logs)-1].RcvdByte = 148 // VPN kapısının tarayıcıya yanıtı
	add(13, "6.6.6.6", "10.0.0.15", "traffic", "local", "accept", 17, 4500, nil)
	logs[len(logs)-1].RcvdByte = 50000 // kurulmuş tünel
	add(11, "6.6.6.6", "10.0.0.13", "traffic", "forward", "timeout", 6, 443, nil)
	logs[len(logs)-1].RcvdByte = 60                                        // yalnız el sıkışma
	add(12, "6.6.6.6", "10.0.0.14", "utm", "ips", "detected", 6, 443, nil) // trafik kaydı henüz yok
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	run := func(f query.Filter, inbound bool) map[string]string {
		l, err := r.IntelContacts(ctx, f, []netip.Prefix{netip.MustParsePrefix("6.6.6.0/24")}, nil, inbound)
		if err != nil {
			t.Fatal(err)
		}
		m := map[string]string{}
		for _, c := range l {
			m[c.Host] = fmt.Sprintf("%v %d/%d/%d %s %s", c.Out, c.Sessions, c.Passed, c.Real, c.Services, c.User)
		}
		return m
	}
	f := query.Filter{From: from, To: to}
	want := map[string]string{"10.0.0.5": "true 1/0/1 80/TCP ayse", "10.0.0.6": "true 1/0/1 443/TCP ayse", "10.0.0.7": "true 2/2/0 NTP, PING ayse",
		"10.0.0.8": "true 2/2/1 443/TCP, NTP ayse", "10.0.0.9": "false 1/1/1 443/TCP ayse",
		"10.0.0.11": "false 1/1/0 500/UDP ayse", "10.0.0.12": "false 1/1/0 500/UDP ayse", "10.0.0.15": "false 1/1/1 4500/UDP ayse", "10.0.0.13": "false 1/1/0 443/TCP ayse", "10.0.0.14": "false 1/1/1 443/TCP ayse"}
	if got := run(f, true); !maps.Equal(got, want) {
		t.Errorf("%v", got)
	}
	for _, h := range []string{"10.0.0.9", "10.0.0.11", "10.0.0.12", "10.0.0.13", "10.0.0.14", "10.0.0.15"} {
		delete(want, h)
	}
	if got := run(f, false); !maps.Equal(got, want) {
		t.Errorf("yalnız giden: %v", got)
	}
	f.Devids = []string{"YOK"}
	if got := run(f, true); len(got) != 0 {
		t.Errorf("cihaz süzgeci: %v", got)
	}
}

func TestHostTraits(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	add := func(ago time.Duration, src, dst, act string, port uint16, rcvd uint64) {
		ts := now.Add(-ago)
		logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: "FG1", Type: "traffic", Subtype: "forward", Action: act, Proto: 6, DstPort: port, RcvdByte: rcvd,
			SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst)})
	}
	for i := range 4 {
		add(time.Hour, "10.0.0.1", fmt.Sprintf("10.1.0.%d", i+1), "close", 445, 9)
		add(time.Hour, fmt.Sprintf("10.2.0.%d", i+1), "10.0.0.1", "server-rst", 88, 900)
	}
	add(time.Hour, "10.0.0.1", "10.1.0.1", "close", 135, 9)     // aynı cihaz
	add(time.Hour, "10.0.0.1", "10.1.0.9", "close", 443, 9)     // yönetim portu değil
	add(time.Hour, "10.0.0.1", "8.8.8.8", "close", 445, 9)      // dış adres
	add(25*time.Hour, "10.0.0.1", "10.1.0.1", "close", 445, 9)  // dün
	add(200*time.Hour, "10.0.0.1", "10.1.0.1", "close", 445, 9) // aralık dışı
	add(time.Hour, "10.2.0.1", "10.0.0.1", "close", 389, 900)
	add(time.Hour, "10.2.0.2", "10.0.0.1", "server-rst", 389, 44) // yalnız RST
	add(time.Hour, "10.2.0.3", "10.0.0.1", "deny", 53, 90)
	add(30*time.Hour, "10.2.0.4", "10.0.0.1", "accept", 53, 90)
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	got, err := NewReader(conn).HostTraits(ctx, []string{"10.0.0.1", "10.9.9.9", "bozuk'"}, now)
	if err != nil {
		t.Fatal(err)
	}
	if x := got["10.0.0.1"]; len(got) != 1 || !slices.Equal(x.Targets, []uint64{4, 1, 0, 0, 0, 0, 0}) || x.Kerberos != 4 || x.LDAP != 1 || x.DNS != 0 {
		t.Errorf("%+v", got)
	}
	if got, err := NewReader(conn).HostTraits(ctx, nil, now); err != nil || len(got) != 0 {
		t.Errorf("boş: %v %v", got, err)
	}
}
