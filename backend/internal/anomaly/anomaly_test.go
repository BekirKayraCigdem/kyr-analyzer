package anomaly

import (
	"context"
	"errors"
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

type fakeSrc struct {
	threats    []store.Fresh
	hours, win []store.DeviceHour
	ups        []store.Upload
	ports      []store.Scan
	exposed    []store.Fresh
	fails      []store.LoginFail
	countries  []store.Fresh
	err        error
	newUps     []store.NewUpload
	slowUps    []store.SlowUpload
	trail      []store.Login
	tries      []store.LoginTry
	habits     map[string]store.LoginHabit
	sig        map[string][]store.Signal // Compromised, Unblocked, Lateral, DNS, Config, Beacons, Watch
	intel      []store.IntelContact
	records    []store.Anomaly
	traits     map[string]store.HostTraits
	asked      []string
	known      map[string]bool
	guesses    []store.ServiceGuess
}

func (f *fakeSrc) LoginSources(context.Context, []string, time.Time, time.Time) (map[string]bool, error) {
	return f.known, nil
}
func (f *fakeSrc) Outbreaks(context.Context, time.Time, time.Time, int) ([]store.Signal, error) {
	return f.sig["Outbreak"], nil
}
func (f *fakeSrc) ServiceGuesses(context.Context, time.Time, time.Time, int) ([]store.ServiceGuess, error) {
	return f.guesses, nil
}

func (f *fakeSrc) Compromised(context.Context, time.Time, time.Time) ([]store.Signal, error) {
	return f.sig["Compromised"], nil
}
func (f *fakeSrc) UnblockedThreats(context.Context, time.Time, time.Time) ([]store.Signal, error) {
	return f.sig["Unblocked"], nil
}
func (f *fakeSrc) LateralMoves(context.Context, time.Time, time.Time, int) ([]store.Signal, error) {
	return f.sig["Lateral"], nil
}
func (f *fakeSrc) DNSTunnels(context.Context, time.Time, time.Time, int) ([]store.Signal, error) {
	return f.sig["DNS"], nil
}
func (f *fakeSrc) ConfigChanges(context.Context, time.Time, time.Time) ([]store.Signal, error) {
	return f.sig["Config"], nil
}
func (f *fakeSrc) Beacons(context.Context, time.Time, time.Time, time.Time) ([]store.Signal, error) {
	return f.sig["Beacons"], nil
}
func (f *fakeSrc) WatchHits(context.Context, time.Time, time.Time, []netip.Prefix, []string) ([]store.Signal, error) {
	return f.sig["Watch"], nil
}

func (f *fakeSrc) DeviceHours(_ context.Context, from, to time.Time) ([]store.DeviceHour, error) {
	var out []store.DeviceHour
	for _, h := range f.hours {
		if !h.Hour.Before(from) && h.Hour.Before(to) {
			out = append(out, h)
		}
	}
	return out, f.err
}
func (f *fakeSrc) DeviceWindow(context.Context, time.Time, time.Time) ([]store.DeviceHour, error) {
	return f.win, f.err
}
func (f *fakeSrc) Uploads(context.Context, time.Time, time.Time, time.Time, uint64) ([]store.Upload, error) {
	return f.ups, nil
}
func (f *fakeSrc) PortScans(context.Context, time.Time, time.Time, int) ([]store.Scan, error) {
	return f.ports, nil
}
func (f *fakeSrc) HostSweeps(context.Context, time.Time, time.Time, int) ([]store.Scan, error) {
	return nil, nil
}
func (f *fakeSrc) LoginFails(context.Context, time.Time, time.Time, int) ([]store.LoginFail, error) {
	return f.fails, nil
}
func (f *fakeSrc) LoginTries(context.Context, time.Time, time.Time) ([]store.LoginTry, error) {
	return f.tries, nil
}
func (f *fakeSrc) LoginTrail(context.Context, time.Time, time.Time) ([]store.Login, error) {
	return f.trail, nil
}
func (f *fakeSrc) LoginHabits(context.Context, []string, time.Time, time.Time, string) (map[string]store.LoginHabit, error) {
	return f.habits, nil
}
func (f *fakeSrc) NewUploads(context.Context, time.Time, time.Time, time.Time, uint64) ([]store.NewUpload, error) {
	return f.newUps, nil
}
func (f *fakeSrc) SlowUploads(context.Context, time.Time, uint64) ([]store.SlowUpload, error) {
	return f.slowUps, nil
}
func (f *fakeSrc) NewExposed(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
	return f.exposed, nil
}
func (f *fakeSrc) NewAdminSources(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
	return nil, nil
}
func (f *fakeSrc) NewCountries(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
	return f.countries, nil
}
func (f *fakeSrc) NewThreats(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
	return f.threats, nil
}
func (f *fakeSrc) Resources(context.Context, time.Time, time.Time) ([]store.Resource, error) {
	return nil, nil
}

type memStore struct{ m map[string]store.Anomaly }

func (s *memStore) Live(_ context.Context, since, resolved time.Time) ([]store.Anomaly, error) {
	var out []store.Anomaly
	for _, a := range s.m {
		if a.Status == Open || a.Status == Ack || a.Status == Dismissed && !a.UpdatedAt.Before(since) || a.Status == Resolved && a.UpdatedBy == "" && !a.LastSeen.Before(resolved) {
			out = append(out, a)
		}
	}
	return out, nil
}
func (s *memStore) Get(_ context.Context, id string) (store.Anomaly, bool, error) {
	a, ok := s.m[id]
	return a, ok, nil
}
func (s *memStore) Empty(context.Context) (bool, error) { return len(s.m) == 0, nil }
func (s *memStore) Put(_ context.Context, l ...store.Anomaly) error {
	for _, a := range l {
		a.UpdatedAt = a.LastSeen
		s.m[a.ID] = a
	}
	return nil
}
func (s *memStore) only(t *testing.T) store.Anomaly {
	t.Helper()
	if len(s.m) != 1 {
		t.Fatalf("kayıt sayısı %d, want 1: %+v", len(s.m), s.m)
	}
	for _, a := range s.m {
		return a
	}
	panic("ulaşılamaz")
}

var t0 = time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC)

