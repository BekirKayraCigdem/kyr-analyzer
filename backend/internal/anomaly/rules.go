package anomaly

import (
	"errors"
	"net/netip"
	"regexp"
	"slices"
	"strings"

	"kyr-analyzer/backend/internal/store"
)

// Güvenlik listesi kayıt türleri.
const (
	Watch     = "watch"
	Exception = "exception"
	NoSuggest = "no_suggest" // bu adres için istisna önerilmez; bulgular sürer
)

// Listedeki kayıt sınırları (sorgu büyüklüğünü ve tarama süresini korur).
const (
	MaxRules   = 1000
	maxNets    = 100
	maxDomains = 200
)

// Kinds bilinen bulgu türleridir.
var Kinds = func() map[string]bool {
	m := map[string]bool{}
	for _, d := range detectors {
		for _, k := range d.kinds {
			m[k] = true
		}
	}
	return m
}()

var domainRE = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9])?\.)+[a-z0-9-]{2,63}$`)

func parseNet(v string) (netip.Prefix, bool) {
	if a, err := netip.ParseAddr(v); err == nil && a.Zone() == "" {
		a = a.Unmap()
		return netip.PrefixFrom(a, a.BitLen()), true
	}
	p, err := netip.ParsePrefix(v)
	if err != nil || p.Addr().Is4In6() {
		return netip.Prefix{}, false
	}
	return p.Masked(), true
}

// NormalizeWatch izleme listesi değerini doğrular ve tek biçime getirir: IP, ağ (CIDR) ya da alan adı.
func NormalizeWatch(v string) (string, error) {
	v = strings.ToLower(strings.TrimSpace(v))
	if p, ok := parseNet(v); ok {
		if p.IsSingleIP() {
			return p.Addr().String(), nil
		}
		if p.Addr().Is4() && p.Bits() < 8 || p.Addr().Is6() && p.Bits() < 16 {
			return "", errors.New("network is too large")
		}
		return p.String(), nil
	}
	v = strings.TrimSuffix(strings.TrimPrefix(v, "*."), ".")
	if len(v) > 253 || !domainRE.MatchString(v) {
		return "", errors.New("value must be an IP address, network (CIDR) or domain name")
	}
	return v, nil
}

// CheckLimits listenin sınırları aşmadığını denetler.
func CheckLimits(items []store.SecurityItem) error {
	nets, domains := 0, 0
	for _, i := range items {
		if i.Type != Watch {
			continue
		}
		if p, ok := parseNet(i.Value); !ok {
			domains++
		} else if !p.IsSingleIP() {
			nets++
		}
	}
	if len(items) > MaxRules || nets > maxNets || domains > maxDomains {
		return errors.New("list is full: at most 1000 entries, 100 networks and 200 domains")
	}
	return nil
}

type watchlist struct {
	nets    []netip.Prefix
	domains []string
}

func watchOf(items []store.SecurityItem) (w watchlist) {
	for _, i := range items {
		if i.Type != Watch {
			continue
		}
		if p, ok := parseNet(i.Value); ok {
			w.nets = append(w.nets, p)
		} else {
			w.domains = append(w.domains, i.Value)
		}
	}
	return w
}

// excepted bulgunun bir istisnaya uyup uymadığını söyler.
func excepted(items []store.SecurityItem, kind, devid, entity string) bool {
	host := entity
	if kind == NewExposure { // sunucunun adresi yazılmış istisna bütün portlarını kapsar
		host = HostPart(entity)
	}
	for _, i := range items {
		if i.Type != Exception || i.Kind != "" && i.Kind != kind || i.Devid != "" && i.Devid != devid {
			continue
		}
		if i.Value == "" || strings.EqualFold(i.Value, entity) || strings.EqualFold(i.Value, host) {
			return true
		}
		if p, ok := parseNet(i.Value); ok {
			if a, err := netip.ParseAddr(host); err == nil && p.Contains(a.Unmap()) {
				return true
			}
		}
	}
	return false
}

// exceptedValue adı ya da adresi açıkça yazılmış istisnaları arar; değersiz (türün tamamı) istisnalar
// bulgu düzeyinde uygulanır.
func exceptedValue(items []store.SecurityItem, kind, devid, value string) bool {
	return excepted(slices.DeleteFunc(slices.Clone(items), func(i store.SecurityItem) bool { return i.Value == "" }), kind, devid, value)
}
