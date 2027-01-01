package anomaly

import (
	"context"
	"fmt"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestSprays(t *testing.T) {
	try := func(ip int, user string, fails int, ok bool) store.LoginTry {
		x := store.LoginTry{Devid: "FG1", Kind: "vpn", Src: fmt.Sprintf("198.51.100.%d", ip), CC: "US", User: user, Fails: uint64(fails)}
		if fails > 0 {
			x.FirstFail, x.LastFail = t0.Add(-40*time.Minute), t0.Add(-10*time.Minute)
		}
		if ok {
			x.LastOK = t0.Add(-5 * time.Minute)
		}
		return x
	}
	// ips adres, her biri per farklı uydurma ad.
	guess := func(ips, per int) []store.LoginTry {
		var out []store.LoginTry
		for i := range ips {
			for j := range per {
				out = append(out, try(i, fmt.Sprintf("uydurma%d-%d", i, j), 1, false))
			}
		}
		return out
	}
	// Her adres tek bir gerçek hesabı dener (kimlik sunucusu çökmüş gibi).
	staff := func(ips int) []store.LoginTry {
		var out []store.LoginTry
		for i := range ips {
			out = append(out, try(i, fmt.Sprintf("calisan%d", i), 4, false))
		}
		return out
	}
	habits := map[string]store.LoginHabit{"vpn|ayse": {}, "vpn|ali": {}, "vpn|can": {}}
	for i := range 60 {
		habits[fmt.Sprintf("vpn|calisan%d", i)] = store.LoginHabit{}
	}
	aimed := func(user string) []store.LoginTry {
		var out []store.LoginTry
		for i := range 9 {
			out = append(out, try(i, user, 3, false))
		}
		return out
	}
	for _, c := range []struct {
		name  string
		tries []store.LoginTry
		sev   string
		who   string
	}{
		{"uydurma adlar", guess(10, 4), Medium, ""},
		{"az adres", guess(7, 10), "", ""},
		{"az deneme", guess(10, 2), "", ""},
		{"çok adres", guess(40, 2), High, ""},
		{"kimlik sunucusu kesintisi", staff(50), "", ""},
		{"kesinti FIRMA\\ad yazımıyla", func() []store.LoginTry {
			l := staff(50)
			for i := range l {
				l[i].User = `firma\` + l[i].User
			}
			return l
		}(), "", ""},
		{"tek gerçek hesap", aimed("ayse"), Medium, ""},
		{"üç gerçek hesap da denenmiş", append(guess(10, 4), try(1, "ayse", 1, false), try(2, "ali", 1, false), try(3, "can@firma.com", 1, false)), High, ""},
		{"saldırgan girdi", append(guess(10, 4), try(3, "ayse", 1, true)), Critical, "ayse"},
		{"başka ad denemeden giren çalışan", append(guess(10, 4), try(200, "ayse", 1, true)), Medium, ""},
		{"yazım hatası sonrası giriş", append(guess(10, 4), try(200, "aysee", 1, false), try(200, "ayse", 0, true)), Medium, ""},
	} {
		src := &fakeSrc{tries: c.tries, habits: habits}
		f, err := sprays(context.Background(), src, t0, LimitsFor("medium"))
		if err != nil {
			t.Fatal(err)
		}
		if c.sev == "" {
			if len(f) != 0 {
				t.Errorf("%s: %+v", c.name, f)
			}
			continue
		}
		if len(f) != 1 || f[0].Severity != c.sev || f[0].Entity != "vpn" || f[0].Devid != "FG1" {
			t.Errorf("%s: %+v", c.name, f)
			continue
		}
		if who, _ := f[0].Details["entered"].(string); who != c.who {
			t.Errorf("%s: giren %q, want %q", c.name, who, c.who)
		}
	}
	l := LimitsFor("medium")
	l.skip = func(_, _, v string) bool { return v == "198.51.100.1" || v == "198.51.100.2" || v == "198.51.100.3" }
	if f, _ := sprays(context.Background(), &fakeSrc{tries: guess(10, 4)}, t0, l); len(f) != 0 {
		t.Errorf("istisnadaki adresler sayıldı: %+v", f)
	}
}

// Yalnız gerçek olmayan en az üç ad denemiş adresler engellenebilir; saldırı sürdükçe yeni adresler birikir, eskiler düşer.
func TestSprayAttackers(t *testing.T) {
	ctx := context.Background()
	st := &memStore{m: map[string]store.Anomaly{}}
	now := t0
	src := &fakeSrc{habits: map[string]store.LoginHabit{"vpn|ayse": {}}}
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return now }, nil)
	fill := func(base, per int) {
		src.tries = nil
		add := func(ip, user string) {
			src.tries = append(src.tries, store.LoginTry{Devid: "FG1", Kind: "vpn", Src: ip, User: user, Fails: 1, FirstFail: now.Add(-9 * time.Minute), LastFail: now.Add(-9 * time.Minute)})
		}
		for i := range 10 {
			for j := range per {
				add(fmt.Sprintf("198.51.100.%d", base+i), fmt.Sprintf("x%d-%d", i, j))
			}
		}
		add("203.0.113.1", "ayse")
		add("203.0.113.2", "aysee")
		add("203.0.113.2", "ayse")
	}
	fill(0, 5)
	if err := e.Scan(ctx); err != nil {
		t.Fatal(err)
	}
	if l := Attackers(st.only(t).Details); len(l) != 10 || l["198.51.100.3"] != now.Add(-9*time.Minute).Unix() {
		t.Fatalf("ilk: %v", l)
	}
	now = now.Add(time.Hour)
	fill(100, 3) // daha hafif tarama, yeni adresler
	_ = e.Scan(ctx)
	if a := st.only(t); len(Attackers(a.Details)) != 20 || a.Observed < 50 {
		t.Errorf("birikme: %v", a)
	}
	now = now.Add(90 * time.Minute)
	fill(200, 3)
	_ = e.Scan(ctx)
	l := Attackers(st.only(t).Details)
	if _, old := l["198.51.100.3"]; old || len(l) != 20 {
		t.Errorf("eskiyen adresler: %v", l)
	}
}

// Giriş bulgusu daha az denemeyle gelse de ayrıntısı yazılır; sonraki hafif tarama onu silmez. Kısa ara kaydı kapatmaz.
func TestSprayLifecycle(t *testing.T) {
	ctx := context.Background()
	st := &memStore{m: map[string]store.Anomaly{}}
	now := t0
	src := &fakeSrc{habits: map[string]store.LoginHabit{"vpn|ayse": {}}}
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return now }, nil)
	fill := func(per int, ok bool) {
		src.tries = nil
		for i := range 10 {
			for j := range per {
				src.tries = append(src.tries, store.LoginTry{Devid: "FG1", Kind: "vpn", Src: fmt.Sprintf("198.51.100.%d", i), User: fmt.Sprintf("x%d-%d", i, j), Fails: 1, FirstFail: now.Add(-30 * time.Minute)})
			}
		}
		if ok {
			src.tries = append(src.tries, store.LoginTry{Devid: "FG1", Kind: "vpn", Src: "198.51.100.1", User: "ayse", LastOK: now.Add(-time.Minute)})
		}
	}
	scan := func(d time.Duration) store.Anomaly {
		t.Helper()
		now = now.Add(d)
		if err := e.Scan(ctx); err != nil {
			t.Fatal(err)
		}
		return st.only(t)
	}
	fill(9, false)
	if a := scan(0); a.Severity != Medium {
		t.Fatalf("ilk: %+v", a)
	}
	fill(4, true)
	if a := scan(5 * time.Minute); a.Severity != Critical || detail(a, "entered") != "ayse" || detail(a, "peer") != "198.51.100.1" {
		t.Errorf("giriş: %+v", a)
	}
	fill(12, false)
	if a := scan(5 * time.Minute); a.Severity != Critical || detail(a, "entered") != "ayse" {
		t.Errorf("sonraki hafif tarama: %+v", a)
	}
	src.tries = nil
	if a := scan(5 * time.Hour); a.Status != Open {
		t.Errorf("kısa arada kapandı: %+v", a)
	}
	if a := scan(2 * time.Hour); a.Status != Resolved {
		t.Errorf("kapanmadı: %+v", a)
	}
}
