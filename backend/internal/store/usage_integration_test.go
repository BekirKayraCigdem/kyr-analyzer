package store

import (
	"fmt"
	"net/netip"
	"os"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/migrations"
)

func TestWebUsage(t *testing.T) {
	conn, ctx := migrated(t)
	at := time.Now().UTC().Truncate(time.Hour).Add(-90 * time.Minute)
	ip := netip.MustParseAddr
	var logs []model.Log
	add := func(l model.Log) {
		l.Ts, l.ReceivedAt, l.DevID = at, at, "FG1"
		if !l.DstIP.IsValid() {
			l.DstIP = ip("93.184.216.34")
		}
		logs = append(logs, l)
	}
	web := func(user, src, host, url, act, cat string, sess uint64) {
		add(model.Log{Type: "utm", Subtype: "webfilter", Action: act, User: user, SrcIP: ip(src), Hostname: host, URL: url, SessionID: sess, Extra: map[string]string{"catdesc": cat}})
		add(model.Log{Type: "traffic", Subtype: "forward", Action: "close", User: user, SrcIP: ip(src), App: "HTTPS", AppCat: "Web", SessionID: sess, SentDelta: 100, RcvdDelta: 900})
	}
	web("AYSE", "10.0.0.5", "www.haber.com.tr", "/spor?oturum=gizli", "passthrough", "News", 1)
	web("AYSE", "10.0.0.5", "m.haber.com.tr", "https://m.haber.com.tr/spor", "passthrough", "News", 2)
	web("", "10.0.0.6", "www.haber.com.tr", "/spor?x=2", "passthrough", "News", 3)
	web("ali", "10.0.0.7", "kumar.example", "/", "blocked", "Gambling", 4)
	add(model.Log{Type: "utm", Subtype: "dns", Action: "pass", SrcIP: ip("10.0.0.8"), Extra: map[string]string{"qname": "Www.Ornek.com", "eventtype": "dns-response"}})
	add(model.Log{Type: "utm", Subtype: "dns", Action: "pass", SrcIP: ip("10.0.0.8"), Extra: map[string]string{"qname": "www.ornek.com", "eventtype": "dns-query"}})
	add(model.Log{Type: "traffic", Subtype: "local", Action: "deny", SrcIP: ip("10.0.0.9")})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Snap(query.Filter{From: at, To: at.Add(time.Minute), Devids: []string{"FG1"}}, query.Hour)
	check := func() {
		t.Helper()
		kinds, err := r.WebKinds(ctx, f)
		if err != nil || kinds[WebFilter] != 4 || kinds[WebDNS] != 1 || kinds[WebTraffic] != 4 || kinds[WebApp] != 0 {
			t.Fatalf("kinds=%v %v", kinds, err)
		}
	}
	check()
	q := WebQuery{F: f, Kind: WebFilter}
	sites, err := r.WebTop(ctx, q, "site", false, 10)
	if err != nil || len(sites) != 2 || sites[0].Key != "haber.com.tr" || sites[0].Count != 3 || sites[0].Users != 2 || sites[0].Cat != "News" || sites[1].Blocked != 1 {
		t.Fatalf("siteler=%+v %v", sites, err)
	}
	who, err := r.WebTop(ctx, q, "who", false, 10)
	if err != nil || len(who) != 3 || who[0].Key != "ayse" || who[0].Sites != 1 || who[0].IPs[0] != "10.0.0.5" {
		t.Fatalf("kullanıcılar=%+v %v", who, err)
	}
	q.Who = "10.0.0.6"
	if x, err := r.WebTop(ctx, q, "host", false, 10); err != nil || len(x) != 1 || x[0].Key != "www.haber.com.tr" {
		t.Fatalf("adrese göre=%+v %v", x, err)
	}
	q.Who = ""
	urls, err := r.WebURLs(ctx, q, 10)
	if err != nil || len(urls) != 3 || urls[0].URL != "www.haber.com.tr/spor" || urls[0].Count != 2 {
		t.Fatalf("adresler=%+v %v", urls, err)
	}
	if b, err := r.WebBytes(ctx, q); err != nil || b["haber.com.tr"] != 3000 || b["kumar.example"] != 1000 {
		t.Fatalf("bayt=%v %v", b, err)
	}
	q.Who, q.Site = "ayse", "haber.com.tr"
	if b, err := r.WebBytes(ctx, q); err != nil || b["haber.com.tr"] != 2000 {
		t.Fatalf("kullanıcı baytı=%v %v", b, err)
	}
	if tot, err := r.WebTotals(ctx, WebQuery{F: f, Kind: WebTraffic, Who: "ayse"}); err != nil || tot.Sent+tot.Rcvd != 2000 {
		t.Fatalf("toplam=%+v %v", tot, err)
	}
	if s, err := r.WebSeries(ctx, WebQuery{F: f, Kind: WebFilter}, time.Hour); err != nil || len(s) != 1 || s[0].Count != 4 || s[0].Blocked != 1 {
		t.Fatalf("seri=%+v %v", s, err)
	}
	if x, err := r.WebTop(ctx, WebQuery{F: f, Kind: WebFilter, Blocked: true, Cat: "Gambling"}, "who", false, 5); err != nil || len(x) != 1 || x[0].Key != "ali" {
		t.Fatalf("engellenen=%+v %v", x, err)
	}
	// Dosya yeniden çalışınca çift saymaz ve geçmişi doldurur.
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version LIKE '0023%' SETTINGS mutations_sync = 2"); err != nil {
		t.Fatal(err)
	}
	if done, err := Migrate(ctx, conn, migrations.FS); err != nil || len(done) != 1 {
		t.Fatalf("yeniden=%v %v", done, err)
	}
	check()
}