// steady her saat n log (blocked engellenen) üretir.
func steady(days, n, blocked int) []store.DeviceHour {
	var out []store.DeviceHour
	for h := t0.Add(-time.Duration(days) * 24 * time.Hour); h.Before(t0.Add(-time.Hour)); h = h.Add(time.Hour) {
		out = append(out, store.DeviceHour{Devid: "FG1", Hour: h, Logs: uint64(n + h.Hour()%5), Blocked: uint64(blocked)})
	}
	return out
}

func kinds(fs []Finding) map[string]Finding {
	m := map[string]Finding{}
	for _, f := range fs {
		m[f.Kind] = f
	}
	return m
}

func TestVolume(t *testing.T) {
	l := LimitsFor("medium")
	run := func(src *fakeSrc) map[string]Finding {
		t.Helper()
		f, err := volume(context.Background(), src, t0, l)
		if err != nil {
			t.Fatal(err)
		}
		return kinds(f)
	}
	win := func(logs, blocked uint64) []store.DeviceHour {
		return []store.DeviceHour{{Devid: "FG1", Logs: logs, Blocked: blocked}}
	}
	if got := run(&fakeSrc{hours: steady(5, 250, 180), win: win(300, 200)}); len(got) != 0 {
		t.Errorf("olağan saat bulgu üretti: %+v", got)
	}
	// Engelleme kaynaklı artış: yalnız deny_spike kalır.
	got := run(&fakeSrc{hours: steady(5, 250, 180), win: win(2821, 2669)})
	if len(got) != 1 || got[DenySpike].Observed != 2669 || got[DenySpike].Expected != 180 {
		t.Errorf("engelleme artışı: %+v", got)
	}
	got = run(&fakeSrc{hours: steady(5, 250, 0), win: win(2821, 10)})
	if len(got) != 1 || got[LogSpike].Severity == "" {
		t.Errorf("log artışı: %+v", got)
	}
	// Pencerede hiç log yok: cihaz DeviceWindow'da görünmez.
	got = run(&fakeSrc{hours: steady(5, 250, 0)})
	if got[LogDrop].Severity != High {
		t.Errorf("log kesilmesi: %+v", got)
	}
	// Yeterli geçmiş yoksa sessiz kalır.
	if got := run(&fakeSrc{hours: steady(1, 250, 0)[:10], win: win(5000, 0)}); len(got) != 0 {
		t.Errorf("az veride bulgu: %+v", got)
	}
}

