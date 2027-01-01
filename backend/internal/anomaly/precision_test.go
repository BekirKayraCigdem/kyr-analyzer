package anomaly

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func testEngine(src *fakeSrc, now *time.Time) (*Engine, *memStore) {
	st := &memStore{m: map[string]store.Anomaly{}}
	return NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return *now }, nil), st
}

// Mesai başlangıcı: saat 06 sakin, 07 yoğun; hafta sonu hep sakin. Her iş günkü sabah yükselişi uyarı değildir,
// onu belirgin aşan artış ise uyarıdır.
func TestWorkdayRamp(t *testing.T) {
	var h []store.DeviceHour
	for x := t0.Add(-14 * 24 * time.Hour); x.Before(t0.Add(-time.Hour)); x = x.Add(time.Hour) {
		n := uint64(5000)
		if d := x.Weekday(); d != time.Saturday && d != time.Sunday && x.Hour() >= 7 && x.Hour() < 16 {
			n = 95000
		}
		h = append(h, store.DeviceHour{Devid: "FG1", Hour: x, Logs: n, Blocked: n / 10})
	}
	for _, c := range []struct {
		logs, blocked uint64
		log, deny     string
	}{{98000, 9900, "", ""}, {400000, 9900, Medium, ""}, {98000, 90000, "", High}} {
		f, err := volume(context.Background(), &fakeSrc{hours: h, win: []store.DeviceHour{{Devid: "FG1", Logs: c.logs, Blocked: c.blocked}}}, t0, LimitsFor("medium"))
		if got := kinds(f); err != nil || got[LogSpike].Severity != c.log || got[DenySpike].Severity != c.deny {
			t.Errorf("%+v: %+v %v", c, f, err)
		}
	}
}

func TestScanSeverity(t *testing.T) {
	l := Limits{banned: func(ip string) bool { return ip == "5.5.5.5" || ip == "5.5.5.6" }}
	got := map[string]string{}
	for _, f := range scans(PortScan, []store.Scan{
		{Src: "1.1.1.1", Target: "10.0.0.1", Distinct: 900},         // dışarıdan, hepsi durduruldu
		{Src: "1.1.1.2", Target: "10.0.0.1", Distinct: 50, Open: 1}, // açık kapı buldu
		{Src: "1.1.1.3", Target: "10.0.0.1", Distinct: 90},          // ikinci hedefte buldu
		{Src: "1.1.1.3", Target: "10.0.0.2", Distinct: 60, Open: 2}, //
		{Src: "5.5.5.5", Target: "10.0.0.1", Distinct: 50},          // engelli ve duruyor
		{Src: "5.5.5.6", Target: "10.0.0.1", Distinct: 50, Open: 1}, // engelli ama geçiyor
		{Src: "10.0.0.9", Target: "10.0.0.1", Distinct: 50},         // iç cihaz
		{Src: "10.0.0.8", Target: "10.0.0.1", Distinct: 500},        //
	}, 40, l) {
		got[f.Entity] = f.Severity
	}
	want := map[string]string{"1.1.1.1": Low, "1.1.1.2": Medium, "1.1.1.3": Medium, "5.5.5.6": Medium, "10.0.0.9": Medium, "10.0.0.8": High}
	if len(got) != len(want) {
		t.Errorf("bulgular: %v", got)
	}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, beklenen %q", k, got[k], v)
		}
	}
}

func TestLoginAfterFailures(t *testing.T) {
	src := &fakeSrc{known: map[string]bool{"2.2.2.2": true}, fails: []store.LoginFail{
		{Src: "2.2.2.2", Fails: 9, Users: []string{"ali"}, SuccessfulAfter: true}, // evden çalışan
		{Src: "3.3.3.3", Fails: 9, Users: []string{"ali"}, SuccessfulAfter: true}}}
	f, err := logins(context.Background(), src, t0, LimitsFor("medium"))
	if err != nil || len(f) != 2 || f[0].Severity != Medium || f[1].Severity != Critical {
		t.Errorf("%+v %v", f, err)
	}
}

