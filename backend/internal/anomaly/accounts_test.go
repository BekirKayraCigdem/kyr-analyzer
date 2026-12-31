package anomaly

import (
	"context"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func TestDistance(t *testing.T) {
	for _, c := range []struct {
		a, b   string
		lo, hi float64
	}{{"TR", "BG", 1, 600}, {"TR", "DE", 1300, 1800}, {"RU", "UA", 1, 800}, {"US", "CA", 1, 700}, {"TR", "BR", 7000, 11000}, {"US", "RU", 4000, 7000}, {"TR", "ZZ", 0, 0}} {
		if d := distance(c.a, c.b); d < c.lo || d > c.hi || d != distance(c.b, c.a) {
			t.Errorf("%s-%s = %.0f km", c.a, c.b, d)
		}
	}
	for cc, l := range places {
		for _, p := range l {
			if len(cc) != 2 || p[0] < -60 || p[0] > 75 || p[1] < -180 || p[1] > 180 {
				t.Errorf("%s: %v", cc, p)
			}
		}
	}
}

func TestAccountFindings(t *testing.T) {
	now := time.Date(2026, 7, 1, 12, 0, 0, 0, time.UTC)
	in := func(user, cc, src string, ago time.Duration) store.Login {
		return store.Login{Devid: "FG1", Kind: "vpn", User: user, CC: cc, Src: src, OK: 1, First: now.Add(-ago), Last: now.Add(-ago)}
	}
	work := [24]uint64{8: 20, 9: 20, 10: 20, 13: 20, 14: 20, 15: 20, 16: 20}
	habit := func(days uint64) store.LoginHabit {
		return store.LoginHabit{Days: days, First: now.Add(-60 * 24 * time.Hour), Countries: []string{"TR"}, Hours: work}
	}
	src := &fakeSrc{
		trail: []store.Login{
			in("gezgin", "TR", "1.1.1.1", 2*time.Hour), in("gezgin", "BR", "2.2.2.2", 10*time.Minute), // 9 bin km, 2 saat
			in("ucak", "TR", "1.1.1.1", 6*time.Hour), in("ucak", "DE", "3.3.3.3", 10*time.Minute), // uçakla olur; ülke yeni
			in("komsu", "TR", "1.1.1.1", 20*time.Minute), in("komsu", "BG", "4.4.4.4", 10*time.Minute),
			in("eski", "BR", "2.2.2.2", 5*time.Hour), in("eski", "TR", "1.1.1.1", 4*time.Hour), in("eski", "TR", "1.1.1.1", 5*time.Minute), // önceki taramanın işi
			in("yeni", "DE", "3.3.3.3", 10*time.Minute), // geçmişi yok
			in("gececi", "TR", "1.1.1.1", 30*time.Minute),
			in("ofis", "", "10.0.0.5", 30*time.Minute),
		},
		habits: map[string]store.LoginHabit{"vpn|gezgin": habit(40), "vpn|ucak": habit(40), "vpn|komsu": {Days: 40, First: now.Add(-60 * 24 * time.Hour), Countries: []string{"BG", "TR"}, Hours: [24]uint64{11: 5}},
			"vpn|eski": {Days: 40, First: now.Add(-60 * 24 * time.Hour), Countries: []string{"BR", "TR"}, Hours: [24]uint64{11: 5}}, "vpn|gececi": {Days: 40, First: now.Add(-60 * 24 * time.Hour), Countries: []string{"TR"}, Hours: [24]uint64{2: 40}}, "vpn|ofis": habit(5)},
	}
	run := func(l Limits) map[string]Finding {
		list, err := accounts(context.Background(), src, now, l)
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]Finding{}
		for _, f := range list {
			out[f.Kind+"/"+f.Entity] = f
		}
		return out
	}
	got := run(Limits{tz: "UTC"})
	if len(got) != 3 || got["impossible_travel/gezgin"].Severity != High || got["new_login_country/ucak"].Severity != Medium || got["odd_hour_login/gececi"].Severity != Low {
		t.Fatalf("bulgular = %+v", got)
	}
	if d := got["impossible_travel/gezgin"].Details; d["from_cc"] != "TR" || d["cc"] != "BR" || d["peer"] != "2.2.2.2" || d["source"] != "1.1.1.1" {
		t.Errorf("ayrıntı = %v", d)
	}
	if got := run(Limits{tz: "UTC", skip: func(_, _, v string) bool { return v == "2.2.2.2" }}); len(got["impossible_travel/gezgin"].Entity) != 0 {
		t.Errorf("istisna adresi sayıldı: %v", got)
	}
	// Saat yerel dilimdedir: 11:30 UTC, Tokyo'da 20:30.
	if got := run(Limits{tz: "Asia/Tokyo"}); got["odd_hour_login/komsu"].Observed != 20 {
		t.Errorf("yerel saat = %+v", got["odd_hour_login/komsu"])
	}
}

func TestAccountRisk(t *testing.T) {
	list := []store.Anomaly{
		{Kind: ImpossibleTravel, Entity: "ali", Severity: High, Status: Open},
		{Kind: BruteForce, Entity: "1.2.3.4", Severity: Critical, Status: Open, Details: `{"users":"Ali, veli"}`},
		{Kind: BruteForce, Entity: "1.2.3.5", Severity: High, Status: Open, Details: `{"users":"can"}`}, // başarılı giriş yok
		{Kind: OddHour, Entity: "can", Severity: Low, Status: Dismissed},
		{Kind: ConfigChange, Entity: "system.admin", Severity: Medium, Status: Ack, Details: `{"users":"can, can"}`},
	}
	r := Accounts(list, map[string]uint64{"ali": 0, "veli": 100, "can": 0, "bos": 0})
	if len(r) != 4 || len(r["ali"].Anomalies) != 2 || len(r["veli"].Anomalies) != 1 || len(r["can"].Anomalies) != 1 || r["bos"].Score != 0 || r["ali"].Score <= r["veli"].Score || r["veli"].Score <= r["can"].Score {
		t.Errorf("risk = %+v", r)
	}
}
