package ban

import (
	"context"
	"encoding/json"
	"net/netip"
	"os"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/store"
)

func (f *fixture) active() (out []string) {
	for _, b := range f.bans {
		if b.Active(f.now) {
			out = append(out, b.IP+" "+b.Kind)
		}
	}
	slices.Sort(out)
	return out
}

func TestNetworkBan(t *testing.T) {
	scan := func(f *fixture, ip string) {
		f.anom = nil
		f.see(anomaly.PortScan, anomaly.Low, ip, "{}") // yanıt alamayan dış tarama düşük önemde de engellenir
	}
	f := setup(t)
	scan(f, "204.76.203.1")
	f.apply(t, 1)
	scan(f, "204.76.203.2")
	f.apply(t, 1)
	f.now = f.now.Add(30 * time.Hour) // saatler sonra üçüncü adres
	scan(f, "204.76.203.3")
	f.apply(t, 1)
	if got := f.active(); !slices.Equal(got, []string{"204.76.203.0/24 network"}) {
		t.Fatalf("ağ engeli: %v", got)
	}
	scan(f, "204.76.203.77")
	f.apply(t, 0) // ağ zaten engelli
	if l, err := f.e.Feed(context.Background(), "public"); err != nil || !slices.Equal(l, []string{"204.76.203.0/24"}) {
		t.Errorf("liste: %v %v", l, err)
	}

	// Ağ engellenmeyen durumlar: adresler tek tek engellenir.
	for name, prep := range map[string]func(*fixture){
		"kapalı":    func(f *fixture) { f.config(t, func(c *Config) { c.Networks = false }) },
		"konuşulan": func(f *fixture) { f.used = map[string]bool{"204.76.203.0/24": true} },
		"korunan":   func(f *fixture) { f.config(t, func(c *Config) { c.Allow = []string{"204.76.203.200"} }) },
		"kaldırılan": func(f *fixture) {
			f.bans = append(f.bans, store.Ban{ID: "x", IP: "204.76.203.9", Scope: Public, Source: "auto", CreatedAt: f.now.Add(-2 * time.Hour), ReleasedAt: f.now.Add(-time.Hour)})
		},
	} {
		f := setup(t)
		prep(f)
		for _, ip := range []string{"204.76.203.1", "204.76.203.2", "204.76.203.3"} {
			f.see(anomaly.PortScan, anomaly.Medium, ip, "{}")
		}
		f.apply(t, 3)
		if slices.Contains(f.active(), "204.76.203.0/24 network") {
			t.Errorf("%s: ağ engellenmemeliydi", name)
		}
	}
}

func TestIntelBan(t *testing.T) {
	f := setup(t)
	f.known = map[string]bool{"7.7.7.9": true}
	set := intel.NewSet(intel.Source{Name: "Tarayan", Kind: intel.Attacker, Entries: intel.Entries{Nets: []netip.Prefix{netip.MustParsePrefix("7.7.7.0/24")}}})
	f.e.Intel = func() *intel.Set { return set }
	f.config(t, func(c *Config) { c.Attacks = false })
	f.hits = []store.AttackSource{{IP: "7.7.7.1", Severity: "high", Last: f.now}, {IP: "8.1.1.1", Severity: "high", Last: f.now}}
	f.fails = []store.LoginFail{{Src: "7.7.7.2", Last: f.now}, {Src: "8.1.1.2", Last: f.now}, {Src: "7.7.7.9", Last: f.now}}
	f.apply(t, 2) // listede olmayan ve daha önce giriş yapılmış adres engellenmez
	if got := f.active(); !slices.Equal(got, []string{"7.7.7.1 intel", "7.7.7.2 intel"}) {
		t.Errorf("engeller: %v", got)
	}
}

// Eski ayar dosyası yeni saldırı türlerini bir kez alır; yönetici kapatırsa kapalı kalır.
func TestConfigUpgrade(t *testing.T) {
	f := setup(t)
	old := `{"public":{"enabled":true,"min_severity":"medium","kinds":["port_scan"]},"local":{"enabled":false,"min_severity":"high","kinds":[]},"steps":[1],"allow":[],"incidents":true,"attacks":false}`
	if err := os.WriteFile(f.e.Cfg.Path, []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	c, err := f.e.Cfg.Load()
	if err != nil || !slices.Equal(c.Public.Kinds, []string{"port_scan", "password_spray", "service_brute"}) || !c.Networks || !c.Intel || c.Attacks {
		t.Fatalf("yükseltme: %+v %v", c, err)
	}
	f.config(t, func(c *Config) { c.Public.Kinds, c.Networks = []string{"port_scan"}, false })
	if c, err = f.e.Cfg.Load(); err != nil || len(c.Public.Kinds) != 1 || c.Networks {
		b, _ := json.Marshal(c)
		t.Errorf("yöneticinin seçimi korunmalı: %s %v", b, err)
	}
}

// Düzenli bağlantının hedefi meşru bir bulut servisi olabilir: yalnız tehdit listesindeyse kendiliğinden engellenir.
func TestBeaconBan(t *testing.T) {
	f := setup(t)
	f.see(anomaly.Beacon, anomaly.Medium, "10.0.0.9", `{"target":"52.1.1.1"}`)
	f.apply(t, 0)
	_, wait, err := f.e.State(context.Background())
	if err != nil || !slices.ContainsFunc(wait, func(c Candidate) bool { return c.IP == "52.1.1.1" && c.Why == WhyAsk }) {
		t.Fatalf("sorulmalıydı: %+v %v", wait, err)
	}
	set := intel.NewSet(intel.Source{Name: "C2", Kind: intel.Attacker, Entries: intel.Entries{Nets: []netip.Prefix{netip.MustParsePrefix("52.1.1.1/32")}}})
	f.e.Intel = func() *intel.Set { return set }
	f.apply(t, 1)
	if got := f.active(); !slices.Equal(got, []string{"52.1.1.1 beacon"}) {
		t.Errorf("listedeki hedef: %v", got)
	}
}
