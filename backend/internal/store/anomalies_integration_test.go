package store

import (
	"fmt"
	"net/netip"
	"os"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestAnomalyQueries(t *testing.T) {
	conn, ctx := migrated(t)
	to := time.Now().UTC().Truncate(time.Hour)
	from, base := to.Add(-time.Hour), to.Add(-30*24*time.Hour)
	ip := netip.MustParseAddr
	var logs []model.Log
	add := func(ts time.Time, l model.Log) {
		l.Ts, l.ReceivedAt, l.DevID, l.SessionID = ts, ts, "FG1", uint64(len(logs))
		if !l.SrcIP.IsValid() {
			l.SrcIP = netip.IPv6Unspecified()
		}
		logs = append(logs, l)
	}
	in, old := from.Add(10*time.Minute), from.Add(-48*time.Hour)
	for i := 0; i < 25; i++ {
		add(in, model.Log{Type: "traffic", Action: "deny", Proto: 6, SrcIP: ip("1.2.3.4"), DstIP: ip("10.0.0.1"), DstPort: uint16(100 + i)})
		if i == 0 { // taranan portlardan biri açık
			add(in, model.Log{Type: "traffic", Action: "close", Proto: 6, SrcIP: ip("1.2.3.4"), DstIP: ip("10.0.0.1"), DstPort: 100, RcvdByte: 900})
		}
		add(in, model.Log{Type: "traffic", Action: "deny", Proto: 6, SrcIP: ip("1.2.3.5"), DstIP: netip.AddrFrom4([4]byte{10, 0, 1, byte(i + 1)}), DstPort: 445})
	}
	for i := 0; i < 40; i++ {
		// Telefon uygulaması: portların çoğu yanıt verir, açılış kaydı baytsızdır.
		app := model.Log{Type: "traffic", Action: "pass", Proto: 17, SrcIP: ip("10.0.0.20"), DstIP: ip("45.0.0.1"), DstPort: uint16(8500 + i)}
		add(in, app)
		if i >= 10 {
			app.Action, app.RcvdByte = "accept", 1000
			add(in, app)
		}
		// Ağ içinde TCP taraması sayılır; internete giden yanıtsız UDP (telefon, oyun) sayılmaz.
		if i < 30 {
			add(in, model.Log{Type: "traffic", Action: "accept", Proto: 6, SrcIP: ip("10.0.0.22"), DstIP: ip("10.0.0.40"), DstPort: uint16(100 + i)})
		}
		scan := model.Log{Type: "traffic", Action: "accept", Proto: 17, SrcIP: ip("10.0.0.21"), DstIP: ip("45.0.0.2"), DstPort: uint16(100 + i)}
		if i < 3 {
			scan.RcvdByte = 1000
		}
		add(in, scan)
	}
	for i := 0; i < 3; i++ {
		add(in, model.Log{Type: "traffic", Subtype: "forward", Action: "accept", Proto: 6, SrcIP: ip("10.0.0.9"), DstIP: ip("8.8.8.8"), DstPort: 443, DstCountry: "Brazil", SentDelta: 100})
		add(in, model.Log{Type: "traffic", Subtype: "forward", Action: "accept", Proto: 6, SrcIP: ip("10.0.0.9"), DstIP: ip("8.8.8.8"), DstPort: 443, DstCountry: "Germany"})
		add(in, model.Log{Type: "event", Subtype: "system", Action: "perf-stats", Extra: map[string]string{"cpu": "90", "mem": "33"}})
		add(in, model.Log{Type: "event", Subtype: "system", Action: "login", User: "admin", SrcIP: ip("5.6.7.8"), Extra: map[string]string{"status": "failed"}})
		// FortiCloud'un kendi giriş denemeleri: kaynak ve durum yok, sayılmamalı.
		add(in, model.Log{Type: "event", Subtype: "system", Action: "login", User: "auto-join"})
		add(in, model.Log{Type: "event", Subtype: "vpn", Action: "ssl-login-fail", User: "ali", Extra: map[string]string{"remip": "9.9.9.9"}})
	}
	add(in.Add(time.Minute), model.Log{Type: "event", Subtype: "system", Action: "login", User: "admin", SrcIP: ip("5.6.7.8"), Extra: map[string]string{"status": "success"}})
	add(in, model.Log{Type: "event", Subtype: "system", Action: "login", User: "admin", SrcIP: ip("10.0.0.2"), Extra: map[string]string{"status": "success"}})
	add(old, model.Log{Type: "event", Subtype: "system", Action: "login", User: "admin", SrcIP: ip("10.0.0.2"), Extra: map[string]string{"status": "success"}})
	add(old, model.Log{Type: "traffic", Subtype: "forward", Action: "accept", SrcIP: ip("10.0.0.9"), DstIP: ip("8.8.8.8"), DstCountry: "Germany", SentDelta: 40})
	// İç ağdaki yedekleme ne bulgu olur ne de internete gönderimin geçmişini yükseltir.
	add(old, model.Log{Type: "traffic", Subtype: "forward", Action: "accept", SrcIP: ip("10.0.0.9"), DstIP: ip("10.0.0.50"), SentDelta: 5000})
	add(in, model.Log{Type: "traffic", Subtype: "forward", Action: "accept", SrcIP: ip("10.0.0.60"), DstIP: ip("10.0.0.50"), SentDelta: 9000})
	add(in, model.Log{Type: "utm", Subtype: "ips", Action: "dropped", Severity: "critical", Attack: "Yeni.Imza", SrcIP: ip("1.1.1.1")})
	add(in, model.Log{Type: "utm", Subtype: "ips", Action: "dropped", Severity: "high", Attack: "Eski.Imza", SrcIP: ip("1.1.1.1")})
	add(old, model.Log{Type: "utm", Subtype: "ips", Action: "dropped", Severity: "high", Attack: "Eski.Imza", SrcIP: ip("1.1.1.1")})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)

	if g, err := r.PortScans(ctx, from, to, 20); err != nil || len(g) != 2 || g[0].Src != "10.0.0.22" || g[0].Distinct != 30 || g[1].Src != "1.2.3.4" || g[1].Target != "10.0.0.1" || g[1].Distinct != 25 || g[1].Open != 1 {
		t.Errorf("PortScans: %+v %v", g, err)
	}
	if g, err := r.HostSweeps(ctx, from, to, 20); err != nil || len(g) != 1 || g[0].Src != "1.2.3.5" || g[0].Target != "445" {
		t.Errorf("HostSweeps: %+v %v", g, err)
	}
	g, err := r.LoginFails(ctx, from, to, 3)
	if err != nil || len(g) != 2 {
		t.Fatalf("LoginFails: %+v %v", g, err)
	}
	for _, l := range g {
		if want := l.Src == "5.6.7.8"; l.SuccessfulAfter != want || l.Fails != 3 || len(l.Users) != 1 {
			t.Errorf("LoginFails satırı: %+v", l)
		}
	}
	if g, err := r.NewAdminSources(ctx, base, from, to); err != nil || len(g) != 1 || g[0].Value != "5.6.7.8" || g[0].Extra != "admin" {
		t.Errorf("NewAdminSources: %+v %v", g, err)
	}
	if g, err := r.NewCountries(ctx, base, from, to); err != nil || len(g) != 1 || g[0].Value != "Brazil" || g[0].Extra != "dst" {
		t.Errorf("NewCountries: %+v %v", g, err)
	}
	if g, err := r.NewThreats(ctx, base, from, to); err != nil || len(g) != 1 || g[0].Value != "Yeni.Imza" || g[0].Extra != "critical" || !g[0].Blocked {
		t.Errorf("NewThreats: %+v %v", g, err)
	}
	if g, err := r.Resources(ctx, from, to); err != nil || len(g) != 1 || g[0].CPU != 90 || g[0].Mem != 33 {
		t.Errorf("Resources: %+v %v", g, err)
	}
	// IP veritabanı yokken de gönderim bulunur, yalnız kurumu boş kalır.
	if g, err := r.Uploads(ctx, base, from, to, 200); err != nil || len(g) != 1 || g[0].Bytes != 300 || g[0].Dst != "" {
		t.Errorf("Uploads (sözlüksüz): %+v %v", g, err)
	}
	var db string
	q1(t, ctx, conn, "SELECT currentDatabase()", &db)
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	if g, err := r.Uploads(ctx, base, from, to, 200); err != nil || len(g) != 1 || g[0].IP != "10.0.0.9" || g[0].Bytes != 300 || g[0].PastPeak != 40 || g[0].Dst != "8.8.8.8" || g[0].Share != 1 || g[0].Channel != "web" || g[0].Others != 0 {
		t.Errorf("Uploads: %+v %v", g, err)
	}
	if g, err := r.DeviceWindow(ctx, from, to); err != nil || len(g) != 1 || g[0].Blocked != 52 || g[0].Threat != 2 {
		t.Errorf("DeviceWindow: %+v %v", g, err)
	}
	if g, err := r.DeviceHours(ctx, base, from); err != nil || len(g) != 1 || g[0].Logs != 4 || !g[0].Hour.Equal(old.Truncate(time.Hour)) {
		t.Errorf("DeviceHours: %+v %v", g, err)
	}
}

