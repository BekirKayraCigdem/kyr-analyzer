package ban

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/store"
)

type mem struct {
	bans  []store.Ban
	anom  []store.Anomaly
	talks map[string]bool
	admin []string
	known map[string]bool
	watch []store.SecurityItem
	inc   []store.Incident
	hits  []store.AttackSource
	err   error
	fails []store.LoginFail
	used  map[string]bool
}

func (m *mem) LoginFails(context.Context, time.Time, time.Time, int) ([]store.LoginFail, error) {
	return m.fails, nil
}
func (m *mem) ContactedNets(context.Context, []string, time.Time) (map[string]bool, error) {
	return m.used, nil
}

func (m *mem) List(context.Context, time.Time) ([]store.Ban, error) {
	return slices.Clone(m.bans), m.err
}
func (m *mem) Put(_ context.Context, l ...store.Ban) error {
	for _, b := range l {
		if i := slices.IndexFunc(m.bans, func(x store.Ban) bool { return x.ID == b.ID }); i >= 0 {
			m.bans[i] = b
		} else {
			m.bans = append(m.bans, b)
		}
	}
	return nil
}
func (m *mem) Anomalies(context.Context, time.Time, time.Time, []string, int) ([]store.Anomaly, error) {
	return slices.Clone(m.anom), nil
}
func (m *mem) Contacted(context.Context, []string, time.Time) (map[string]bool, error) {
	return m.talks, nil
}
func (m *mem) LoginSources(context.Context, []string, time.Time, time.Time) (map[string]bool, error) {
	return m.known, nil
}
func (m *mem) AdminSources(context.Context, time.Time) ([]string, error) { return m.admin, nil }
func (m *mem) Devices(context.Context, time.Time) ([]store.DeviceRow, error) {
	return []store.DeviceRow{{SourceIP: "10.0.0.1"}}, nil
}

func (m *mem) AttackSources(context.Context, time.Time, int, int) ([]store.AttackSource, error) {
	return m.hits, nil
}
func (m *mem) BanEffects(_ context.Context, since map[string]time.Time, _ time.Time) (map[string]store.BanEffect, error) {
	out := map[string]store.BanEffect{}
	if _, ok := since["5.5.5.5"]; ok {
		out["5.5.5.5"] = store.BanEffect{Blocked: uint64(len(since))}
	}
	return out, nil
}

type fixture struct {
	*mem
	e   *Engine
	now time.Time
}

