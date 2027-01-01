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
	QualityReview = "review" // bulgusu var ama karar verilmemiş
	QualityQuiet  = "quiet"  // bulgusu yok
	QualityOff    = "off"    // türün tamamı istisnaya alınmış
)

const (
	noisyLeast = 2  // tek yanlış alarm kuralı gürültülü yapmaz
	busyLeast  = 20 // bundan az kayıtla "çok" denmez
)

// RuleQuality bir bulgu türünün sonucu ve karnesidir.
type RuleQuality struct {
	store.RuleStat
	Verdict    string
	Exceptions int // bu türe yazılmış istisna sayısı
}

func verdict(s store.RuleStat) string {
	switch {
	case s.Total == 0:
		return QualityQuiet
	case s.FalseAlarm >= noisyLeast && s.FalseAlarm >= s.Handled:
		return QualityNoisy
	case s.Handled > 0:
		return QualityUseful
	case s.Total >= busyLeast && s.Closed*10 >= s.Total*9 && s.Heavy*10 <= s.Total:
		return QualityBusy
	}
	return QualityReview
}

var verdictRank = map[string]int{QualityNoisy: 0, QualityBusy: 1, QualityReview: 2, QualityUseful: 3, QualityOff: 4, QualityQuiet: 5}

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
