package store

import (
	"net/netip"
	"os"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestLoginTries(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	add := func(ago time.Duration, l model.Log) {
		l.Ts = now.Add(-ago)
		l.ReceivedAt, l.DevID, l.Type, l.Raw, l.SessionID = l.Ts, "FG1", "event", "x", uint64(len(logs)+1)
		logs = append(logs, l)
	}
	vpn := func(ago time.Duration, action, user, remip string) {
		add(ago, model.Log{Subtype: "vpn", Action: action, User: user, Extra: map[string]string{"remip": remip, "xauthuser": "N/A"}})
	}
	m := time.Minute
	vpn(30*m, "ssl-login-fail", "Ali", "198.51.100.1")
	vpn(20*m, "ssl-login-fail", "ali", "198.51.100.1")
	vpn(10*m, "tunnel-up", "veli", "198.51.100.1")
	vpn(10*m, "tunnel-up", "can", "198.51.100.2")       // hatası olmayan adres
	vpn(90*m, "ssl-login-fail", "eski", "198.51.100.3") // pencere dışı
	vpn(10*m, "ssl-login-fail", "", "198.51.100.4")     // adsız
	add(5*m, model.Log{Subtype: "system", Action: "login", User: "admin", SrcIP: netip.MustParseAddr("10.0.0.9"), Extra: map[string]string{"status": "failed"}})
	add(5*m, model.Log{Subtype: "system", Action: "login", User: "auto-join"})                                         // durumsuz
	add(5*m, model.Log{Subtype: "user", Action: "auth-fail", User: "ali", SrcIP: netip.MustParseAddr("198.51.100.1")}) // aynı denemenin ikinci kaydı
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	var db string
	if err := conn.QueryRow(ctx, "SELECT currentDatabase()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	l, err := r.LoginTries(ctx, now.Add(-time.Hour), now)
	if err != nil || len(l) != 3 {
		t.Fatalf("denemeler = %+v %v", l, err)
	}
	if x := l[0]; x.User != "ali" || x.Kind != "vpn" || x.Src != "198.51.100.1" || x.Fails != 2 || !x.FirstFail.Equal(now.Add(-30*m)) || !x.LastFail.Equal(now.Add(-20*m)) || !x.LastOK.IsZero() {
		t.Errorf("ali = %+v", x)
	}
	if x := l[1]; x.User != "veli" || x.Fails != 0 || !x.FirstFail.IsZero() || !x.LastOK.Equal(now.Add(-10*m)) {
		t.Errorf("veli = %+v", x)
	}
	if g, err := r.LoginSources(ctx, []string{"198.51.100.1", "198.51.100.3", "10.0.0.9"}, now.Add(-24*time.Hour), now.Add(time.Hour)); err != nil || len(g) != 1 || !g["198.51.100.1"] {
		t.Errorf("giriş yapılmış adresler = %v %v", g, err)
	}
	if g, err := r.LoginSources(ctx, []string{"198.51.100.1"}, now.Add(-48*time.Hour), now.Add(-24*time.Hour)); err != nil || len(g) != 0 {
		t.Errorf("aralık dışı = %v %v", g, err)
	}
	if x := l[2]; x.User != "admin" || x.Kind != "admin" || x.Src != "10.0.0.9" || x.Fails != 1 {
		t.Errorf("admin = %+v", x)
	}
}