func TestAnomalyStore(t *testing.T) {
	conn, ctx := migrated(t)
	s, r := NewAnomalyStore(conn), NewReader(conn)
	if e, err := s.Empty(ctx); err != nil || !e {
		t.Fatalf("Empty: %v %v", e, err)
	}
	now := time.Now().UTC().Truncate(time.Millisecond)
	a := Anomaly{ID: "a1", Kind: "log_spike", Devid: "FG1", Severity: "high", Status: "open", Score: 9.5, Observed: 100, Expected: 10, Details: "{}", FirstSeen: now.Add(-time.Hour), LastSeen: now}
	b := a
	b.ID, b.Severity, b.Devid = "b1", "medium", "FG2"
	if err := s.Put(ctx, a, b); err != nil {
		t.Fatal(err)
	}
	if l, err := r.OpenAnomalies(ctx); err != nil || len(l) != 1 || l[0].ID != "a1" || !l[0].LastSeen.Equal(now) {
		t.Errorf("OpenAnomalies: %+v %v", l, err)
	}
	a.Status = "dismissed"
	if err := s.Put(ctx, a); err != nil {
		t.Fatal(err)
	}
	if g, ok, err := s.Get(ctx, "a1"); err != nil || !ok || g.Status != "dismissed" {
		t.Errorf("Get: %+v %v %v", g, ok, err)
	}
	if l, err := s.Live(ctx, now.Add(-time.Hour), now.Add(time.Hour)); err != nil || len(l) != 2 {
		t.Errorf("Live: %+v %v", l, err)
	}
	if l, err := s.Live(ctx, now.Add(time.Hour), now.Add(time.Hour)); err != nil || len(l) != 1 {
		t.Errorf("Live eski susturma: %+v %v", l, err)
	}
	if l, err := r.Anomalies(ctx, now.Add(-time.Minute), now.Add(time.Minute), []string{"FG2"}, 10); err != nil || len(l) != 1 || l[0].ID != "b1" {
		t.Errorf("Anomalies: %+v %v", l, err)
	}
	if l, err := r.Anomalies(ctx, now.Add(time.Minute), now.Add(time.Hour), nil, 10); err != nil || len(l) != 0 {
		t.Errorf("aralık dışı: %+v %v", l, err)
	}
}