func TestVolumeSeasonal(t *testing.T) {
	// Her gün 06-08 arası yoğun: aynı saatteki yoğunluk anomali değildir.
	var h []store.DeviceHour
	for x := t0.Add(-10 * 24 * time.Hour); x.Before(t0.Add(-time.Hour)); x = x.Add(time.Hour) {
		n := uint64(200)
		if x.Hour() >= 5 && x.Hour() <= 8 {
			n = 3000
		}
		h = append(h, store.DeviceHour{Devid: "FG1", Hour: x, Logs: n})
	}
	f, err := volume(context.Background(), &fakeSrc{hours: h, win: []store.DeviceHour{{Devid: "FG1", Logs: 3100}}}, t0, LimitsFor("medium"))
	if err != nil || len(f) != 0 {
		t.Errorf("mevsimsel yoğunluk: %+v %v", f, err)
	}
}

func TestVolumeQuietDay(t *testing.T) {
	// Hafta sonu hacmi hafta içinin onda biri. Salı gününe denk gelen tatilde aynı düzey düşüş sayılmaz,
	// bunun çok altı ve tam sessizlik sayılır. Geçmişteki bir günlük kesinti sakinlik sanılmaz.
	hist := func(outage bool) []store.DeviceHour {
		var h []store.DeviceHour
		for x := t0.Add(-14 * 24 * time.Hour); x.Before(t0.Add(-time.Hour)); x = x.Add(time.Hour) {
			n := uint64(130000)
			if d := x.Weekday(); d == time.Saturday || d == time.Sunday {
				n = 14000
			}
			if outage && x.After(t0.Add(-5*24*time.Hour)) && x.Before(t0.Add(-4*24*time.Hour)) {
				continue
			}
			h = append(h, store.DeviceHour{Devid: "FG1", Hour: x, Logs: n})
		}
		return h
	}
	for _, c := range []struct {
		logs   uint64
		outage bool
		want   string
	}{{13400, false, ""}, {13400, true, ""}, {3000, false, Medium}, {3000, true, Medium}, {0, false, High}} {
		src := &fakeSrc{hours: hist(c.outage)}
		if c.logs > 0 {
			src.win = []store.DeviceHour{{Devid: "FG1", Logs: c.logs}}
		}
		f, err := volume(context.Background(), src, t0, LimitsFor("medium"))
		if err != nil || kinds(f)[LogDrop].Severity != c.want {
			t.Errorf("%+v: %+v %v", c, f, err)
		}
	}
}

func TestOtherDetectors(t *testing.T) {
	src := &fakeSrc{
		hours: steady(5, 250, 0), win: []store.DeviceHour{{Devid: "FG1", Logs: 250}},
		ups: []store.Upload{{Devid: "FG1", IP: "10.0.0.5", Bytes: 2 << 30, PastPeak: 10 << 20}, {Devid: "FG1", IP: "8.8.8.8", Bytes: 2 << 30},
			{Devid: "FG1", IP: "10.0.0.6", Bytes: 200 << 20, PastPeak: 150 << 20}},
		ports:     []store.Scan{{Devid: "FG1", Src: "1.2.3.4", Target: "10.0.0.1", Distinct: 500, Attempts: 600}, {Devid: "FG1", Src: "1.2.3.4", Target: "10.0.0.2", Distinct: 60}, {Devid: "FG1", Src: "10.0.0.7", Target: "10.0.0.2", Distinct: 500}},
		fails:     []store.LoginFail{{Devid: "FG1", Src: "5.6.7.8", Fails: 9, Users: []string{"admin"}, SuccessfulAfter: true}},
		countries: []store.Fresh{{Devid: "FG1", Value: "Brazil", Extra: "src", Count: 4}},
	}
	st := &memStore{m: map[string]store.Anomaly{}}
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return t0 }, nil)
	if err := e.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := map[string]store.Anomaly{}
	for _, a := range st.m {
		got[a.Kind+"/"+a.Entity] = a
	}
	want := map[string]string{"upload_spike/10.0.0.5": High, "port_scan/1.2.3.4": Low, "brute_force/5.6.7.8": Critical, "new_country/src:Brazil": Medium, "port_scan/10.0.0.7": High}
	if len(got) != len(want) {
		t.Errorf("bulgular: %+v", got)
	}
	for k, sev := range want {
		if got[k].Severity != sev {
			t.Errorf("%s önem %q, want %q", k, got[k].Severity, sev)
		}
	}
	var list []store.Anomaly
	for _, a := range st.m {
		list = append(list, a)
	}
	if r := RiskScore(list); r < 70 || r > 100 {
		t.Errorf("risk %d", r)
	}
	if RiskScore(nil) != 0 {
		t.Error("boş risk 0 olmalı")
	}
}

