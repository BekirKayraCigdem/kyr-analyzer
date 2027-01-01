// Package posture ağın güvenlik durumunu tek puana indirir: 100'den başlar, her sorun kendi alanının payından
// puan düşürür. Düşen puanlar sorun sorun verildiği için puanın nedeni her zaman görünür.
package posture

import (
	"cmp"
	"math"
	"slices"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

// Alanlar.
const (
	Attack   = "attack"   // saldırı ve ele geçirilme belirtileri
	Accounts = "accounts" // hesaplar ve yönetim erişimi
	Data     = "data"     // veri sızıntısı
	Exposure = "exposure" // internete açık servisler
	Rules    = "rules"    // güvenlik duvarı kuralları
	Devices  = "devices"  // cihazlar ve kayıt akışı
)

// Areas alanların sırası ve düşürebileceği en çok puandır; toplamı 100'dür.
var Areas = []struct {
	Name string
	Max  float64
}{{Attack, 30}, {Accounts, 20}, {Exposure, 15}, {Data, 15}, {Rules, 10}, {Devices, 10}}

// Anomali dışındaki nedenler.
const (
	ExposedHigh   = "exposed_high"
	ExposedMedium = "exposed_medium"
	RuleBroad     = "rule_broad"
	RuleUnused    = "rule_unused"
	DeviceSilent  = "device_silent"
)

// areaOf: listede olmayan tür saldırı alanına girer. new_exposure sayılmaz, servisin kendisi zaten sayılır.
var areaOf = map[string]string{
	anomaly.BruteForce: Accounts, anomaly.PasswordSpray: Accounts, anomaly.ImpossibleTravel: Accounts, anomaly.LoginCountry: Accounts, anomaly.OddHour: Accounts, anomaly.NewAdminSource: Accounts, anomaly.ConfigChange: Accounts,
	anomaly.UploadSpike: Data, anomaly.NewUploadDest: Data, anomaly.SlowUpload: Data, anomaly.DNSTunnel: Data,
	anomaly.LogDrop: Devices, anomaly.LogSpike: Devices, anomaly.ResourceHigh: Devices,
	anomaly.NewExposure: "",
}

// noisy: sayı artışı ve ilk kez görülme tek başına zarar belirtisi değildir (çoğu engellenmiş trafiktir); önemi ne
// olursa olsun en çok orta ağırlıkta sayılır ve durumu kritik yapmaz.
var noisy = map[string]bool{anomaly.LogSpike: true, anomaly.DenySpike: true, anomaly.ThreatSpike: true, anomaly.NewThreat: true, anomaly.NewCountry: true}

var weight = map[string]float64{anomaly.Low: 3, anomaly.Medium: 8, anomaly.High: 20, anomaly.Critical: 40}

const (
	silentAfter = 30 * time.Minute
	scale       = 40 // bu ağırlık alanın payının %63'ünü düşürür
	maxSubjects = 3
)

// Düzeyler.
const (
	Good     = "good"
	Fair     = "fair"
	Weak     = "weak"
	CritLvl  = "critical"
	goodFrom = 85
	fairFrom = 65
	weakFrom = 40
)

// Subject nedenin bir örneğidir.
type Subject struct{ Name, Devid string }

// Reason puan düşüren tek bir nedendir; aynı tür sorunlar birleşir.
type Reason struct {
	Area, Kind, Severity string
	Count                int
	Points               float64
	Subjects             []Subject // en ağırları önce, en çok maxSubjects
}

// Area bir alanın düşürdüğü puandır.
type Area struct {
	Name        string
	Max, Points float64
}

// Report bir cihaz kümesinin güvenlik durumudur. Reasons en çok puan düşürenden başlar.
type Report struct {
	HasData  bool
	Score    int
	Level    string
	Critical bool // açık kritik bulgu var
	Areas    []Area
	Reasons  []Reason
}

// Input hesaplamada kullanılan veridir.
type Input struct {
	Now       time.Time
	Devices   []store.DeviceRow
	Anomalies []store.Anomaly
	Exposed   []store.ExposedService
	Policies  []store.Policy
	Marks     []store.PolicyMark
}

// PolicyPeriod kural bulgularının dönemidir.
const PolicyPeriod = 30 * day

func level(score int, critical bool) string {
	switch {
	case score < weakFrom:
		return CritLvl
	case score < fairFrom || critical: // kritik bulgu açıkken puan yüksek olsa da durum iyi sayılmaz
		return Weak
	case score < goodFrom:
		return Fair
	}
	return Good
}

type hit struct {
	s Subject
	w float64
}

// Compute durumu hesaplar; devids boşsa bütün cihazlar.
func Compute(in Input, devids []string) Report {
	has := func(d string) bool { return len(devids) == 0 || slices.Contains(devids, d) }
	type key struct{ area, kind string }
	hits := map[key][]hit{}
	sev := map[key]string{}
	add := func(area, kind, severity, name, devid string) {
		k, w := key{area, kind}, weight[severity]
		if w > weight[sev[k]] {
			sev[k] = severity
		}
		if noisy[kind] {
			w = min(w, weight[anomaly.Medium])
		}
		hits[k] = append(hits[k], hit{Subject{name, devid}, w})
	}
	var r Report
	silent := map[string]bool{}
	for _, d := range in.Devices {
		if !has(d.Devid) || d.LastSeen.Unix() <= 0 {
			continue
		}
		r.HasData = true
		if d.Status != "blocked" && in.Now.Sub(d.LastSeen) > silentAfter {
			silent[d.Devid] = true
			add(Devices, DeviceSilent, anomaly.High, "", d.Devid)
		}
	}
	for _, a := range in.Anomalies {
		if a.Status != anomaly.Open && a.Status != anomaly.Ack || !has(a.Devid) {
			continue
		}
		area, ok := areaOf[a.Kind]
		if !ok {
			area = Attack
		}
		if area == "" || a.Kind == anomaly.LogDrop && silent[a.Devid] {
			continue
		}
		r.Critical = r.Critical || a.Severity == anomaly.Critical && !noisy[a.Kind]
		add(area, a.Kind, a.Severity, a.Entity, a.Devid)
	}
	for _, x := range in.Exposed {
		if !has(x.Devid) {
			continue
		}
		switch ExposedRisk(x, store.PortRisk(x.Port)) {
		case "high":
			add(Exposure, ExposedHigh, anomaly.High, hostPort(x), x.Devid)
		case "medium": // erişilebilir ama yanıt vermeyen ya da saldırıları engellenen servis
			add(Exposure, ExposedMedium, anomaly.Low, hostPort(x), x.Devid)
		}
	}
	marks := map[[4]string]bool{}
	for _, m := range in.Marks {
		marks[[4]string{m.Devid, m.VD, m.Key, m.Finding}] = true
	}
	spans := PolicySpans(in.Policies)
	for _, p := range in.Policies {
		f := PolicyFinding(p, spans[p.Devid], PolicyPeriod)
		if !has(p.Devid) || marks[[4]string{p.Devid, p.VD, p.Key, f}] {
			continue
		}
		switch f {
		case PolicyBroad:
			add(Rules, RuleBroad, anomaly.Medium, cmp.Or(p.Name, p.Key), p.Devid)
		case PolicyUnused:
			add(Rules, RuleUnused, anomaly.Low, cmp.Or(p.Name, p.Key), p.Devid)
		}
	}

	raw := map[string]float64{}
	eff := map[key]float64{}
	for k, l := range hits {
		slices.SortStableFunc(l, func(a, b hit) int { return cmp.Compare(b.w, a.w) })
		var sum float64
		for _, h := range l {
			sum += h.w
		}
		// Aynı türden çok sayıda bulgu, sayısıyla orantılı değil logaritmik ağırlaşır.
		eff[k] = l[0].w * (1 + math.Log2(sum/l[0].w)/2)
		raw[k.area] += eff[k]
	}
	var lost float64
	per := map[string]float64{}
	for _, a := range Areas {
		p := a.Max * (1 - math.Exp(-raw[a.Name]/scale))
		per[a.Name] = p
		lost += p
		r.Areas = append(r.Areas, Area{a.Name, a.Max, round1(p)})
	}
	for k, l := range hits {
		x := Reason{Area: k.area, Kind: k.kind, Severity: sev[k], Count: len(l), Points: round1(per[k.area] * eff[k] / raw[k.area])}
		for _, h := range l[:min(len(l), maxSubjects)] {
			x.Subjects = append(x.Subjects, h.s)
		}
		r.Reasons = append(r.Reasons, x)
	}
	slices.SortFunc(r.Reasons, func(a, b Reason) int {
		return cmp.Or(cmp.Compare(b.Points, a.Points), cmp.Compare(a.Kind, b.Kind))
	})
	r.Score = int(math.Round(100 - lost))
	r.Level = level(r.Score, r.Critical)
	return r
}

func round1(x float64) float64 { return math.Round(x*10) / 10 }
