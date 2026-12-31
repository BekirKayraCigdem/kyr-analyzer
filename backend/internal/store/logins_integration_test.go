package store

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/migrations"
)

func TestLogins(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	var db string
	if err := conn.QueryRow(ctx, "SELECT currentDatabase()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "INSERT INTO geo_country VALUES ('::ffff:81.0.0.0/104', 'TR'), ('::ffff:177.0.0.0/104', 'BR')"); err != nil {
		t.Fatal(err)
	}
	if err := r.ReloadGeoDict(ctx, "geo_country_dict"); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC().Truncate(time.Hour).Add(30 * time.Minute)
	var logs []model.Log
	add := func(ago time.Duration, l model.Log) {
		l.Ts = now.Add(-ago)
		l.ReceivedAt, l.DevID, l.Type, l.Raw, l.SessionID = l.Ts, "FG1", "event", "x", uint64(len(logs)+1)
		logs = append(logs, l)
	}
	vpn := func(ago time.Duration, action, user, remip, typ string) {
		add(ago, model.Log{Subtype: "vpn", Action: action, User: user, Extra: map[string]string{"remip": remip, "tunneltype": typ, "xauthuser": "N/A"}})
	}
	const D = 24 * time.Hour
	for d := 1; d <= 12; d++ {
		vpn(time.Duration(d)*D, "tunnel-up", "Ali", "81.1.1.1", "ssl-web")
		vpn(time.Duration(d)*D, "tunnel-up", "Ali", "81.1.1.1", "ssl-tunnel")
	}
	vpn(3*time.Hour, "tunnel-up", "ali", "81.1.1.1", "ssl-tunnel")
	vpn(10*time.Minute, "tunnel-up", "ali", "177.1.1.1", "ssl-tunnel")
	vpn(20*time.Minute, "ssl-login-fail", "ali", "177.1.1.2", "")
	vpn(20*time.Minute, "ssl-login-fail", "olmayan", "177.1.1.2", "")
	vpn(20*time.Minute, "tunnel-up", "203.0.113.5", "203.0.113.5", "ipsec") // siteler arası
	vpn(20*time.Minute, "tunnel-down", "ali", "81.1.1.1", "ssl-tunnel")
	add(2*time.Hour, model.Log{Subtype: "system", Action: "login", User: "admin", SrcIP: netip.MustParseAddr("10.0.0.9"), Extra: map[string]string{"status": "success"}})
	add(2*time.Hour, model.Log{Subtype: "system", Action: "login", User: "admin", Extra: map[string]string{"status": "failed"}})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		l, err := r.Accounts(ctx, now.Add(-30*D), now, nil)
		if err != nil || len(l) != 2 {
			t.Fatalf("%s: hesaplar = %+v %v", when, l, err)
		}
		if a := l[0]; a.User != "ali" || a.OK != 14 || a.Srcs != 2 || a.Fail != 1 || a.FailSrcs != 1 || len(a.Countries) != 2 || a.LastSrc != "177.1.1.1" || a.LastCC != "BR" || !a.Last.Equal(now.Add(-10*time.Minute)) {
			t.Errorf("%s: ali = %+v", when, a)
		}
		if a := l[1]; a.User != "admin" || a.OK != 1 || a.Fail != 1 || a.Kinds[0] != "admin" || a.LastSrc != "10.0.0.9" || len(a.Countries) != 0 {
			t.Errorf("%s: admin = %+v", when, a)
		}
	}
	check("canlı")

	trail, err := r.LoginTrail(ctx, now.Add(-time.Hour), now)
	if err != nil || len(trail) != 3 || trail[1].CC != "TR" || trail[2].CC != "BR" || trail[2].User != "ali" {
		// pencereden 24 saat öncesinden eskiler ve bu saatte girişi olmayan hesaplar (admin) gelmez
		t.Errorf("iz = %+v %v", trail, err)
	}
	h, err := r.LoginHabits(ctx, []string{"ali", "admin"}, now.Add(-90*D), now.Add(-time.Hour).Truncate(time.Hour), "Asia/Tokyo")
	ali := h["vpn|ali"]
	if hour := now.Add(9 * time.Hour).Hour(); err != nil || ali.Days < 12 || len(ali.Countries) != 1 || ali.Countries[0] != "TR" || ali.Hours[hour] < 11 || now.Sub(ali.First) < 11*D {
		t.Errorf("alışkanlık = %+v %v", h, err)
	}
	if len(h) != 2 {
		t.Errorf("yönetici alışkanlığı yok: %+v", h)
	}
	hist, err := r.AccountLogins(ctx, "ali", now.Add(-2*D), now, []string{"FG1"}, 3)
	if err != nil || len(hist) != 3 || hist[0].Src != "177.1.1.1" || hist[1].Fail != 1 || !hist[1].First.IsZero() {
		t.Errorf("geçmiş = %+v %v", hist, err)
	}
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version = '0037_logins.sql' SETTINGS mutations_sync = 1"); err != nil {
		t.Fatal(err)
	}
	if a, err := Migrate(ctx, conn, migrations.FS); err != nil || len(a) != 1 {
		t.Fatalf("yeniden migration = %v %v", a, err)
	}
	check("geriye dönük")
}