func TestUploadToSharedOrg(t *testing.T) {
	big := store.Upload{IP: "10.0.0.5", Bytes: 2 << 30, PastPeak: 10 << 20, Dst: "20.0.0.1", Org: "Bulut", Channel: "web", Share: 0.9, Others: 40}
	storage, mixed, rare := big, big, big
	storage.Channel, mixed.Share, rare.Others = "storage", 0.2, 1
	for i, c := range []struct {
		u    store.Upload
		want string
	}{{big, Low}, {storage, High}, {mixed, High}, {rare, High}} {
		f, err := uploads(context.Background(), &fakeSrc{ups: []store.Upload{c.u}}, t0, LimitsFor("medium"))
		if err != nil || len(f) != 1 || f[0].Severity != c.want || f[0].Details["org"] != "Bulut" {
			t.Errorf("%d: %+v %v", i, f, err)
		}
	}
}

func TestOutbreakAndServiceGuess(t *testing.T) {
	src := &fakeSrc{sig: map[string][]store.Signal{"Outbreak": {
		{Entity: "Solucan", Target: "10.0.0.1, 10.0.0.2, 10.0.0.3", Extra: "virus", Count: 4, Passed: 1, Distinct: 3},
		{Entity: "Imza", Extra: "ips", Passed: 2, Distinct: 3}, {Entity: "Posta", Extra: "virus", Distinct: 3}}},
		guesses: []store.ServiceGuess{{Src: "4.4.4.4", Dst: "10.0.0.1", Port: 3389, Sessions: 2000}, {Src: "4.4.4.4", Dst: "10.0.0.2", Port: 22, Sessions: 100},
			{Src: "4.4.4.5", Port: 22, Sessions: 100}, {Src: "4.4.4.6", Port: 22, Sessions: 5000, Days: 20}}}
	l := LimitsFor("medium")
	f, err := outbreaks(context.Background(), src, t0, l)
	if err != nil || len(f) != 3 || f[0].Severity != Critical || f[1].Severity != High || f[2].Severity != Medium {
		t.Errorf("yayılma: %+v %v", f, err)
	}
	f, err = serviceGuesses(context.Background(), src, t0, l)
	if err != nil || len(f) != 3 || f[0].Severity != High || f[0].Details["ports"] != "3389" || f[1].Severity != Medium || f[2].Severity != Low {
		t.Errorf("servis denemesi: %+v %v", f, err)
	}
}

// Her gün tarayan envanter sunucusunun bulgusu düşük önemdedir; aniden artan ya da başka belirtisi olan cihaza dokunulmaz.
func TestSoften(t *testing.T) {
	now := t0
	daily := store.HostTraits{Targets: []uint64{60, 62, 58, 60, 61, 60, 59}}
	move := func(ip string) store.Signal { return store.Signal{Devid: "FG1", Entity: ip, Distinct: 60, Count: 60} }
	src := &fakeSrc{sig: map[string][]store.Signal{"Lateral": {move("10.0.0.1"), move("10.0.0.2"), move("10.0.0.3"), move("10.0.0.4")},
		"Compromised": {{Devid: "FG1", Entity: "10.0.0.3", Count: 1}}},
		traits: map[string]store.HostTraits{"10.0.0.1": daily, "10.0.0.2": {Targets: []uint64{400, 20, 20, 20, 20, 20, 20}}, "10.0.0.3": daily, "10.0.0.4": {Targets: []uint64{60, 0, 0, 0, 0, 0, 0}}}}
	e, st := testEngine(src, &now)
	if err := e.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	for _, a := range st.m {
		if want := map[string]string{"10.0.0.1": Low}[a.Entity]; a.Kind == Lateral && (a.Severity == Low) != (want == Low) {
			t.Errorf("%s önemi %s", a.Entity, a.Severity)
		}
	}
}

