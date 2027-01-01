// Package incident ilişkili anomalileri tek olayda toplar ve olayın yaşam döngüsünü yönetir.
package incident

import (
	"encoding/json"
	"net/netip"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

const (
	ipGap   = 72 * time.Hour // aynı adresin bulguları arasında en çok bu kadar ara
	userGap = 24 * time.Hour // kullanıcı adı daha zayıf bir bağdır
	maxKeys = 40             // bir olayda izlenen en çok adres ve kullanıcı
	maxIDs  = 200            // bir olaydaki en çok anomali
	userKey = "user:"
)

// Olay türleri.
const (
	Infection = "infection"
	Exfil     = "exfil"
	Spread    = "spread"
	Admin     = "admin"
	Attack    = "attack"
	Recon     = "recon"
)

// stageOf anomalinin saldırının hangi aşamasını anlattığıdır; boş: aşama değil.
var stageOf = map[string]string{
	anomaly.PortScan: Recon, anomaly.HostSweep: Recon,
	anomaly.ThreatPassed: Attack, anomaly.BruteForce: Attack, anomaly.ServiceBrute: Attack, anomaly.PasswordSpray: Attack, anomaly.IntelInbound: Attack, anomaly.WatchlistHit: Attack,
	anomaly.ImpossibleTravel: Attack, anomaly.LoginCountry: Attack,
	anomaly.NewAdminSource: Admin, anomaly.ConfigChange: Admin,
	anomaly.Lateral: Spread, anomaly.Outbreak: Infection, anomaly.UploadSpike: Exfil, anomaly.SlowUpload: Exfil, anomaly.NewUploadDest: Exfil,
	anomaly.Compromised: Infection, anomaly.Beacon: Infection, anomaly.DNSTunnel: Infection, anomaly.IntelContact: Infection,
}

// Type olayın türünü en ağır aşamasından verir.
func Type(kinds []string) string {
	for _, s := range []string{Infection, Exfil, Spread, Admin, Attack} {
		if slices.ContainsFunc(kinds, func(k string) bool { return stageOf[k] == s }) {
			return s
		}
	}
	return Recon
}

func stages(kinds []string) int {
	seen := map[string]bool{}
	for _, k := range kinds {
		if s := stageOf[k]; s != "" {
			seen[s] = true
		}
	}
	return len(seen)
}

var sevRank = map[string]int{anomaly.Low: 1, anomaly.Medium: 2, anomaly.High: 3, anomaly.Critical: 4}
var sevName = []string{"", anomaly.Low, anomaly.Medium, anomaly.High, anomaly.Critical}

func cleanIP(s string) string {
	a, err := netip.ParseAddr(s)
	if err != nil || a.IsUnspecified() || a.IsLoopback() || a.IsMulticast() {
		return ""
	}
	return a.Unmap().String()
}

func isPrivate(ip string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && a.IsPrivate()
}

// keys anomalinin olay bağlarıdır. actors işi yapan taraf, victims ise başarılı bir saldırının
// hedefidir: sonradan kendisi olağan dışı davranırsa aynı olaya bağlanır. Yalnız hedef alınan
// adresler bağ sayılmaz; yoksa aynı sunucuya saldıran herkes tek olayda birleşirdi.
func keys(a store.Anomaly) (actors, victims []string) {
	d := map[string]any{}
	_ = json.Unmarshal([]byte(a.Details), &d)
	str := func(k string) string { s, _ := d[k].(string); return s }
	add := func(to *[]string, v string) {
		if v != "" && !slices.Contains(*to, v) {
			*to = append(*to, v)
		}
	}
	users := func(to *[]string, list string) {
		for _, u := range strings.Split(list, ",") {
			if u = strings.ToLower(strings.TrimSpace(u)); u != "" {
				add(to, userKey+u)
			}
		}
	}
	switch a.Kind {
	case anomaly.Outbreak:
		for _, ip := range strings.Split(str("ips"), ", ") {
			add(&actors, cleanIP(ip))
		}
	case anomaly.PortScan, anomaly.HostSweep, anomaly.ServiceBrute, anomaly.UploadSpike, anomaly.SlowUpload, anomaly.NewUploadDest, anomaly.Lateral, anomaly.Compromised, anomaly.DNSTunnel:
		add(&actors, cleanIP(a.Entity))
	case anomaly.Beacon:
		add(&actors, cleanIP(a.Entity))
		add(&actors, cleanIP(str("target")))
	case anomaly.IntelContact:
		add(&actors, cleanIP(a.Entity))
		add(&actors, cleanIP(str("peer")))
	case anomaly.IntelInbound:
		add(&actors, cleanIP(str("peer")))
	case anomaly.WatchlistHit:
		add(&actors, cleanIP(a.Entity))
		if str("direction") == "out" {
			add(&actors, cleanIP(str("peer")))
		}
	case anomaly.ThreatPassed:
		add(&actors, cleanIP(str("source")))
		if ip := cleanIP(str("target")); isPrivate(ip) {
			add(&victims, ip)
		}
	case anomaly.BruteForce:
		add(&actors, cleanIP(a.Entity))
		if ok, _ := d["success"].(bool); ok {
			users(&victims, str("users"))
		}
	case anomaly.PasswordSpray: // yalnız başarılı giriş bağ kurar; saldırının kendisi adres adres izlenmez
		add(&actors, cleanIP(str("peer")))
		users(&victims, str("entered"))
	case anomaly.NewExposure:
		if ip := cleanIP(anomaly.HostPart(a.Entity)); isPrivate(ip) {
			add(&victims, ip) // yeni açılan sunucu sonradan olağan dışı davranırsa aynı olaya girer
		}
	case anomaly.ImpossibleTravel, anomaly.LoginCountry, anomaly.OddHour:
		users(&actors, a.Entity)
		if ip := cleanIP(str("peer")); ip != "" && !isPrivate(ip) {
			add(&actors, ip)
		}
	case anomaly.NewAdminSource:
		add(&actors, cleanIP(a.Entity))
		users(&actors, str("extra"))
	case anomaly.ConfigChange:
		users(&actors, str("users"))
	}
	return actors, victims
}

// Addresses bulguyla ilgili adreslerdir: işi yapanlar ve başarılı saldırının hedefleri.
func Addresses(a store.Anomaly) []string {
	actors, victims := keys(a)
	var out []string
	for _, k := range slices.Concat(actors, victims) {
		if !strings.HasPrefix(k, userKey) && !slices.Contains(out, k) {
			out = append(out, k)
		}
	}
	return out
}

// near iki aralığın arasındaki boşluk gap'i aşmıyorsa doğrudur.
func near(aFrom, aTo, bFrom, bTo time.Time, gap time.Duration) bool {
	return aFrom.Sub(bTo) <= gap && bFrom.Sub(aTo) <= gap
}

// linked anomalinin olaya ait olup olmadığını söyler.
func linked(x *store.Incident, a store.Anomaly, actors, victims []string) bool {
	shared := func(k string) bool {
		gap := ipGap
		if strings.HasPrefix(k, userKey) {
			gap = userGap
		}
		return near(x.FirstSeen, x.LastSeen, a.FirstSeen, a.LastSeen, gap)
	}
	for _, k := range actors {
		if (slices.Contains(x.Actors, k) || slices.Contains(x.Victims, k)) && shared(k) {
			return true
		}
	}
	// Saldırının hedefi olayda zaten etkinse saldırı onun nedeni olabilir. Nedeni bilinen (etkilenenlerde
	// yazan) cihaza yapılan başka saldırılar ise ayrı olaydır.
	for _, k := range victims {
		if slices.Contains(x.Actors, k) && !slices.Contains(x.Victims, k) && !a.FirstSeen.After(x.FirstSeen) && shared(k) {
			return true
		}
	}
	return false
}

func union(to []string, limit int, v ...string) []string {
	for _, s := range v {
		if s != "" && !slices.Contains(to, s) && len(to) < limit {
			to = append(to, s)
		}
	}
	return to
}

// absorb anomaliyi olaya katar.
func absorb(x *store.Incident, a store.Anomaly, actors, victims []string) {
	x.Anomalies = union(x.Anomalies, maxIDs, a.ID)
	x.Kinds = union(x.Kinds, 64, a.Kind)
	x.Devids = union(x.Devids, 64, a.Devid)
	x.Actors = union(x.Actors, maxKeys, actors...)
	x.Victims = union(x.Victims, maxKeys, victims...)
	if x.FirstSeen.IsZero() || a.FirstSeen.Before(x.FirstSeen) {
		x.FirstSeen = a.FirstSeen
	}
	if a.LastSeen.After(x.LastSeen) {
		x.LastSeen = a.LastSeen
	}
}

// severity olayın önemidir: en ağır bulgu; saldırı üç ya da daha çok aşamaya yayıldıysa bir derece
// yükselir. Yanlış alarmlar sayılmaz. Bütün bulgular yanlış alarmsa boş döner.
func severity(list []store.Anomaly) string {
	top := 0
	var kinds []string
	for _, a := range list {
		if a.Status == anomaly.Dismissed {
			continue
		}
		top = max(top, sevRank[a.Severity])
		kinds = append(kinds, a.Kind)
	}
	if top == 0 {
		return ""
	}
	if stages(kinds) >= 3 {
		top++
	}
	return sevName[min(top, 4)]
}

// worthy bulguların olay açmaya değip değmediğini söyler: tek başına kritik bir bulgu ya da en az biri
// orta önemde iki farklı tür.
func worthy(list []store.Anomaly) bool {
	kinds := map[string]bool{}
	top := 0
	for _, a := range list {
		kinds[a.Kind] = true
		top = max(top, sevRank[a.Severity])
	}
	return top == 4 || top >= 2 && len(kinds) >= 2
}

// subject olayın konusudur: en ağır bulgunun yerel adresi, yoksa ilk adresi ya da kullanıcısı.
func subject(list []store.Anomaly) string {
	best, rank := "", 0
	for _, a := range list {
		actors, _ := keys(a)
		if len(actors) == 0 {
			continue
		}
		s, r := actors[0], 2*sevRank[a.Severity]
		if isPrivate(s) {
			r++
		}
		if r > rank {
			best, rank = s, r
		}
	}
	return best
}
