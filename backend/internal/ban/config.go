// Package ban anomali üreten adresleri süreli olarak engel listesine alır. Liste, FortiGate'in
// "External Feed" bağlayıcısının okuduğu düz metin olarak sunulur; uygulama güvenlik duvarına bağlanmaz.
package ban

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/netip"
	"slices"
	"strings"

	"kyr-analyzer/backend/internal/anomaly"
)

// Kapsamlar: dış (public) ve yerel ağ (local) adresleri ayrı listelerde tutulur.
const (
	Public = "public"
	Local  = "local"
)

// Scope bir kapsamın otomatik ban kuralıdır.
type Scope struct {
	Enabled     bool     `json:"enabled"`
	MinSeverity string   `json:"min_severity"`
	Kinds       []string `json:"kinds"`
}

// Config engelleme ayarlarıdır. Steps, yinelenen ihlalde sırayla uygulanan saat cinsinden sürelerdir;
// 0 kalıcıdır.
type Config struct {
	Public       Scope    `json:"public"`
	Local        Scope    `json:"local"`
	Steps        []int    `json:"steps"`
	Allow        []string `json:"allow"`
	IncludeWatch bool     `json:"include_watch"`
	Incidents    bool     `json:"incidents"` // yüksek ve kritik olayların dış saldırganları engellenir, iç cihazları yöneticiye sorulur
	Attacks      bool     `json:"attacks"`   // ağır saldırıyı yineleyen dış adresler engellenir
	Networks     bool     `json:"networks"`  // aynı /24 ağından birkaç saldırgan çıkınca ağ engellenir
	Intel        bool     `json:"intel"`     // tehdit listesindeki adres tek saldırıda ya da birkaç hatalı girişte engellenir
	FeedHash     string   `json:"feed_hash"`
	Rules        int      `json:"rules"` // kural kümesinin sürümü; bkz. UnmarshalJSON
}

const rulesNow = 2

// UnmarshalJSON eski ayar dosyasına sonradan eklenen saldırı türlerini bir kez katar; yönetici sonra kapatırsa kapalı kalır.
func (c *Config) UnmarshalJSON(b []byte) error {
	type plain Config
	p := plain(*c)
	p.Rules = 0
	if err := json.Unmarshal(b, &p); err != nil {
		return err
	}
	*c = Config(p)
	if c.Rules < rulesNow {
		for _, k := range []string{anomaly.PasswordSpray, anomaly.ServiceBrute} {
			if c.Public.Enabled && !slices.Contains(c.Public.Kinds, k) {
				c.Public.Kinds = append(c.Public.Kinds, k)
			}
		}
		c.Rules = rulesNow
	}
	return nil
}

// Kinds kapsama göre bir adrese bağlanabilen bulgu türleridir.
var Kinds = map[string][]string{
	Public: {anomaly.BruteForce, anomaly.PasswordSpray, anomaly.ServiceBrute, anomaly.PortScan, anomaly.HostSweep, anomaly.ThreatPassed, anomaly.WatchlistHit, anomaly.Beacon},
	Local:  {anomaly.Compromised, anomaly.Lateral, anomaly.DNSTunnel, anomaly.Beacon, anomaly.BruteForce, anomaly.PortScan, anomaly.HostSweep, anomaly.UploadSpike, anomaly.SlowUpload, anomaly.NewUploadDest, anomaly.WatchlistHit, anomaly.IntelContact},
}

// Anomali dışındaki engel nedenleri.
const (
	ByIncident = "incident"
	ByAttacks  = "attacks"
	ByNetwork  = "network"
	ByIntel    = "intel"
)

const (
	maxHours   = 24 * 365
	maxAllow   = 200
	maxActive  = 50_000 // FortiGate listesi 131.072 girdiyle sınırlıdır
	maxPerRun  = 200
	maxPerPost = 200
)

// Defaults varsayılan ayarlardır. Yerel cihazlar kendiliğinden engellenmez: yanlış karar bir kullanıcının
// işini durdurur, önce yöneticinin açması gerekir.
func Defaults() Config {
	return Config{
		Public: Scope{Enabled: true, MinSeverity: anomaly.Medium, Kinds: slices.Clone(Kinds[Public])},
		Local:  Scope{MinSeverity: anomaly.High, Kinds: slices.Clone(Kinds[Local])},
		Steps:  []int{1, 24, 168, 0},
		Allow:  []string{},

		Incidents: true,
		Attacks:   true,
		Networks:  true,
		Intel:     true,
		Rules:     rulesNow,
	}
}

var severities = []string{anomaly.Low, anomaly.Medium, anomaly.High, anomaly.Critical}

func rank(sev string) int { return slices.Index(severities, sev) }

// Normalize ayarı doğrular ve listeyi tek biçime getirir.
func (c *Config) Normalize() error {
	for name, s := range map[string]*Scope{Public: &c.Public, Local: &c.Local} {
		if rank(s.MinSeverity) < 0 {
			return errors.New("unknown severity")
		}
		for _, k := range s.Kinds {
			if !slices.Contains(Kinds[name], k) {
				return errors.New("unknown anomaly kind")
			}
		}
		if s.Kinds == nil {
			s.Kinds = []string{}
		}
	}
	if len(c.Steps) == 0 || len(c.Steps) > 6 {
		return errors.New("ban steps must have 1-6 entries")
	}
	for i, h := range c.Steps {
		if h < 0 || h > maxHours || h == 0 && i != len(c.Steps)-1 {
			return errors.New("ban steps must be 1-8760 hours; only the last one can be permanent")
		}
	}
	if len(c.Allow) > maxAllow {
		return fmt.Errorf("never-ban list can have at most %d entries", maxAllow)
	}
	out := []string{}
	for _, v := range c.Allow {
		p, err := ParseNet(v)
		if err != nil {
			return err
		}
		if s := text(p); !slices.Contains(out, s) {
			out = append(out, s)
		}
	}
	c.Allow, c.Rules = out, rulesNow
	return nil
}

// ParseNet IP ya da ağ (CIDR) değerini çözer.
func ParseNet(v string) (netip.Prefix, error) {
	v = strings.TrimSpace(v)
	if a, err := netip.ParseAddr(v); err == nil && a.Zone() == "" {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), nil
	}
	p, err := netip.ParsePrefix(v)
	if err != nil || p.Addr().Is4In6() {
		return netip.Prefix{}, Invalid("value must be an IP address or network (CIDR)")
	}
	return p.Masked(), nil
}

func text(p netip.Prefix) string {
	if p.IsSingleIP() {
		return p.Addr().String()
	}
	return p.String()
}

// scopeOf adresin kapsamıdır; engellenemeyecek (geri döngü, çoklu yayın…) adreslerde boştur.
func scopeOf(a netip.Addr) string {
	switch {
	case a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() || a.IsLinkLocalUnicast() || a == netip.AddrFrom4([4]byte{255, 255, 255, 255}):
		return ""
	case a.IsPrivate():
		return Local
	}
	return Public
}
