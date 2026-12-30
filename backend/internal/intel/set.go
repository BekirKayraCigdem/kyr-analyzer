// Package intel açık tehdit listelerini indirir, saklar ve adreslerin bu listelerde olup olmadığını söyler.
// Eşleştirme burada, bellekte yapılır: kurumun adresleri hiçbir dış servise gönderilmez.
package intel

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"maps"
	"net/netip"
	"regexp"
	"slices"
	"strings"
)

// Liste türleri; bulgunun önemi buna göre belirlenir.
const (
	Botnet   = "botnet"   // zararlı yazılım komuta sunucuları
	Criminal = "criminal" // suç amaçlı kiralanan ya da çalınan ağlar
	Attacker = "attacker" // saldırı ve tarama yapan adresler
	Tor      = "tor"      // Tor çıkış noktaları
	Custom   = "custom"   // yöneticinin eklediği liste
)

// rank bir adres birden çok listedeyse hangi türün öne çıkacağını belirler.
var rank = map[string]int{Tor: 1, Attacker: 2, Custom: 3, Criminal: 4, Botnet: 5}

const maxEntries = 500_000

var errNoEntries = errors.New("list has no valid entries")

// Entries bir listenin çözülmüş içeriğidir.
type Entries struct {
	Nets    []netip.Prefix
	Domains []string
}

// Len toplam kayıt sayısıdır.
func (e Entries) Len() int { return len(e.Nets) + len(e.Domains) }

var domainRE = regexp.MustCompile(`^([a-z0-9_]([a-z0-9_-]{0,61}[a-z0-9])?\.)+[a-z][a-z0-9-]{1,62}$`)

// ownNets listede bulunsa da eşleşmemesi gereken, internette yönlendirilmeyen ağlardır.
var ownNets = func() (out []netip.Prefix) {
	for _, s := range []string{"0.0.0.0/8", "10.0.0.0/8", "100.64.0.0/10", "127.0.0.0/8", "169.254.0.0/16", "172.16.0.0/12", "192.168.0.0/16", "224.0.0.0/3", "::/8", "fc00::/7", "fe80::/10", "ff00::/8"} {
		out = append(out, netip.MustParsePrefix(s))
	}
	return out
}()

func parseNet(v string) (netip.Prefix, bool) {
	var p netip.Prefix
	if a, err := netip.ParseAddr(v); err == nil && a.Zone() == "" {
		a = a.Unmap()
		p = netip.PrefixFrom(a, a.BitLen())
	} else if ap, err := netip.ParseAddrPort(v); err == nil && ap.Addr().Zone() == "" {
		a := ap.Addr().Unmap()
		p = netip.PrefixFrom(a, a.BitLen())
	} else if p, err = netip.ParsePrefix(v); err != nil || p.Addr().Is4In6() {
		return netip.Prefix{}, false
	}
	return p.Masked(), true
}

// usable çok geniş ya da yerel ağları eler: tek bozuk satır bütün trafiği işaretlememeli.
func usable(p netip.Prefix) bool {
	if p.Addr().Is4() && p.Bits() < 8 || p.Addr().Is6() && p.Bits() < 19 {
		return false
	}
	return !slices.ContainsFunc(ownNets, p.Overlaps)
}

// Parse düz metin (satır başına IP, ağ, IP:port ya da alan adı), hosts dosyası ve satır başına
// {"cidr": ...} biçimlerini çözer. Çoğu satırı anlaşılmayan içerik (ör. hata sayfası) reddedilir.
func Parse(body []byte) (Entries, error) {
	var e Entries
	nets, domains := map[netip.Prefix]bool{}, map[string]bool{}
	bad, lines := 0, 0
	sc := bufio.NewScanner(bytes.NewReader(body))
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		line := strings.TrimSpace(strings.TrimPrefix(sc.Text(), "\ufeff"))
		if line == "" {
			continue
		}
		lines++
		if strings.HasPrefix(line, "{") {
			var j struct{ Cidr, Type string }
			if json.Unmarshal([]byte(line), &j) != nil {
				bad++
				continue
			}
			if j.Type == "metadata" {
				continue
			}
			line = j.Cidr
		}
		if i := strings.IndexAny(line, "#;"); i >= 0 {
			if line = strings.TrimSpace(line[:i]); line == "" {
				continue
			}
		}
		if strings.HasPrefix(line, "//") {
			continue
		}
		f := strings.Fields(line)
		if len(f) == 0 {
			bad++
			continue
		}
		v := strings.ToLower(f[0])
		if len(f) > 1 && (v == "127.0.0.1" || v == "0.0.0.0" || v == "::1") {
			v = strings.ToLower(f[1]) // hosts dosyası
		}
		if p, ok := parseNet(v); ok {
			if usable(p) {
				nets[p] = true
			}
		} else if v = strings.TrimSuffix(strings.TrimPrefix(v, "*."), "."); len(v) <= 253 && domainRE.MatchString(v) {
			domains[v] = true
		} else {
			bad++
		}
		if len(nets)+len(domains) > maxEntries {
			return e, errors.New("list is too large")
		}
	}
	if err := sc.Err(); err != nil {
		return e, errors.New("list has a line that is too long")
	}
	if lines == 0 || bad > len(nets)+len(domains) {
		return e, errNoEntries
	}
	for p := range nets {
		e.Nets = append(e.Nets, p)
	}
	for d := range domains {
		e.Domains = append(e.Domains, d)
	}
	return e, nil
}

