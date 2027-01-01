package store

import (
	"testing"
	"time"
)

func TestVPNSessions(t *testing.T) {
	t0 := time.Date(2026, 12, 30, 8, 0, 0, 0, time.UTC)
	at := func(m int) time.Time { return t0.Add(time.Duration(m) * time.Minute) }
	ev := func(m int, action, typ, id, user, remote string, dur int, bytes uint64) VPNEvent {
		return VPNEvent{Ts: at(m), Devid: "FG", Action: action, Type: typ, ID: id, User: user, Remote: remote, Duration: uint32(dur * 60), Sent: bytes}
	}
	run := func(now int, e ...VPNEvent) []VPNSession { return VPNSessions(e, at(now)) }
	one := func(name string, got []VPNSession, status string, start, end int, bytes uint64) VPNSession {
		t.Helper()
		if len(got) != 1 {
			t.Fatalf("%s: %+v", name, got)
		}
		s := got[0]
		if s.Status != status || !s.Start.Equal(at(start)) || !s.End.Equal(at(end)) || s.Sent != bytes {
			t.Errorf("%s: %+v", name, s)
		}
		return s
	}
	s := one("aynı numaralı web+tünel", run(100,
		ev(0, "tunnel-up", "ssl-web", "7", "ali", "1.1.1.1", 0, 0), ev(1, "tunnel-up", "ssl-tunnel", "7", "ali", "1.1.1.1", 0, 0),
		ev(10, "tunnel-stats", "ssl-tunnel", "7", "ali", "1.1.1.1", 10, 50),
		ev(30, "tunnel-down", "ssl-tunnel", "7", "ali", "1.1.1.1", 29, 90), ev(31, "tunnel-down", "ssl-web", "7", "ali", "1.1.1.1", 31, 10)), VPNClosed, 0, 31, 90)
	if s.User != "ali" || s.Type != "ssl-tunnel" {
		t.Errorf("tür/kullanıcı: %+v", s)
	}
	one("ayrı numaralı web+tünel", run(40, ev(0, "tunnel-up", "ssl-web", "7", "ali", "1.1.1.1", 0, 0), ev(1, "tunnel-up", "ssl-tunnel", "8", "ali", "1.1.1.1", 0, 0)), VPNActive, 1, 1, 0)
	one("istatistik taze", run(40, ev(0, "tunnel-up", "ssl-tunnel", "7", "ali", "1.1.1.1", 0, 0), ev(20, "tunnel-stats", "ssl-tunnel", "7", "ali", "1.1.1.1", 20, 5)), VPNActive, 0, 20, 5)
	one("istatistik kesilmiş", run(80, ev(0, "tunnel-up", "ssl-tunnel", "7", "ali", "1.1.1.1", 0, 0), ev(20, "tunnel-stats", "ssl-tunnel", "7", "ali", "1.1.1.1", 20, 5)), VPNUnknown, 0, 20, 5)
	one("kapanış hiç gelmemiş", run(25*60, ev(0, "tunnel-up", "", "", "ali", "1.1.1.1", 0, 0)), VPNUnknown, 0, 0, 0)
	one("açılış kaçmış", run(60, ev(50, "tunnel-down", "ssl-tunnel", "7", "ali", "1.1.1.1", 90, 9)), VPNClosed, -40, 50, 9)

	// GlobalProtect'te numara yoktur: kullanıcı ve adres eşler, iki ayrı bağlantı iki oturumdur.
	if g := run(100, ev(0, "tunnel-up", "", "", "Ali", "1.1.1.1", 0, 0), ev(5, "tunnel-down", "", "", "ali", "1.1.1.1", 5, 0),
		ev(20, "tunnel-up", "", "", "ali", "1.1.1.1", 0, 0), ev(21, "tunnel-up", "", "", "veli", "1.1.1.1", 0, 0)); len(g) != 3 || g[0].Status != VPNClosed || g[1].Status != VPNActive || g[2].User != "veli" {
		t.Errorf("GP: %+v", g)
	}
	// Aynı iç adres başka kullanıcıya verilmişse önceki oturum bitmiştir.
	a, b, c := ev(0, "tunnel-up", "ssl-tunnel", "7", "ali", "1.1.1.1", 0, 0), ev(10, "tunnel-up", "ssl-tunnel", "8", "veli", "2.2.2.2", 0, 0), ev(12, "tunnel-up", "ssl-tunnel", "9", "can", "3.3.3.3", 0, 0)
	a.Inner, b.Inner, c.Inner = "10.212.134.9", "10.212.134.9", "10.212.134.10"
	if g := run(20, a, b, c); len(g) != 3 || g[0].Status != VPNUnknown || g[1].Status != VPNActive || g[2].Status != VPNActive {
		t.Errorf("iç adres: %+v", g)
	}
	site := ev(0, "tunnel-stats", "ipsec", "3", "203.0.113.5", "203.0.113.5", 600, 77)
	site.Tunnel, site.XAuth = "Merkez-Sube", "N/A"
	if s := one("siteler arası", run(5, site), VPNActive, -600, 0, 77); s.User != "" || s.Tunnel != "Merkez-Sube" {
		t.Errorf("site: %+v", s)
	}
	site.XAuth = "ayse"
	if s := run(5, site)[0]; s.User != "ayse" {
		t.Errorf("uzak kullanıcı IPsec: %+v", s)
	}
}