func TestThreatCountries(t *testing.T) {
	conn, ctx := migrated(t)
	if err := conn.Exec(ctx, "INSERT INTO geo_country (prefix, cc) VALUES ('::ffff:1.2.3.0/120', 'DE'), ('::ffff:5.6.7.0/120', 'US')"); err != nil {
		t.Fatal(err)
	}
	var db string
	q1(t, ctx, conn, "SELECT currentDatabase()", &db)
	r := NewReader(conn)
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	at := time.Now().UTC().Truncate(time.Hour).Add(-30 * time.Minute)
	var logs []model.Log
	add := func(typ, act, src, dst string) {
		sub := map[string]string{"utm": "ips", "web": "webfilter"}[typ]
		if typ == "web" {
			typ = "utm"
		}
		logs = append(logs, model.Log{Ts: at, ReceivedAt: at, DevID: "FG1", Type: typ, Subtype: sub, Action: act, SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst)})
	}
	add("traffic", "deny", "1.2.3.4", "10.0.0.1")
	add("utm", "dropped", "1.2.3.4", "10.0.0.1")
	add("utm", "detected", "1.2.3.5", "10.0.0.1")
	add("traffic", "accept", "1.2.3.4", "10.0.0.1")
	add("traffic", "deny", "10.0.0.2", "5.6.7.8")
	add("web", "passthrough", "10.0.0.2", "1.2.3.9") // sıradan gezinti saldırı değildir
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	f := query.Snap(query.Filter{From: at, To: at.Add(time.Minute)}, query.Hour)
	for _, src := range []query.Source{query.Raw, query.Hour} {
		got, err := r.ThreatCountries(ctx, f, src, "src")
		if err != nil || len(got) != 1 || got[0] != (CountryRow{"DE", 3, 2}) {
			t.Fatalf("%v kaynak=%+v %v", src, got, err)
		}
		if got, err = r.ThreatCountries(ctx, f, src, "dst"); err != nil || len(got) != 1 || got[0] != (CountryRow{"US", 1, 1}) {
			t.Fatalf("%v hedef=%+v %v", src, got, err)
		}
	}
}

