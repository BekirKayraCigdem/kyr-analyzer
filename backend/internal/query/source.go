package query

import "time"

// Kaynak seçim eşikleri.
const (
	RawSeriesMax    = time.Hour
	MinuteSeriesMax = 7 * 24 * time.Hour
	MinuteRetention = 90 * 24 * time.Hour
	RawTopMax       = 2 * time.Hour
	HourTopMax      = 7 * 24 * time.Hour // srcip/dstip: daha uzun aralıklar ips_1d okur
)

// maxPoints bir seride istenen en fazla nokta sayısıdır.
const maxPoints = 360

// Source verinin okunacağı tablo ailesidir.
type Source int

const (
	Raw Source = iota
	Minute
	Hour
	Day
)

func (s Source) String() string {
	switch s {
	case Raw:
		return "raw"
	case Minute:
		return "1m"
	case Hour:
		return "1h"
	case Day:
		return "1d"
	}
	return "unknown"
}

// ChooseSeries zaman serisi için kaynak seçer (events tablolarında type vardır).
func ChooseSeries(f Filter, now time.Time) Source {
	span := f.To.Sub(f.From)
	switch {
	case f.RawOnly() || span <= RawSeriesMax:
		return Raw
	case span <= MinuteSeriesMax && !f.From.Before(now.Add(-MinuteRetention)):
		return Minute
	}
	return Hour
}

// ChooseTop top-N sorguları için kaynak seçer; hasType=false ise rollup
// tablosunda type kolonu yoktur ve type filtresi ham tabloyu zorlar.
func ChooseTop(f Filter, now time.Time, hasType bool) Source {
	// Threats alt tür ister; ülke ve uygulama özetlerinde o kolon yoktur.
	if f.RawOnly() || f.Threats != "" || f.To.Sub(f.From) <= RawTopMax || (!hasType && len(f.Types) > 0) {
		return Raw
	}
	return Hour
}

// ChooseThreat tehdit özetleri (threats_1h, threat_users_1h) için kaynak seçer; alt tür orada vardır.
func ChooseThreat(f Filter, now time.Time) Source {
	f.Threats = ""
	return ChooseTop(f, now, false)
}

// ChooseTopIP srcip/dstip top-N için kaynak seçer: <= RawTopMax ham, <= HourTopMax
// ips_1h (Hour), daha uzunu ips_1d (Day). IP özetlerinde type kolonu yoktur;
// type filtresi ve ham-only filtreler ham tabloyu zorlar.
func ChooseTopIP(f Filter, now time.Time) Source {
	if src := ChooseTop(f, now, false); src == Raw {
		return Raw
	}
	if f.To.Sub(f.From) <= HourTopMax {
		return Hour
	}
	return Day
}

var stepCandidates = []time.Duration{
	10 * time.Second, time.Minute, 5 * time.Minute, 15 * time.Minute,
	time.Hour, 6 * time.Hour, 24 * time.Hour,
}

// Step (To-From)/step <= 360 olan en küçük adımı seçer; kaynağın alt sınırı
// (Minute >= 1m, Hour >= 1h) uygulanır. Hiçbiri yetmezse 24h döner.
func Step(f Filter, src Source) time.Duration {
	var floor time.Duration
	switch src {
	case Minute:
		floor = time.Minute
	case Hour:
		floor = time.Hour
	case Day:
		floor = 24 * time.Hour
	}
	span := f.To.Sub(f.From)
	for _, c := range stepCandidates {
		if c < floor {
			continue
		}
		if span <= c*maxPoints {
			return c
		}
	}
	return stepCandidates[len(stepCandidates)-1]
}

// Snap aralığı kaynağın ızgarasına (Day: UTC gün) hizalar: From aşağı, To yukarı.
func Snap(f Filter, src Source) Filter {
	f.From, f.To = f.From.UTC(), f.To.UTC()
	var unit time.Duration
	switch src {
	case Minute:
		unit = time.Minute
	case Hour:
		unit = time.Hour
	case Day:
		// Truncate sıfır zamana (UTC gece yarısı) göre çalışır: UTC gün sınırı.
		unit = 24 * time.Hour
	default:
		return f
	}
	if f.Asked == nil {
		f.Asked = &Span{f.From, f.To}
	}
	f.From = f.From.Truncate(unit)
	if t := f.To.Truncate(unit); t.Equal(f.To) {
		f.To = t
	} else {
		f.To = t.Add(unit)
	}
	return f
}