func TestRuleStats(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Millisecond)
	n := 0
	rec := func(kind, dev, entity, sev, status, by, details string, ago time.Duration) Anomaly {
		n++
		return Anomaly{ID: fmt.Sprint("r", n), Kind: kind, Devid: dev, Entity: entity, Severity: sev, Status: status, UpdatedBy: by, Details: details, FirstSeen: now.Add(-ago), LastSeen: now.Add(-ago)}
	}
	first := rec("port_scan", "FG1", "10.0.0.1", "low", "open", "", "{}", time.Hour)
	s := NewAnomalyStore(conn)
	if err := s.Put(ctx, first,
		rec("port_scan", "FG1", "10.0.0.1", "high", "resolved", "", `{"repeats":3}`, 2*time.Hour),
		rec("port_scan", "FG2", "10.0.0.2", "low", "resolved", "admin", "{}", 3*time.Hour),
		rec("port_scan", "FG1", "10.0.0.3", "low", "ack", "admin", "{}", 60*time.Hour),
		rec("beacon", "FG1", "10.0.0.3", "low", "open", "", "{}", 50*24*time.Hour)); err != nil {
		t.Fatal(err)
	}
	first.Status = "dismissed" // son sürüm sayılır
	if err := s.Put(ctx, first); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	l, err := r.RuleStats(ctx, now.Add(-30*24*time.Hour), now, nil)
	want := RuleStat{Kind: "port_scan", Total: 4, Active: 1, FalseAlarm: 1, Handled: 1, Closed: 1, Heavy: 1, Repeats: 3, Subjects: 3, TopEntity: "10.0.0.1", TopCount: 2, Last: now.Add(-time.Hour), Days: [7]uint64{3, 0, 1}}
	if err != nil || len(l) != 1 || l[0] != want {
		t.Errorf("RuleStats: %+v %v\nbeklenen %+v", l, err, want)
	}
	if l, err := r.RuleStats(ctx, now.Add(-30*24*time.Hour), now, []string{"FG2"}); err != nil || len(l) != 1 || l[0].Total != 1 {
		t.Errorf("cihaz süzgeci: %+v %v", l, err)
	}
}