// Kısa aralarla yinelenen bulgu tek kayıttır; ağır bulgu ise yeni kayıt açar.
func TestReopen(t *testing.T) {
	now, ctx := t0, context.Background()
	src := &fakeSrc{ports: []store.Scan{{Devid: "FG1", Src: "1.2.3.4", Target: "10.0.0.1", Distinct: 50}}}
	e, st := testEngine(src, &now)
	scan := func(d time.Duration) {
		t.Helper()
		now = now.Add(d)
		if err := e.Scan(ctx); err != nil {
			t.Fatal(err)
		}
	}
	scan(0)
	for range 3 {
		p := src.ports
		src.ports = nil
		scan(time.Hour)
		if a := st.only(t); a.Status != Resolved {
			t.Fatalf("kapanmalı: %+v", a)
		}
		src.ports = p
		scan(2 * time.Hour)
	}
	scan(5 * time.Minute)
	if a := st.only(t); a.Status != Open || !a.FirstSeen.Equal(t0) || repeatsOf(a.Details) != 3 {
		t.Errorf("aynı kayıt sürmeli: %+v", a)
	}
	src.ports = nil
	scan(time.Hour)
	src.ports = []store.Scan{{Devid: "FG1", Src: "1.2.3.4", Target: "10.0.0.1", Distinct: 50}}
	scan(30 * time.Hour)
	if len(st.m) != 2 {
		t.Errorf("bir günden uzun aradan sonra yeni kayıt açılmalı: %d", len(st.m))
	}
	src.ports = nil
	src.fails = []store.LoginFail{{Devid: "FG1", Src: "5.6.7.8", Fails: 90, SuccessfulAfter: true}}
	scan(time.Hour)
	src.fails = nil
	scan(time.Hour)
	src.fails = []store.LoginFail{{Devid: "FG1", Src: "5.6.7.8", Fails: 90, SuccessfulAfter: true}}
	scan(time.Hour)
	if len(st.m) != 4 {
		t.Errorf("ağır bulgu yeniden başlayınca yeni kayıt açılmalı: %d", len(st.m))
	}
}

func TestBannedSourceIsQuiet(t *testing.T) {
	now := t0
	src := &fakeSrc{ports: []store.Scan{{Devid: "FG1", Src: "204.76.203.9", Target: "10.0.0.1", Distinct: 50}}}
	e, st := testEngine(src, &now)
	e.Banned = func(context.Context) ([]netip.Prefix, error) {
		return []netip.Prefix{netip.MustParsePrefix("204.76.203.0/24")}, nil
	}
	if err := e.Scan(context.Background()); err != nil || len(st.m) != 0 {
		t.Errorf("engelli ağın durdurulan taraması: %+v %v", st.m, err)
	}
}

// Durdurulan yeni imza acil değildir; geçen imza kendi önemini korur.
func TestNewThreatSeverity(t *testing.T) {
	src := &fakeSrc{hours: []store.DeviceHour{{Devid: "FG1", Hour: t0.Add(-10 * 24 * time.Hour), Logs: 1}}, threats: []store.Fresh{
		{Devid: "FG1", Value: "durdu", Extra: Critical, Count: 9, Blocked: true}, {Devid: "FG1", Value: "gecti", Extra: Critical, Count: 1}, {Devid: "FG1", Value: "yuksek", Extra: High, Count: 1}}}
	got := map[string]string{}
	for _, d := range detectors {
		if len(d.kinds) == 1 && d.kinds[0] == NewThreat {
			f, err := d.run(context.Background(), src, t0, LimitsFor("medium"))
			if err != nil {
				t.Fatal(err)
			}
			for _, x := range f {
				got[x.Entity] = x.Severity
			}
		}
	}
	if len(got) != 3 || got["durdu"] != Medium || got["gecti"] != Critical || got["yuksek"] != High {
		t.Errorf("önem: %v", got)
	}
}