func TestPeople(t *testing.T) {
	conn, ctx := migrated(t)
	at := time.Now().UTC().Truncate(time.Hour).Add(-30 * time.Minute)
	var logs []model.Log
	add := func(user, src, sub, act, sev, app, host string) {
		logs = append(logs, model.Log{Ts: at, ReceivedAt: at, DevID: "FG1", Type: "utm", Subtype: sub, Action: act, Severity: sev, App: app, Hostname: host, User: user,
			SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr("93.184.216.34")})
	}
	add("AYSE", "10.0.0.5", "app-ctrl", "block", "", "TikTok", "")
	add("ayse", "10.0.0.6", "app-ctrl", "block", "", "TikTok", "")
	add("ayse", "10.0.0.5", "ips", "detected", "critical", "", "")
	add("", "10.0.0.7", "webfilter", "blocked", "", "", "192.0.1.187")
	add("", "10.0.0.7", "webfilter", "passthrough", "", "", "192.0.1.187")
	add("", "93.184.216.99", "ips", "dropped", "high", "", "") // dış saldırgan kullanıcı değildir
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Snap(query.Filter{From: at, To: at.Add(time.Minute)}, query.Hour)
	check := func() {
		t.Helper()
		for _, src := range []query.Source{query.Raw, query.Hour} {
			l, err := r.ThreatUsers(ctx, f, src, 10)
			if err != nil || len(l) != 2 {
				t.Fatalf("%v: %+v %v", src, l, err)
			}
			a, b := l[0], l[1]
			if a.Key != "ayse" || a.Events != 3 || a.Blocked != 2 || a.Passed != 1 || a.Severe != 1 || a.Signature != "TikTok" || len(a.IPs) != 2 || b.Key != "10.0.0.7" || b.Events != 1 {
				t.Errorf("%v: %+v", src, l)
			}
		}
	}
	check()
	s, err := r.WebTop(ctx, WebQuery{F: f, Kind: WebFilter}, "site", false, 5)
	if err != nil || len(s) != 1 || s[0].Key != "192.0.1.187" { // IP adresi "1.187" olarak kısaltılmaz
		t.Errorf("site: %+v %v", s, err)
	}
	p, err := r.WebPeople(ctx, f, 5)
	if err != nil || len(p) != 1 || p[0].Key != "10.0.0.7" || p[0].Count != 2 {
		t.Errorf("kişiler: %+v %v", p, err)
	}
	wf := f
	wf.Who = "ayse"
	if s, err := r.Summary(ctx, wf, query.Raw); err != nil || s.Logs != 3 {
		t.Errorf("kullanıcı süzgeci: %+v %v", s, err)
	}
	wf.Who = "10.0.0.7"
	if s, err := r.Summary(ctx, wf, query.Raw); err != nil || s.Logs != 2 {
		t.Errorf("adres süzgeci: %+v %v", s, err)
	}
	// Oturum açma olayı başka adresten gelse de kişinin kaydıdır.
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{{Ts: at, ReceivedAt: at, DevID: "FG1", Type: "event", Subtype: "vpn", Action: "tunnel-up", User: "Ayse", SrcIP: netip.MustParseAddr("85.1.1.1")}}); err != nil {
		t.Fatal(err)
	}
	wf.Who = "ayse"
	if s, err := r.Summary(ctx, wf, query.Raw); err != nil || s.Logs != 4 {
		t.Errorf("olay kaydı: %+v %v", s, err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version LIKE '0025%' SETTINGS mutations_sync = 2"); err != nil {
		t.Fatal(err)
	}
	if done, err := Migrate(ctx, conn, migrations.FS); err != nil || len(done) != 1 {
		t.Fatalf("yeniden=%v %v", done, err)
	}
	check()
}

