package anomaly

import (
	"slices"
	"strings"

	"kyr-analyzer/backend/internal/store"
)

// Bir tespit kuralının son dönemdeki karnesi.
const (
	QualityUseful = "useful" // kullanıcı en az bir bulgusunun gereğini yaptı
	QualityNoisy  = "noisy"  // kullanıcının baktıklarının en az yarısı yanlış alarm
	QualityBusy   = "busy"   // çok kayıt açıyor, hemen hepsi hafif ve kendiliğinden kapanıyor
	QualityCalmed = "calmed" // bu hafta çok kayıt açmıştı, son iki günde belirgin azaldı
	QualityReview = "review" // bulgusu var ama karar verilmemiş
	QualityQuiet  = "quiet"  // bulgusu yok
	QualityOff    = "off"    // türün tamamı istisnaya alınmış
)

const (
	noisyLeast = 2  // tek yanlış alarm kuralı gürültülü yapmaz
	busyLeast  = 20 // bir haftada bundan az yeni kayıtla "çok" denmez
)

// RuleQuality bir bulgu türünün sonucu ve karnesidir.
type RuleQuality struct {
	store.RuleStat
	Verdict    string
	Exceptions int // bu türe yazılmış istisna sayısı
}

func week(s store.RuleStat) (n uint64) {
	for _, d := range s.Days {
		n += d
	}
	return n
}

func verdict(s store.RuleStat) string {
	switch {
	case s.Total == 0:
		return QualityQuiet
	case s.FalseAlarm >= noisyLeast && s.FalseAlarm >= s.Handled:
		return QualityNoisy
	case s.Handled > 0:
		return QualityUseful
	case week(s) >= busyLeast && s.Closed*10 >= s.Total*9 && s.Heavy*10 <= s.Total:
		// Son iki günün ortalaması haftanınkinin yarısından azsa sorun geçmiştir (kural iyileşti ya da istisna eklendi).
		if (s.Days[0]+s.Days[1])*7 < week(s) {
			return QualityCalmed
		}
		return QualityBusy
	}
	return QualityReview
}

var verdictRank = map[string]int{QualityNoisy: 0, QualityBusy: 1, QualityReview: 2, QualityCalmed: 3, QualityUseful: 4, QualityOff: 5, QualityQuiet: 6}

// Quality bilinen her tür için karne çıkarır: düzeltilmesi gereken üstte, hiç bulgusu olmayan altta.
func Quality(stats []store.RuleStat, rules []store.SecurityItem) []RuleQuality {
	by := map[string]store.RuleStat{}
	for _, s := range stats {
		by[s.Kind] = s
	}
	out := make([]RuleQuality, 0, len(Kinds))
	for k := range Kinds {
		s := by[k]
		s.Kind = k
		q := RuleQuality{RuleStat: s, Verdict: verdict(s)}
		for _, r := range rules {
			if r.Type != Exception || r.Kind != k {
				continue
			}
			q.Exceptions++
			if r.Value == "" && r.Devid == "" {
				q.Verdict = QualityOff
			}
		}
		out = append(out, q)
	}
	slices.SortFunc(out, func(a, b RuleQuality) int {
		if d := verdictRank[a.Verdict] - verdictRank[b.Verdict]; d != 0 {
			return d
		}
		if a.Total != b.Total {
			if a.Total > b.Total {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Kind, b.Kind)
	})
	return out
}