func TestLifecycle(t *testing.T) {
	ctx := context.Background()
	src := &fakeSrc{fails: []store.LoginFail{{Devid: "FG1", Src: "5.6.7.8", Fails: 9}}}
	st := &memStore{m: map[string]store.Anomaly{}}
	now := t0
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return now }, nil)
	step := func(d time.Duration) {
		t.Helper()
		now = now.Add(d)
		if err := e.Scan(ctx); err != nil {
			t.Fatal(err)
		}
	}
	step(0)
	id := st.only(t).ID
	step(5 * time.Minute)
	if a := st.only(t); a.ID != id || !a.LastSeen.Equal(now) || !a.FirstSeen.Equal(t0) {
		t.Errorf("süren kayıt güncellenmeli: %+v", a)
	}
	if _, err := e.SetStatus(ctx, id, Ack, "bakıyorum", "admin"); err != nil {
		t.Fatal(err)
	}
	step(5 * time.Minute)
	if a := st.only(t); a.Status != Ack || a.Note != "bakıyorum" {
		t.Errorf("üstlenme korunmalı: %+v", a)
	}
	src.fails[0].SuccessfulAfter = true // kötüleşme yeniden açar
	step(5 * time.Minute)
	if a := st.only(t); a.Status != Open || a.Severity != Critical {
		t.Errorf("kötüleşen kayıt: %+v", a)
	}
	if _, err := e.SetStatus(ctx, id, Dismissed, "", "admin"); err != nil {
		t.Fatal(err)
	}
	step(5 * time.Minute)
	if a := st.only(t); a.Status != Dismissed {
		t.Errorf("susturulan kayıt yeniden açılmamalı: %+v", a)
	}
	step(8 * 24 * time.Hour)
	if len(st.m) != 2 {
		t.Errorf("susturma süresi dolunca yeni kayıt açılmalı: %+v", st.m)
	}
	src.fails = nil
	step(10 * time.Minute)
	step(30 * time.Minute)
	for _, a := range st.m {
		if a.Status == Open {
			t.Errorf("koşul bitince kapanmalı: %+v", a)
		}
	}
	if _, err := e.SetStatus(ctx, "yok", Ack, "", ""); !errors.Is(err, ErrNotFound) {
		t.Errorf("err = %v", err)
	}
}

func TestFailedDetectorKeepsRecords(t *testing.T) {
	src := &fakeSrc{hours: steady(5, 250, 0), win: []store.DeviceHour{{Devid: "FG1", Logs: 5000}}}
	st := &memStore{m: map[string]store.Anomaly{}}
	now := t0
	e := NewEngine(src, st, func(context.Context) Options { return Options{Enabled: true} }, func() time.Time { return now }, nil)
	if err := e.Scan(context.Background()); err != nil {
		t.Fatal(err)
	}
	src.err = errors.New("ch yok")
	now = now.Add(3 * time.Hour)
	if err := e.Scan(context.Background()); err == nil {
		t.Error("hata bildirilmeli")
	}
	if a := st.only(t); a.Status != Open {
		t.Errorf("sorgu hatasında kayıt kapanmamalı: %+v", a)
	}
	if e.Status(context.Background()).LastErr == "" {
		t.Error("LastErr dolu olmalı")
	}
}