func TestTrafficBytesOnlyFromTraffic(t *testing.T) {
	conn, ctx := migrated(t)
	at := time.Now().UTC().Truncate(time.Hour).Add(-30 * time.Minute)
	l := func(typ, sub, act string, sent uint64) model.Log {
		return model.Log{Ts: at, ReceivedAt: at, DevID: "FG1", Type: typ, Subtype: sub, Action: act, SentDelta: sent, RcvdDelta: 1}
	}
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{l("traffic", "forward", "close", 100), l("event", "vpn", "tunnel-stats", 5_000_000), l("utm", "webfilter", "passthrough", 100)}); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Snap(query.Filter{From: at, To: at.Add(time.Minute)}, query.Hour)
	for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
		s, err := r.Summary(ctx, f, src)
		if err != nil || s.Logs != 3 || s.SentBytes != 100 || s.RcvdBytes != 1 {
			t.Errorf("%v özet: %+v %v", src, s, err)
		}
		p, err := r.Timeseries(ctx, f, src, time.Hour, "")
		if err != nil || len(p) != 1 || p[0].SentBytes != 100 {
			t.Errorf("%v seri: %+v %v", src, p, err)
		}
		d, err := r.Top(ctx, f, src, "devid", "bytes", 5)
		if err != nil || len(d) != 1 || d[0].SentBytes != 100 {
			t.Errorf("%v cihaz: %+v %v", src, d, err)
		}
	}
}

// Web süzgeci oturum baytını her adreste yineler: 0027-0030 geçmiş özetleri onarır.
func TestTrafficRollupRepair(t *testing.T) {
	conn, ctx := migrated(t)
	at := time.Now().UTC().Truncate(time.Hour).Add(-30 * time.Minute)
	src, dst := netip.MustParseAddr("10.0.0.5"), netip.MustParseAddr("8.8.8.8")
	l := func(typ, sub, act string, sent uint64) model.Log {
		return model.Log{Ts: at, ReceivedAt: at, DevID: "FG1", Type: typ, Subtype: sub, Action: act, SrcIP: src, DstIP: dst,
			User: "ayse", App: "HTTPS", AppCat: "Web", Hostname: "a.com", SrcCountry: "Reserved", DstCountry: "Germany", SentDelta: sent, RcvdDelta: 2 * sent}
	}
	w := NewWriter(conn)
	if err := w.InsertLogs(ctx, []model.Log{l("traffic", "forward", "accept", 100), l("utm", "webfilter", "accept", 9000), l("utm", "webfilter", "passthrough", 9000)}); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Snap(query.Filter{From: at, To: at.Add(time.Minute)}, query.Hour)
	sums := func(want, logs uint64) {
		t.Helper()
		for _, dim := range []string{"srcip", "dstip", "app", "appcat", "srccountry", "dstcountry"} {
			x, err := r.Top(ctx, f, query.Hour, dim, "bytes", 5)
			if err != nil || len(x) != 1 || x[0].SentBytes != want || x[0].RcvdBytes != 2*want || x[0].Logs != logs {
				t.Errorf("%s: %+v %v", dim, x, err)
			}
		}
		x, err := r.Top(ctx, query.Snap(f, query.Day), query.Day, "srcip", "bytes", 5)
		if err != nil || len(x) != 1 || x[0].SentBytes != want || x[0].Logs != logs {
			t.Errorf("gün: %+v %v", x, err)
		}
	}
	sums(18100, 3)
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version LIKE '%_traffic_%' SETTINGS mutations_sync = 2"); err != nil {
		t.Fatal(err)
	}
	if done, err := Migrate(ctx, conn, migrations.FS); err != nil || len(done) != 4 {
		t.Fatalf("%v %v", done, err)
	}
	sums(100, 3)
	// Takastan sonra görünümler yeni tabloyu beslemeli.
	if err := w.InsertLogs(ctx, []model.Log{l("traffic", "forward", "accept", 50)}); err != nil {
		t.Fatal(err)
	}
	sums(150, 4)
	if p, err := r.WebPeople(ctx, f, 5); err != nil || len(p) != 1 || p[0].Sent != 150 {
		t.Errorf("kişi baytı: %+v %v", p, err)
	}
}