// Match bir adresin bulunduğu listelerdir; Kind en ağır türdür.
type Match struct {
	Lists []string
	Kind  string
}

type source struct{ name, kind string }

// Set eşleştirme için hazırlanmış, değişmeyen liste kümesidir. Nil küme boştur.
type Set struct {
	src     []source
	nets    map[netip.Prefix][]uint8
	bits4   []int // kullanılan ön ek uzunlukları
	bits6   []int
	domains map[string][]uint8
}

func (s *Set) add(name, kind string, e Entries) {
	i := uint8(len(s.src))
	s.src = append(s.src, source{name, kind})
	for _, p := range e.Nets {
		s.nets[p] = append(s.nets[p], i)
		b := &s.bits4
		if p.Addr().Is6() {
			b = &s.bits6
		}
		if !slices.Contains(*b, p.Bits()) {
			*b = append(*b, p.Bits())
		}
	}
	for _, d := range e.Domains {
		s.domains[d] = append(s.domains[d], i)
	}
}

func newSet() *Set {
	return &Set{nets: map[netip.Prefix][]uint8{}, domains: map[string][]uint8{}}
}

// Source kümeye katılan tek listedir.
type Source struct {
	Name, Kind string
	Entries    Entries
}

// NewSet verilen listelerden küme kurar.
func NewSet(list ...Source) *Set {
	s := newSet()
	for _, l := range list {
		s.add(l.Name, l.Kind, l.Entries)
	}
	return s
}

// Empty kümede hiç kayıt olmadığını söyler.
func (s *Set) Empty() bool { return s == nil || len(s.nets)+len(s.domains) == 0 }

// Nets kümedeki bütün ağlardır (tek adresler /32 ya da /128).
func (s *Set) Nets() []netip.Prefix {
	if s == nil {
		return nil
	}
	return slices.Collect(maps.Keys(s.nets))
}

// HasDomains kümede alan adı olup olmadığını söyler.
func (s *Set) HasDomains() bool { return s != nil && len(s.domains) > 0 }

func (s *Set) match(ids []uint8) (m Match, ok bool) {
	for _, i := range ids {
		x := s.src[i]
		if !slices.Contains(m.Lists, x.name) {
			m.Lists = append(m.Lists, x.name)
		}
		if rank[x.kind] > rank[m.Kind] {
			m.Kind = x.kind
		}
	}
	return m, len(ids) > 0
}

// IP adresin bulunduğu listeleri verir.
func (s *Set) IP(a netip.Addr) (Match, bool) {
	if s == nil || !a.IsValid() {
		return Match{}, false
	}
	a = a.Unmap()
	bits := s.bits4
	if a.Is6() {
		bits = s.bits6
	}
	var ids []uint8
	for _, b := range bits {
		if p, err := a.Prefix(b); err == nil {
			ids = append(ids, s.nets[p]...)
		}
	}
	return s.match(ids)
}

// Host alan adının (ya da üst alanlarından birinin) bulunduğu listeleri verir.
func (s *Set) Host(h string) (Match, bool) {
	if !s.HasDomains() {
		return Match{}, false
	}
	h = strings.TrimSuffix(strings.ToLower(h), ".")
	var ids []uint8
	for h != "" {
		ids = append(ids, s.domains[h]...)
		_, rest, ok := strings.Cut(h, ".")
		if !ok {
			break
		}
		h = rest
	}
	return s.match(ids)
}