func setup(t *testing.T) *fixture {
	f := &fixture{mem: &mem{}, now: time.Date(2026, 5, 1, 12, 0, 0, 0, time.UTC)}
	f.e = &Engine{Cfg: &conffile.File[Config]{Path: filepath.Join(t.TempDir(), "bans.json"), Default: Defaults}, Store: f, Src: f,
		Watch:     func(context.Context) ([]store.SecurityItem, error) { return f.watch, nil },
		Incidents: func(context.Context) ([]store.Incident, error) { return f.inc, nil },
		Now:       func() time.Time { return f.now }, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return f
}

func (f *fixture) see(kind, sev, ip, details string) {
	f.anom = append(f.anom, store.Anomaly{Kind: kind, Severity: sev, Entity: ip, Status: anomaly.Open, LastSeen: f.now, Details: details})
}

func (f *fixture) apply(t *testing.T, want int) {
	t.Helper()
	if n, err := f.e.Apply(context.Background()); err != nil || n != want {
		t.Fatalf("açılan=%d %v, beklenen %d (%+v)", n, err, want, f.bans)
	}
}

func (f *fixture) config(t *testing.T, fn func(*Config)) {
	t.Helper()
	if _, err := f.e.Cfg.Update(func(c *Config) error { fn(c); return c.Normalize() }); err != nil {
		t.Fatal(err)
	}
}

func TestEscalation(t *testing.T) {
	f := setup(t)
	for i, hours := range []int{1, 24, 168, 0, 0} {
		f.anom = nil
		f.see(anomaly.PortScan, anomaly.Medium, "5.5.5.5", "{}")
		f.apply(t, 1)
		f.apply(t, 0) // zaten engelli
		b := f.bans[len(f.bans)-1]
		if hours == 0 {
			if !b.ExpiresAt.IsZero() || int(b.Level) != i+1 {
				t.Fatalf("%d. ban kalıcı olmalı: %+v", i+1, b)
			}
			f.bans[len(f.bans)-1].ReleasedAt = f.now // sıradaki tur için bitir
			f.now = f.now.Add(25 * time.Hour)
			continue
		}
		if b.ExpiresAt.Sub(b.CreatedAt) != time.Duration(hours)*time.Hour {
			t.Fatalf("%d. ban süresi: %v", i+1, b.ExpiresAt.Sub(b.CreatedAt))
		}
		f.now = b.ExpiresAt.Add(time.Second)
		f.apply(t, 0) // süre doldu ama yeni ihlal yok
	}
}

func TestWhyNotBanned(t *testing.T) {
	f := setup(t)
	f.talks = map[string]bool{"8.8.8.8": true, "9.9.9.9": true}
	f.admin = []string{"10.0.0.50"}
	f.config(t, func(c *Config) {
		c.Allow = []string{"7.7.7.0/24"}
		c.Public.Kinds = []string{anomaly.PortScan, anomaly.BruteForce, anomaly.ThreatPassed}
	})
	f.see(anomaly.PortScan, anomaly.High, "8.8.8.8", "{}")
	f.see(anomaly.ThreatPassed, anomaly.High, "sunucu", `{"source":"9.9.9.9"}`) // konuşulan adres olsa da engellenir
	f.see(anomaly.PortScan, anomaly.High, "7.7.7.7", "{}")
	f.see(anomaly.HostSweep, anomaly.High, "6.6.6.6", "{}")
	f.see(anomaly.BruteForce, anomaly.Low, "5.5.5.5", "{}")
	f.see(anomaly.PortScan, anomaly.Critical, "10.0.0.9", "{}")
	f.see(anomaly.PortScan, anomaly.High, "127.0.0.1", "{}")
	f.see(anomaly.Compromised, anomaly.Critical, "10.0.0.8", `{"target":"4.4.4.4"}`)
	f.see(anomaly.DenySpike, anomaly.Critical, "FG1", "{}")
	f.apply(t, 1)
	if f.bans[0].IP != "9.9.9.9" {
		t.Fatalf("%+v", f.bans)
	}
	_, wait, err := f.e.State(context.Background())
	got := map[string]string{}
	for _, c := range wait {
		got[c.IP] = c.Why
	}
	want := map[string]string{"8.8.8.8": WhyContacted, "7.7.7.7": WhyProtected, "6.6.6.6": WhyKind, "5.5.5.5": WhySeverity, "10.0.0.9": WhyOff, "10.0.0.8": WhyOff}
	if err != nil || len(got) != len(want) {
		t.Fatalf("%v %v", got, err)
	}
	for ip, w := range want {
		if got[ip] != w {
			t.Errorf("%s: %q, beklenen %q", ip, got[ip], w)
		}
	}
	// Yerel kapsam açılınca cihazlar engellenir; FortiGate ve yönetici adresi yine korunur.
	f.config(t, func(c *Config) { c.Local.Enabled = true })
	f.see(anomaly.Lateral, anomaly.Critical, "10.0.0.50", "{}")
	f.see(anomaly.Lateral, anomaly.Critical, "10.0.0.1", "{}")
	f.apply(t, 2)
}

func TestPasswordSpray(t *testing.T) {
	f := setup(t)
	f.known = map[string]bool{"6.6.6.6": true}
	at := func(ago time.Duration) int64 { return f.now.Add(-ago).Unix() }
	f.see(anomaly.PasswordSpray, anomaly.Medium, "vpn", fmt.Sprintf(`{"attackers":{"5.5.5.5":%d,"6.6.6.6":%d,"7.7.7.7":%d,"10.0.0.9":%d}}`, at(time.Minute), at(time.Minute), at(3*time.Hour), at(time.Minute)))
	f.config(t, func(c *Config) {
		c.Public.Kinds = slices.DeleteFunc(c.Public.Kinds, func(k string) bool { return k == anomaly.PasswordSpray })
	})
	f.apply(t, 0) // yönetici kapattıysa engellenmez
	why := func() map[string]string {
		t.Helper()
		_, wait, err := f.e.State(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, c := range wait {
			out[c.IP] = c.Why
		}
		return out
	}
	// Eski deneme ve yerel adres aday bile olmaz.
	if w := why(); len(w) != 2 || w["5.5.5.5"] != WhyKind || w["6.6.6.6"] != WhyKind {
		t.Fatalf("adaylar: %v", w)
	}
	f.config(t, func(c *Config) { c.Public.Kinds = append(c.Public.Kinds, anomaly.PasswordSpray) })
	f.apply(t, 1)
	if f.bans[0].IP != "5.5.5.5" || f.bans[0].Kind != anomaly.PasswordSpray {
		t.Fatalf("%+v", f.bans)
	}
	if w := why(); len(w) != 1 || w["6.6.6.6"] != WhyKnown {
		t.Errorf("giriş yapılmış adres: %v", w)
	}
	// Saldırı sürüyor ama bu adres bıraktı: süre dolunca yeniden engellenmez. Yeniden denerse ceza artar.
	f.now = f.bans[0].ExpiresAt.Add(time.Minute)
	f.anom[0].LastSeen = f.now
	f.apply(t, 0)
	f.anom[0].Details = fmt.Sprintf(`{"attackers":{"5.5.5.5":%d}}`, at(10*time.Second))
	f.apply(t, 1)
	if b := f.bans[1]; b.Level != 2 || b.ExpiresAt.Sub(b.CreatedAt) != 24*time.Hour {
		t.Errorf("ikinci engel: %+v", b)
	}
}

func TestManualReleaseAndFeed(t *testing.T) {
	f := setup(t)
	ctx := context.Background()
	if n, err := f.e.Add(ctx, []string{"5.5.5.5", " 5.5.5.5 ", "4.4.4.9/24", "10.1.1.1"}, 2, "not", "ali"); err != nil || n != 3 {
		t.Fatalf("%d %v", n, err)
	}
	var bad Invalid
	for _, v := range []string{"abc", "0.0.0.0/0", "127.0.0.1", "224.0.0.1", ""} {
		if _, err := f.e.Add(ctx, []string{v}, 0, "", "ali"); !errors.As(err, &bad) {
			t.Errorf("%q: %v", v, err)
		}
	}
	if _, err := f.e.Add(ctx, []string{"10.0.0.0/24"}, 0, "", "ali"); !errors.Is(err, ErrProtected) {
		t.Errorf("FortiGate'i içeren ağ: %v", err)
	}
	feed := func(name string, want ...string) {
		t.Helper()
		if l, err := f.e.Feed(ctx, name); err != nil || !slices.Equal(l, want) {
			t.Fatalf("%s=%v %v, beklenen %v", name, l, err, want)
		}
	}
	feed("public", "4.4.4.0/24", "5.5.5.5")
	feed("local", "10.1.1.1")
	f.watch = []store.SecurityItem{{Type: anomaly.Watch, Value: "kotu.example"}, {Type: anomaly.Watch, Value: "3.3.3.3"}, {Type: "ignore", Value: "2.2.2.2"}}
	feed("public", "4.4.4.0/24", "5.5.5.5")
	f.config(t, func(c *Config) { c.IncludeWatch = true; c.Allow = []string{"4.4.4.4"} })
	feed("public", "3.3.3.3", "5.5.5.5") // korunan adresi içeren ağ listeden düştü
	feed("domains", "*.kotu.example", "kotu.example")

	// Aynı adresi yeniden engellemek süreyi değiştirir, ikinci kayıt açmaz.
	if _, err := f.e.Add(ctx, []string{"5.5.5.5"}, 0, "", "ali"); err != nil || len(f.bans) != 3 || !f.bans[0].ExpiresAt.IsZero() {
		t.Fatalf("%+v %v", f.bans, err)
	}
	if _, err := f.e.Release(ctx, f.bans[0].ID, "ali"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.e.Release(ctx, f.bans[0].ID, "ali"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("ikinci kaldırma: %v", err)
	}
	feed("public", "3.3.3.3")
	f.now = f.now.Add(time.Minute)
	f.see(anomaly.PortScan, anomaly.High, "5.5.5.5", "{}")
	f.apply(t, 0) // elle kaldırılan 24 saat dokunulmaz
	f.now = f.now.Add(25 * time.Hour)
	f.anom[0].LastSeen = f.now
	f.apply(t, 1)
	f.err = errors.New("db yok")
	if _, err := f.e.Feed(ctx, "public"); err == nil {
		t.Fatal("hata boş liste gibi dönmemeli")
	}
}

func TestToken(t *testing.T) {
	f := setup(t)
	if f.e.Allowed(FeedUser, "") {
		t.Fatal("parola yokken izin verildi")
	}
	a, _ := f.e.NewToken()
	b, err := f.e.NewToken()
	if err != nil || f.e.Allowed(FeedUser, a) || !f.e.Allowed(FeedUser, b) || f.e.Allowed("x", b) {
		t.Fatal("parola denetimi")
	}
}

func TestNormalize(t *testing.T) {
	for name, fn := range map[string]func(*Config){
		"önem": func(c *Config) { c.Public.MinSeverity = "x" }, "tür": func(c *Config) { c.Local.Kinds = []string{anomaly.DenySpike} },
		"süre": func(c *Config) { c.Steps = []int{0, 1} }, "boş süre": func(c *Config) { c.Steps = nil }, "liste": func(c *Config) { c.Allow = []string{"x"} },
	} {
		c := Defaults()
		fn(&c)
		if c.Normalize() == nil {
			t.Errorf("%s kabul edildi", name)
		}
	}
	c := Defaults()
	if err := c.Normalize(); err != nil {
		t.Fatal(err)
	}
}

func TestIncidentsAndAttacks(t *testing.T) {
	f := setup(t)
	f.known = map[string]bool{"9.0.0.3": true}
	f.talks = map[string]bool{"9.0.0.4": true}
	add := func(id, kind, sev, ip, details string) {
		f.see(kind, sev, ip, details)
		f.anom[len(f.anom)-1].ID = id
	}
	f.config(t, func(c *Config) { c.Public.Kinds = nil }) // yalnız olay ve saldırı kuralları
	add("a1", anomaly.BruteForce, anomaly.High, "9.0.0.1", "{}")
	add("a2", anomaly.LoginCountry, anomaly.High, "ayse", `{"peer":"9.0.0.2"}`) // gezgin çalışan olabilir
	add("a3", anomaly.BruteForce, anomaly.High, "9.0.0.3", "{}")
	add("a4", anomaly.PortScan, anomaly.High, "9.0.0.5", "{}")
	add("a5", anomaly.PortScan, anomaly.High, "9.0.0.6", "{}")
	f.inc = []store.Incident{
		{ID: "x1", Severity: anomaly.High, Status: "new", Anomalies: []string{"a1", "a2", "a3"}, Actors: []string{"9.0.0.1", "9.9.9.1", "10.0.0.7", "user:ayse", "10.0.0.1"}, LastSeen: f.now.Add(-48 * time.Hour)},
		{ID: "x2", Severity: anomaly.Critical, Status: "closed", Anomalies: []string{"a4"}, Actors: []string{"10.0.0.8"}},
		{ID: "x3", Severity: anomaly.Medium, Status: "new", Anomalies: []string{"a5"}, Actors: []string{"10.0.0.9"}},
	}
	f.hits = []store.AttackSource{{IP: "9.0.0.9", Severity: anomaly.Critical, Events: 5, Last: f.now}, {IP: "9.0.0.4", Severity: anomaly.High, Events: 3, Last: f.now}}
	f.apply(t, 2)
	got := map[string]store.Ban{}
	for _, b := range f.bans {
		got[b.IP] = b
	}
	if b := got["9.0.0.1"]; b.Kind != ByIncident || b.Incident != "x1" {
		t.Errorf("olay engeli: %+v", b)
	}
	if got["9.0.0.9"].Kind != ByAttacks {
		t.Errorf("saldırı engeli: %+v", got)
	}
	why := func() map[string]string {
		t.Helper()
		_, wait, err := f.e.State(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		out := map[string]string{}
		for _, c := range wait {
			out[c.IP] = c.Why
		}
		return out
	}
	w := why()
	for ip, want := range map[string]string{"10.0.0.7": WhyAsk, "9.0.0.2": WhyAsk, "9.0.0.4": WhyContacted, "10.0.0.1": WhyProtected, "9.0.0.5": WhyKind, "10.0.0.8": "", "10.0.0.9": "", "9.9.9.1": ""} {
		if w[ip] != want {
			t.Errorf("%s: %q, beklenen %q", ip, w[ip], want)
		}
	}
	// Engellenip kaldırılan iç cihaz aynı olay için hemen yeniden sorulmaz.
	if _, err := f.e.Add(context.Background(), []string{"10.0.0.7"}, 1, "", "admin"); err != nil {
		t.Fatal(err)
	}
	if _, err := f.e.Release(context.Background(), f.bans[len(f.bans)-1].ID, "admin"); err != nil {
		t.Fatal(err)
	}
	if w := why(); w["10.0.0.7"] != "" {
		t.Errorf("yeniden soruldu: %v", w)
	}
	f.config(t, func(c *Config) { c.Incidents, c.Attacks = false, false })
	if w := why(); w["9.0.0.2"] != "" || w["9.0.0.4"] != "" {
		t.Errorf("kapalı kurallar: %v", w)
	}
}

func TestEffects(t *testing.T) {
	f := setup(t)
	if _, err := f.e.Add(context.Background(), []string{"5.5.5.5", "6.6.6.6", "7.7.7.0/24", "9.9.0.0/16"}, 1, "", "admin"); err != nil {
		t.Fatal(err)
	}
	got, err := f.e.Effects(context.Background())
	if err != nil || len(got) != 3 || got[f.bans[0].ID].Blocked != 3 || got[f.bans[1].ID].Blocked != 0 {
		t.Fatalf("%+v %v", got, err)
	}
}