func TestBrowsingIsNotThreat(t *testing.T) {
	conn, ctx := migrated(t)
	at := time.Now().UTC().Truncate(time.Hour).Add(-30 * time.Minute)
	var logs []model.Log
	for _, x := range [][2]string{{"webfilter", "passthrough"}, {"webfilter", "blocked"}, {"app-ctrl", "pass"}, {"dns", "pass"}, {"ips", "detected"}, {"app-ctrl", "block"}} {
		logs = append(logs, model.Log{Ts: at, ReceivedAt: at, DevID: "FG1", Type: "utm", Subtype: x[0], Action: x[1], Hostname: "ornek.com", SrcIP: netip.MustParseAddr("10.0.0.5")})
	}
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	f := query.Snap(query.Filter{From: at, To: at.Add(time.Minute)}, query.Hour)
	for _, src := range []query.Source{query.Raw, query.Hour} {
		s, err := r.Summary(ctx, f, src)
		top, err2 := r.ThreatTop(ctx, f, src, "subtype", 10)
		tf := f
		tf.Threats = query.ThreatsAll
		ser, err3 := r.Timeseries(ctx, tf, src, time.Hour, "type")
		if err != nil || err2 != nil || err3 != nil || s.Threats != 3 || s.Attacks != 1 || s.Blocked != 2 || len(top) != 3 || len(ser) != 1 || ser[0].Logs != 3 {
			t.Errorf("%v: %+v %+v %+v %v %v %v", src, s, top, ser, err, err2, err3)
		}
		for kind, want := range map[string]uint64{query.ThreatsAll: 3, query.ThreatsAttack: 1, query.ThreatsPolicy: 2} {
			tf.Threats = kind
			top, err := r.ThreatTop(ctx, tf, src, "signature", 10)
			us, err2 := r.ThreatUsers(ctx, tf, src, 10)
			ser, err3 := r.Timeseries(ctx, tf, src, time.Hour, "type")
			if err != nil || err2 != nil || err3 != nil || len(top) != 1 || top[0].Logs != want || len(us) != 1 || us[0].Events != want || len(ser) != 1 || ser[0].Logs != want {
				t.Errorf("%v %s: %+v %+v %+v %v %v %v", src, kind, top, us, ser, err, err2, err3)
			}
		}
	}
	if n, err := r.ThreatCount(ctx, at.Add(-time.Hour)); err != nil || n != 1 {
		t.Errorf("uyarı sayısı %d %v", n, err)
	}
}

func TestLogHosts(t *testing.T) {
	conn, ctx := migrated(t)
	at := time.Now().UTC().Truncate(time.Second).Add(-time.Minute)
	var logs []model.Log
	add := func(ip, name string, sec int) {
		ts := at.Add(time.Duration(sec) * time.Second)
		logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: "FG1", Type: "traffic", SrcIP: netip.MustParseAddr(ip), Extra: map[string]string{"srcname": name, "osname": "macOS"}})
	}
	add("10.0.0.5", "eski", 0)
	add("10.0.0.5", "Creative-iMac", 1)
	add("8.8.8.8", "dis", 0)
	add("10.0.0.6", "10.0.0.6", 0)
	for i, n := range []string{"a", "b", "c", "d"} {
		add("10.0.0.7", n, i)
	}
	event := func(ip, act, tunnel, name string) {
		l := model.Log{Ts: at, ReceivedAt: at, DevID: "PA", Type: "event", Subtype: "system", Action: act, Extra: map[string]string{"srcname": name, "tunnelip": tunnel}}
		if ip != "" {
			l.SrcIP = netip.MustParseAddr(ip)
		}
		logs = append(logs, l)
	}
	event("10.0.0.8", "lease-start", "", "KYN24U")
	event("", "tunnel-up", "10.9.0.4", "VPN-PC")
	event("10.0.0.9", "login", "", "sayilmaz")
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	got, err := NewReader(conn).LogHosts(ctx, at, at.Add(time.Minute))
	if err != nil || len(got) != 3 || got[0] != (DirHost{"10.0.0.5", "Creative-iMac", "macOS", "log"}) || got[1].IP+got[1].Name != "10.0.0.8KYN24U" || got[2].IP+got[2].Name != "10.9.0.4VPN-PC" {
		t.Errorf("%+v %v", got, err)
	}
}

