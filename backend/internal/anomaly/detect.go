// Package anomaly logları izleyip olağan dışı durumları bulur, kaydeder ve yaşam döngüsünü yönetir.
// Taban çizgisi medyan/MAD ile kurulur: tek tük uç değerlerden etkilenmez ve az veride de çalışır.
package anomaly

import (
	"context"
	"encoding/json"
	"math"
	"net/netip"
	"sort"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

// Bulgu türleri.
const (
	LogSpike       = "log_spike"
	LogDrop        = "log_drop"
	DenySpike      = "deny_spike"
	ThreatSpike    = "threat_spike"
	UploadSpike    = "upload_spike"
	PortScan       = "port_scan"
	HostSweep      = "host_sweep"
	BruteForce     = "brute_force"
	NewAdminSource = "new_admin_source"
	NewCountry     = "new_country"
	NewThreat      = "new_threat"
	ResourceHigh   = "resource_high"
)

// Önem dereceleri.
const (
	Low      = "low"
	Medium   = "medium"
	High     = "high"
	Critical = "critical"
)

var sevRank = map[string]int{Low: 1, Medium: 2, High: 3, Critical: 4}

const (
	window       = time.Hour
	seasonalBase = 14 * 24 * time.Hour
	recentBase   = 7 * 24 * time.Hour
	firstSeen    = 30 * 24 * time.Hour
	minSeasonal  = 12 // aynı saat (±1) için en az örnek
	minRecent    = 24 // yedek taban için en az saat
	newMinAge    = 72 * time.Hour
)

// Source dedektörlerin okuduğu veridir; *store.Reader uygular.
type Source interface {
	DeviceHours(ctx context.Context, from, to time.Time) ([]store.DeviceHour, error)
	DeviceWindow(ctx context.Context, from, to time.Time) ([]store.DeviceHour, error)
	Uploads(ctx context.Context, baseFrom, from, to time.Time, minBytes uint64) ([]store.Upload, error)
	PortScans(ctx context.Context, from, to time.Time, min int) ([]store.Scan, error)
	HostSweeps(ctx context.Context, from, to time.Time, min int) ([]store.Scan, error)
	LoginFails(ctx context.Context, from, to time.Time, min int) ([]store.LoginFail, error)
	NewAdminSources(ctx context.Context, baseFrom, from, to time.Time) ([]store.Fresh, error)
	NewCountries(ctx context.Context, baseFrom, from, to time.Time) ([]store.Fresh, error)
	LoginSources(ctx context.Context, ips []string, from, to time.Time) (map[string]bool, error)
	Outbreaks(ctx context.Context, from, to time.Time, min int) ([]store.Signal, error)
	ServiceGuesses(ctx context.Context, from, to time.Time, min int) ([]store.ServiceGuess, error)
	LoginTries(ctx context.Context, from, to time.Time) ([]store.LoginTry, error)
	LoginTrail(ctx context.Context, from, to time.Time) ([]store.Login, error)
	LoginHabits(ctx context.Context, users []string, from, to time.Time, tz string) (map[string]store.LoginHabit, error)
	NewUploads(ctx context.Context, baseFrom, from, to time.Time, minBytes uint64) ([]store.NewUpload, error)
	SlowUploads(ctx context.Context, day time.Time, minBytes uint64) ([]store.SlowUpload, error)
	NewExposed(ctx context.Context, baseFrom, from, to time.Time) ([]store.Fresh, error)
	NewThreats(ctx context.Context, baseFrom, from, to time.Time) ([]store.Fresh, error)
	Resources(ctx context.Context, from, to time.Time) ([]store.Resource, error)
	Compromised(ctx context.Context, from, to time.Time) ([]store.Signal, error)
	UnblockedThreats(ctx context.Context, from, to time.Time) ([]store.Signal, error)
	LateralMoves(ctx context.Context, from, to time.Time, min int) ([]store.Signal, error)
	DNSTunnels(ctx context.Context, from, to time.Time, min int) ([]store.Signal, error)
	ConfigChanges(ctx context.Context, from, to time.Time) ([]store.Signal, error)
	Beacons(ctx context.Context, from, to, knownBefore time.Time) ([]store.Signal, error)
	WatchHits(ctx context.Context, from, to time.Time, nets []netip.Prefix, domains []string) ([]store.Signal, error)
	IntelContacts(ctx context.Context, f query.Filter, nets []netip.Prefix, host func(string) bool, inbound bool) ([]store.IntelContact, error)
	Anomalies(ctx context.Context, from, to time.Time, devids []string, limit int) ([]store.Anomaly, error)
	HostTraits(ctx context.Context, ips []string, now time.Time) (map[string]store.HostTraits, error)
}

var _ Source = (*store.Reader)(nil)

// Finding tek bir dedektör bulgusudur.
type Finding struct {
	Kind, Devid, Entity, Severity string
	Score, Observed, Expected     float64
	Details                       map[string]any
}

func (f Finding) key() string { return f.Kind + "|" + f.Devid + "|" + f.Entity }

func (f Finding) detailsJSON() string {
	if f.Details == nil {
		return "{}"
	}
	b, err := json.Marshal(f.Details)
	if err != nil {
		return "{}"
	}
	return string(b)
}

// Limits duyarlılığa göre eşikler ve taramada kullanılan listelerdir.
type Limits struct {
	tz               string // giriş saatlerinin yorumlandığı dilim
	watch            watchlist
	intel            *intel.Set
	banned           func(ip string) bool                 // adres engel listesinde mi; boşsa bilinmiyor
	skip             func(kind, devid, value string) bool // listedeki değer için istisna var mı
	Z, Ratio, DropTo float64
	UploadMin        uint64
	Scan, Logins     int
	Spray            int // parola saldırısı için en az adres; deneme sınırı bunun 3 katıdır
	Resource         float64
}

// LimitsFor duyarlılık adından eşikleri verir (bilinmeyen değer: medium).
func LimitsFor(sensitivity string) Limits {
	switch sensitivity {
	case "low":
		return Limits{Z: 8, Ratio: 4, DropTo: 0.1, UploadMin: 500 << 20, Scan: 100, Logins: 20, Spray: 20, Resource: 95}
	case "high":
		return Limits{Z: 3.5, Ratio: 1.8, DropTo: 0.35, UploadMin: 25 << 20, Scan: 20, Logins: 5, Spray: 5, Resource: 75}
	}
	return Limits{Z: 5, Ratio: 2.5, DropTo: 0.2, UploadMin: 100 << 20, Scan: 40, Logins: 8, Spray: 8, Resource: 85}
}

func median(v []float64) float64 {
	if len(v) == 0 {
		return 0
	}
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	m := len(s) / 2
	if len(s)%2 == 1 {
		return s[m]
	}
	return (s[m-1] + s[m]) / 2
}

// baseline medyanı ve dayanıklı yayılımı (1,4826·MAD) verir. Yayılıma medyanın %10'u ve
// Poisson gürültüsü (√medyan) kadar taban konur: çok düzenli seriler en ufak oynamada alarm vermez.
func baseline(v []float64) (med, spread float64) {
	med = median(v)
	dev := make([]float64, len(v))
	for i, x := range v {
		dev[i] = math.Abs(x - med)
	}
	return med, max(1.4826*median(dev), 0.1*med, math.Sqrt(med), 1)
}

// severityOf z ve oranın eşiklerini ne kadar aştığına göre önem verir.
func severityOf(z, ratio float64, l Limits) string {
	switch {
	case z >= 6*l.Z && ratio >= 4*l.Ratio:
		return Critical
	case z >= 2*l.Z && ratio >= 2*l.Ratio:
		return High
	}
	return Medium
}

func round2(x float64) float64 { return math.Round(x*100) / 100 }

// samples cihazın pencereden önceki tam saatlerinden taban örneklerini seçer. Cihazın ilk görüldüğü
// saatten sonraki boş saatler 0 sayılır.
func samples(hours map[time.Time]store.DeviceHour, winStart time.Time, pick func(store.DeviceHour) uint64) []float64 {
	if len(hours) == 0 {
		return nil
	}
	first := winStart
	for h := range hours {
		if h.Before(first) {
			first = h
		}
	}
	var seasonal, recent []float64
	mid := winStart.Add(window / 2).Hour()
	// İlk saat eksik olabilir (kurulum anı), atlanır.
	for h := first.Add(time.Hour); !h.Add(time.Hour).After(winStart); h = h.Add(time.Hour) {
		x := float64(pick(hours[h]))
		if d := (h.Hour() - mid + 24) % 24; d <= 1 || d == 23 {
			seasonal = append(seasonal, x)
		}
		if !h.Before(winStart.Add(-recentBase)) {
			recent = append(recent, x)
		}
	}
	if len(seasonal) >= minSeasonal {
		return seasonal
	}
	if len(recent) >= minRecent {
		return recent
	}
	return nil
}

// quietLevel geçmişteki sakin günlerin (hafta sonu, tatil) düzeyidir: boş saatler dışındaki örneklerin
// alt onda biri. Boş saatler kesintidir, sakinlik sayılmaz.
func quietLevel(v []float64) float64 {
	var s []float64
	for _, x := range v {
		if x > 0 {
			s = append(s, x)
		}
	}
	if len(s) == 0 {
		return 0
	}
	sort.Float64s(s)
	return s[len(s)/10]
}

// busyLevel geçmişteki yoğun saatlerin düzeyidir (üst onda bir). Mesai başında ve sonunda her iş günü yinelenen
// yükseliş, hafta sonlarıyla birlikte alınan ortancaya göre artış görünür ama olağandır.
func busyLevel(v []float64) float64 {
	s := append([]float64(nil), v...)
	sort.Float64s(s)
	return s[len(s)-1-len(s)/10]
}

// busyMargin: artış, yoğun saatlerin düzeyini de bu kadar aşmalıdır.
const busyMargin = 1.5

// volumeTop hacmin tek başına ulaşabileceği en yüksek önemdir: sayı artışı saldırının kanıtı değil, belirtisidir.
var volumeTop = map[string]string{LogSpike: Medium, DenySpike: High, ThreatSpike: High}

// volume cihaz başına log, engelleme ve tehdit sayılarını taban çizgisiyle karşılaştırır.
func volume(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	start := now.Add(-window)
	hist, err := src.DeviceHours(ctx, start.Add(-seasonalBase).Truncate(time.Hour), start)
	if err != nil {
		return nil, err
	}
	cur, err := src.DeviceWindow(ctx, start, now)
	if err != nil {
		return nil, err
	}
	past := map[string]map[time.Time]store.DeviceHour{}
	for _, h := range hist {
		if past[h.Devid] == nil {
			past[h.Devid] = map[time.Time]store.DeviceHour{}
		}
		past[h.Devid][h.Hour] = h
	}
	now1 := map[string]store.DeviceHour{}
	for _, c := range cur {
		now1[c.Devid] = c
	}
	metrics := []struct {
		kind string
		min  float64
		pick func(store.DeviceHour) uint64
	}{
		{LogSpike, 200, func(d store.DeviceHour) uint64 { return d.Logs }},
		{DenySpike, 100, func(d store.DeviceHour) uint64 { return d.Blocked }},
		{ThreatSpike, 5, func(d store.DeviceHour) uint64 { return d.Threat }},
	}
	var out []Finding
	devs := make([]string, 0, len(past))
	for d := range past {
		devs = append(devs, d)
	}
	sort.Strings(devs)
	for _, dev := range devs {
		w := now1[dev]
		for _, m := range metrics {
			s := samples(past[dev], start, m.pick)
			if s == nil {
				continue
			}
			x := float64(m.pick(w))
			med, spread := baseline(s)
			z, ratio := (x-med)/spread, x/max(med, 1)
			if busy := busyLevel(s); x >= m.min && z >= l.Z && ratio >= l.Ratio && x >= busyMargin*busy {
				sev := severityOf(z, x/max(med, busy, 1), l)
				if top := volumeTop[m.kind]; sevRank[sev] > sevRank[top] {
					sev = top
				}
				out = append(out, Finding{Kind: m.kind, Devid: dev, Severity: sev, Score: round2(z), Observed: x, Expected: med,
					Details: map[string]any{"ratio": round2(ratio), "samples": len(s)}})
			}
			// Hacim sakin günlerin düzeyindeyse düşüş değil, hafta sonu ya da tatildir.
			if m.kind == LogSpike && med >= 50 && x <= med*l.DropTo && x < quietLevel(s)/2 {
				sev := Medium
				if x == 0 {
					sev = High
				}
				out = append(out, Finding{Kind: LogDrop, Devid: dev, Severity: sev, Score: round2(-z), Observed: x, Expected: med,
					Details: map[string]any{"ratio": round2(ratio), "samples": len(s)}})
			}
		}
	}
	// Engelleme artışı log artışının nedeniyse yalnız daha açıklayıcı olan (engelleme) kalır.
	deny := map[string]bool{}
	for _, f := range out {
		if f.Kind == DenySpike {
			deny[f.Devid] = true
		}
	}
	kept := out[:0]
	for _, f := range out {
		if f.Kind == LogSpike && deny[f.Devid] && float64(now1[f.Devid].Blocked) >= 0.7*f.Observed {
			continue
		}
		kept = append(kept, f)
	}
	return kept, nil
}

func isPrivate(ip string) bool {
	a, err := netip.ParseAddr(ip)
	return err == nil && (a.IsPrivate() || a.IsLinkLocalUnicast())
}

func uploads(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	start := now.Add(-window)
	list, err := src.Uploads(ctx, start.Add(-seasonalBase), start, now, l.UploadMin)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, u := range list {
		ratio := float64(u.Bytes) / float64(max(u.PastPeak, 1<<20))
		if !isPrivate(u.IP) || ratio < 3 {
			continue
		}
		sev := Medium
		if ratio >= 10 && u.Bytes >= 5*l.UploadMin {
			sev = High
		}
		// Ağın her gün veri gönderdiği kuruma (ör. bulut ofis) giden artış bilgi niteliğindedir.
		if u.Others >= uploadShared && u.Share >= 0.5 && !riskyChannel[u.Channel] {
			sev = Low
		}
		d := map[string]any{"ratio": round2(ratio)}
		if u.Dst != "" {
			d["peer"], d["org"], d["channel"], d["others"] = u.Dst, u.Org, u.Channel, u.Others
		}
		out = append(out, Finding{Kind: UploadSpike, Devid: u.Devid, Entity: u.IP, Severity: sev, Score: round2(ratio),
			Observed: float64(u.Bytes), Expected: float64(u.PastPeak), Details: d})
	}
	return out, nil
}

// scans tarama bulgularını kurar. İnternetten gelip hiçbir porttan yanıt alamayan tarama düşük önemdedir: her genel
// adres sürekli taranır. Engelli adresin durdurulan taraması hiç bildirilmez.
func scans(kind string, list []store.Scan, min int, l Limits) []Finding {
	// Aynı kaynağın birden çok hedefi tek bulguda toplanır (liste en yüksekten sıralı gelir).
	seen := map[string]int{}
	var out []Finding
	for _, s := range list {
		outside := !isPrivate(s.Src)
		if outside && s.Open == 0 && l.banned != nil && l.banned(s.Src) {
			continue
		}
		k := s.Devid + "|" + s.Src
		if i, ok := seen[k]; ok {
			out[i].Details["targets"] = out[i].Details["targets"].(int) + 1
			if s.Open > 0 {
				out[i].Details["open"] = s.Open + openOf(out[i])
				out[i].Severity = maxSeverity(out[i].Severity, Medium)
			}
			continue
		}
		sev := Medium
		switch {
		case outside && s.Open == 0:
			sev = Low
		case !outside && s.Distinct >= uint64(5*min):
			sev = High
		}
		d := map[string]any{"target": s.Target, "attempts": s.Attempts, "targets": 1}
		if s.Open > 0 {
			d["open"] = s.Open
		}
		seen[k] = len(out)
		out = append(out, Finding{Kind: kind, Devid: s.Devid, Entity: s.Src, Severity: sev, Score: float64(s.Distinct), Observed: float64(s.Distinct),
			Expected: float64(min), Details: d})
	}
	return out
}

func openOf(f Finding) uint64 { n, _ := f.Details["open"].(uint64); return n }

func maxSeverity(a, b string) string {
	if sevRank[b] > sevRank[a] {
		return b
	}
	return a
}

func logins(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	list, err := src.LoginFails(ctx, now.Add(-window), now, l.Logins)
	if err != nil {
		return nil, err
	}
	// Daha önce de giriş yapılmış adreste (şube, evden çalışan) hatadan sonraki giriş çoğu zaman parolasını
	// yanlış yazan çalışandır.
	var ok []string
	for _, f := range list {
		if _, err := netip.ParseAddr(f.Src); err == nil && f.SuccessfulAfter {
			ok = append(ok, f.Src)
		}
	}
	known, err := src.LoginSources(ctx, ok, now.Add(-firstSeen), now.Add(-24*time.Hour))
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, f := range list {
		sev := Medium
		switch {
		case f.SuccessfulAfter && known[f.Src]:
		case f.SuccessfulAfter:
			sev = Critical
		case f.Fails >= uint64(5*l.Logins):
			sev = High
		}
		out = append(out, Finding{Kind: BruteForce, Devid: f.Devid, Entity: f.Src, Severity: sev, Score: float64(f.Fails), Observed: float64(f.Fails),
			Expected: float64(l.Logins), Details: map[string]any{"users": strings.Join(f.Users, ", "), "success": f.SuccessfulAfter, "known_source": known[f.Src]}})
	}
	return out, nil
}

// detector bir ya da birkaç türü üretir; hata verirse o türlerin açık kayıtları kapatılmaz.
type detector struct {
	kinds []string
	run   func(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error)
}

// freshDetector geçmişi en az newMinAge olan kurulumlarda "ilk kez görülen" değerleri bulur.
func freshDetector(kind string, q func(Source) func(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error), sev func(store.Fresh) string) detector {
	return detector{kinds: []string{kind}, run: func(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
		start := now.Add(-window)
		hist, err := src.DeviceHours(ctx, start.Add(-firstSeen).Truncate(time.Hour), start)
		if err != nil {
			return nil, err
		}
		old := map[string]bool{}
		for _, h := range hist {
			if start.Sub(h.Hour) >= newMinAge {
				old[h.Devid] = true
			}
		}
		if len(old) == 0 {
			return nil, nil
		}
		list, err := q(src)(ctx, start.Add(-firstSeen), start, now)
		if err != nil {
			return nil, err
		}
		var out []Finding
		for _, f := range list {
			if !old[f.Devid] {
				continue
			}
			ent := f.Value
			if kind == NewCountry {
				ent = f.Extra + ":" + f.Value
			}
			out = append(out, Finding{Kind: kind, Devid: f.Devid, Entity: ent, Severity: sev(f), Score: float64(f.Count), Observed: float64(f.Count),
				Details: map[string]any{"value": f.Value, "extra": f.Extra}})
		}
		return out, nil
	}}
}

var detectors = []detector{
	{[]string{Compromised}, compromised},
	{[]string{ThreatPassed}, passedThreats},
	{[]string{WatchlistHit}, watchHits},
	{[]string{IntelContact, IntelInbound}, intelHits},
	{[]string{Beacon}, beacons},
	{[]string{Lateral}, lateral},
	{[]string{DNSTunnel}, dnsTunnels},
	{[]string{ConfigChange}, configChanges},
	{[]string{LogSpike, LogDrop, DenySpike, ThreatSpike}, volume},
	{[]string{UploadSpike}, uploads},
	{[]string{NewUploadDest}, newUploads},
	{[]string{SlowUpload}, slowUploads},
	{[]string{PortScan}, func(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
		s, err := src.PortScans(ctx, now.Add(-window), now, l.Scan)
		return scans(PortScan, s, l.Scan, l), err
	}},
	{[]string{HostSweep}, func(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
		s, err := src.HostSweeps(ctx, now.Add(-window), now, l.Scan)
		return scans(HostSweep, s, l.Scan, l), err
	}},
	{[]string{BruteForce}, logins},
	{[]string{ServiceBrute}, serviceGuesses},
	{[]string{Outbreak}, outbreaks},
	{[]string{PasswordSpray}, sprays},
	{[]string{ImpossibleTravel, LoginCountry, OddHour}, accounts},
	freshDetector(NewAdminSource, func(s Source) func(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
		return s.NewAdminSources
	},
		func(f store.Fresh) string {
			if isPrivate(f.Value) {
				return Medium
			}
			return High
		}),
	freshDetector(NewCountry, func(s Source) func(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
		return s.NewCountries
	},
		func(f store.Fresh) string {
			if f.Extra == "src" {
				return Medium
			}
			return Low
		}),
	freshDetector(NewThreat, func(s Source) func(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
		return s.NewThreats
	},
		func(f store.Fresh) string {
			if f.Blocked { // güvenlik duvarı durdurdu: bilinmesi gerekir ama acil değildir
				return Medium
			}
			if f.Extra == Critical {
				return Critical
			}
			return High
		}),
	freshDetector(NewExposure, func(s Source) func(context.Context, time.Time, time.Time, time.Time) ([]store.Fresh, error) {
		return s.NewExposed
	},
		func(f store.Fresh) string {
			if f.Extra != "" { // uzak yönetim, dosya paylaşımı ya da veritabanı
				return High
			}
			return Medium
		}),
	{[]string{ResourceHigh}, func(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
		list, err := src.Resources(ctx, now.Add(-window), now)
		var out []Finding
		for _, r := range list {
			for _, m := range []struct {
				name string
				v    float64
			}{{"cpu", r.CPU}, {"mem", r.Mem}} {
				if m.v < l.Resource {
					continue
				}
				sev := Medium
				if m.v >= 95 {
					sev = High
				}
				out = append(out, Finding{Kind: ResourceHigh, Devid: r.Devid, Entity: m.name, Severity: sev, Score: round2(m.v), Observed: round2(m.v), Expected: l.Resource})
			}
		}
		return out, err
	}},
}

var sevWeight = map[string]float64{Low: 3, Medium: 8, High: 20, Critical: 40}

func score(sum float64) int { return int(math.Round(100 * (1 - math.Exp(-sum/50)))) }

func detail(a store.Anomaly, key string) string {
	var d map[string]any
	if json.Unmarshal([]byte(a.Details), &d) != nil {
		return ""
	}
	v, _ := d[key].(string)
	return v
}

// RiskScore etkin (open/ack) anomalilerden 0-100 arası tek bir puan üretir.
func RiskScore(list []store.Anomaly) int {
	var sum float64
	for _, a := range list {
		if a.Status == Open || a.Status == Ack {
			sum += sevWeight[a.Severity]
		}
	}
	return score(sum)
}