func TestBanStore(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewBanStore(conn)
	now := time.Now().UTC().Truncate(time.Millisecond)
	list := []Ban{
		{ID: "a", IP: "1.1.1.9", CreatedAt: now, ExpiresAt: now.Add(time.Hour), Level: 1, Incident: "x1"},
		{ID: "b", IP: "1.1.1.8", CreatedAt: now.Add(-400 * 24 * time.Hour)},                                            // eski ama kalıcı
		{ID: "c", IP: "1.1.1.7", CreatedAt: now.Add(-400 * 24 * time.Hour), ExpiresAt: now.Add(-399 * 24 * time.Hour)}, // çoktan bitti
	}
	if err := s.Put(ctx, list...); err != nil {
		t.Fatal(err)
	}
	got, err := s.List(ctx, now.Add(-90*24*time.Hour))
	if err != nil || len(got) != 2 || got[0] != list[0] || got[1] != list[1] || !got[1].Active(now) {
		t.Fatalf("liste=%+v %v", got, err)
	}
	got[1].ReleasedAt, got[1].ReleasedBy = now, "admin"
	if err := s.Put(ctx, got[1]); err != nil {
		t.Fatal(err)
	}
	if got, err = s.List(ctx, now.Add(-90*24*time.Hour)); err != nil || len(got) != 2 || got[1].Active(now) || !got[1].End(now).Equal(now) {
		t.Fatalf("kaldırma=%+v %v", got, err)
	}

	add := func(typ, sub, act, src, dst string, extra map[string]string) model.Log {
		return model.Log{Ts: now, ReceivedAt: now, DevID: "FG1", Type: typ, Subtype: sub, Action: act, SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst), Extra: extra}
	}
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{
		add("traffic", "forward", "close", "10.0.0.5", "9.9.9.9", nil), add("traffic", "forward", "deny", "10.0.0.5", "9.9.9.10", nil),
		add("event", "system", "login", "10.0.0.2", "10.0.0.1", map[string]string{"status": "success"}), add("event", "system", "login", "10.0.0.3", "10.0.0.1", map[string]string{"status": "failed"}),
	}); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	if m, err := r.Contacted(ctx, []string{"9.9.9.9", "9.9.9.10", "bozuk"}, now.Add(-time.Hour)); err != nil || len(m) != 1 || !m["9.9.9.9"] {
		t.Fatalf("erişilen=%v %v", m, err)
	}
	if l, err := r.AdminSources(ctx, now.Add(-time.Hour)); err != nil || fmt.Sprint(l) != "[10.0.0.2]" {
		t.Fatalf("yönetici=%v %v", l, err)
	}
	if l, err := r.LocalSources(ctx, now.Add(-time.Hour), 1); err != nil || fmt.Sprint(l) != "[10.0.0.5]" {
		t.Fatalf("yerel=%v %v", l, err)
	}
}

func TestBanEffects(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Hour).Add(30 * time.Minute)
	add := func(at time.Time, typ, sub, act, src, dst string) model.Log {
		l := model.Log{Ts: at, ReceivedAt: now, DevID: "FG1", Type: typ, Subtype: sub, Action: act, SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst), Severity: "critical"}
		if act == "close" {
			l.DevID = "FG2"
		}
		return l
	}
	start := now.Add(-3 * time.Hour) // saatin ortası
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{
		add(start.Add(-time.Minute), "traffic", "forward", "deny", "5.5.5.5", "192.0.2.1"),    // engelden önce
		add(start.Add(time.Minute), "traffic", "forward", "close", "5.5.5.5", "192.0.2.1"),    // liste alınmadan
		add(start.Add(10*time.Minute), "traffic", "forward", "deny", "5.5.5.5", "192.0.2.1"),  // ham kayıttan
		add(start.Add(90*time.Minute), "traffic", "forward", "deny", "10.0.0.5", "5.5.5.5"),   // özetten, çıkış yönü
		add(start.Add(100*time.Minute), "traffic", "forward", "close", "5.5.5.5", "10.0.0.5"), // geçti
		add(now, "utm", "ips", "dropped", "5.5.5.5", "10.0.0.5"), add(now, "utm", "ips", "dropped", "5.5.5.5", "10.0.0.5"), add(now, "utm", "ips", "dropped", "6.6.6.6", "10.0.0.5"),
		add(now, "utm", "ips", "dropped", "10.0.0.5", "6.6.6.6"), add(now, "utm", "ips", "dropped", "10.0.0.5", "6.6.6.6"),
	}); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	got, err := r.BanEffects(ctx, map[string]time.Time{"5.5.5.5": start, "7.7.7.7": start}, now)
	if e := got["5.5.5.5"]; err != nil || len(got) != 1 || e.Blocked != 4 || e.Passed != 1 || e.Recent != 1 || fmt.Sprint(e.Devids) != "[FG2]" {
		t.Fatalf("etki=%+v %v", got, err)
	}
	// /24 engeli ağdaki bütün adresleri sayar; komşu ağ ve ölçülemeyen ağ karışmaz.
	got, err = r.BanEffects(ctx, map[string]time.Time{"5.5.5.0/24": start, "6.6.6.0/24": start, "5.5.6.0/24": start, "5.5.0.0/16": start, "5.5.5.5": start}, now)
	if e := got["5.5.5.0/24"]; err != nil || len(got) != 3 || e.Blocked != 4 || e.Passed != 1 || fmt.Sprint(e.Devids) != "[FG2]" || got["6.6.6.0/24"].Blocked != 3 || got["5.5.5.5"].Blocked != 4 {
		t.Fatalf("ağ etkisi=%+v %v", got, err)
	}
	// Bir gün sonra eski geçiş sayılır ama yeni sayılmaz.
	got, err = r.BanEffects(ctx, map[string]time.Time{"5.5.5.5": start}, now.Add(30*time.Hour))
	if e := got["5.5.5.5"]; err != nil || e.Passed != 1 || e.Recent != 0 || len(e.Devids) != 0 {
		t.Fatalf("eski etki=%+v %v", got, err)
	}
	src, err := r.AttackSources(ctx, now.Add(-time.Hour), 2, 10)
	if err != nil || len(src) != 1 || src[0].IP != "5.5.5.5" || src[0].Events != 2 || src[0].Severity != "critical" || src[0].Devid != "FG1" {
		t.Fatalf("saldıran=%+v %v", src, err)
	}
}

func TestDirectoryStore(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewDirectoryStore(conn)
	now := time.Now().UTC().Truncate(time.Millisecond)
	for i, l := range [][]DirUser{{{Account: "ayse", Name: "Ayşe"}, {Account: "eski"}}, {{Account: "ayse", Name: "Ayşe Yılmaz", Department: "BT", Disabled: true}}} {
		if err := s.PutUsers(ctx, l, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	u, at, err := s.Users(ctx)
	if err != nil || len(u) != 1 || u[0].Name != "Ayşe Yılmaz" || !u[0].Disabled || !at.Equal(now.Add(time.Second)) {
		t.Fatalf("%+v %v %v", u, at, err)
	}
	for i, n := range []string{"pc1", "pc2"} {
		if err := s.PutHosts(ctx, []DirHost{{"10.0.0.5", n, "Windows 11", "ad"}}, now.Add(time.Duration(i)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if h, err := s.Hosts(ctx); err != nil || len(h) != 1 || h[0].Name != "pc2" {
		t.Fatalf("%+v %v", h, err)
	}
}
