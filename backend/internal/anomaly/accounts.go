package anomaly

import (
	"context"
	"math"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/store"
)

// Hesap bulguları; konu kullanıcı adıdır.
const (
	ImpossibleTravel = "impossible_travel"
	LoginCountry     = "new_login_country"
	OddHour          = "odd_hour_login"
)

const (
	travelBack   = 24 * time.Hour // önceki giriş bu kadar geriye aranır
	travelKm     = 1000           // daha yakın ülkeler sınır komşuluğu ya da adres hatası olabilir
	travelSpeed  = 900            // km/saat; yolcu uçağı
	habitBack    = 90 * 24 * time.Hour
	countryDays  = 3  // yeni ülke demek için hesabın en az bu kadar farklı günde girişi olmalı
	oddHourDays  = 10 // saat alışkanlığı için
	habitMinSpan = 7 * 24 * time.Hour
)

func accounts(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	start := now.Add(-window)
	trail, err := src.LoginTrail(ctx, start, now)
	if err != nil || len(trail) == 0 {
		return nil, err
	}
	by := map[string][]store.Login{}
	var names []string
	for _, x := range trail {
		k := x.Kind + "|" + x.User
		if by[k] == nil && !slices.Contains(names, x.User) {
			names = append(names, x.User)
		}
		by[k] = append(by[k], x)
	}
	habits, err := src.LoginHabits(ctx, names, now.Add(-habitBack), start.Truncate(time.Hour), l.tz)
	if err != nil {
		return nil, err
	}
	loc, err := time.LoadLocation(l.tz)
	if err != nil {
		loc = time.UTC
	}
	skip := func(kind string, x store.Login) bool { return l.skip != nil && l.skip(kind, x.Devid, x.Src) }
	found := map[string]Finding{} // kullanıcı ve tür başına en ağırı
	put := func(f Finding) {
		if old, ok := found[f.key()]; !ok || f.Score > old.Score {
			found[f.key()] = f
		}
	}
	traveled := map[string]bool{}
	for k, list := range by {
		slices.SortFunc(list, func(a, b store.Login) int { return a.First.Compare(b.First) })
		var prev *store.Login
		for i := range list {
			x := &list[i]
			if len(places[x.CC]) == 0 || skip(ImpossibleTravel, *x) {
				continue
			}
			if prev != nil && prev.CC != x.CC && !x.Last.Before(start) {
				km := distance(prev.CC, x.CC)
				gap := max(x.First.Sub(prev.Last), 0)
				if km >= travelKm && km > travelSpeed*gap.Hours() {
					traveled[k] = true
					put(Finding{Kind: ImpossibleTravel, Devid: x.Devid, Entity: x.User, Severity: High, Score: round2(km), Observed: math.Round(gap.Minutes()),
						Details: map[string]any{"from_cc": prev.CC, "cc": x.CC, "source": prev.Src, "peer": x.Src, "km": math.Round(km/100) * 100, "login": x.Kind}})
				}
			}
			prev = x
		}
	}
	for k, list := range by {
		h := habits[k]
		if h.First.IsZero() || start.Sub(h.First) < habitMinSpan {
			continue
		}
		for _, x := range list {
			if x.Last.Before(start) {
				continue
			}
			if x.CC != "" && h.Days >= countryDays && len(h.Countries) > 0 && !slices.Contains(h.Countries, x.CC) && !traveled[k] && !skip(LoginCountry, x) {
				put(Finding{Kind: LoginCountry, Devid: x.Devid, Entity: x.User, Severity: Medium, Score: float64(x.OK), Observed: float64(x.OK),
					Details: map[string]any{"cc": x.CC, "peer": x.Src, "known": strings.Join(h.Countries, ", "), "login": x.Kind}})
			}
			at := x.First
			if at.Before(start) {
				at = x.Last
			}
			hour := at.In(loc).Hour()
			if h.Days >= oddHourDays && h.Hours[hour]+h.Hours[(hour+1)%24]+h.Hours[(hour+23)%24] == 0 && !skip(OddHour, x) {
				put(Finding{Kind: OddHour, Devid: x.Devid, Entity: x.User, Severity: Low, Score: 1, Observed: float64(hour),
					Details: map[string]any{"cc": x.CC, "peer": x.Src, "hour": hour, "login": x.Kind}})
			}
		}
	}
	out := make([]Finding, 0, len(found))
	for _, f := range found {
		out = append(out, f)
	}
	slices.SortFunc(out, func(a, b Finding) int { return strings.Compare(a.key(), b.key()) })
	return out, nil
}

// UploadKinds dışarıya veri gönderimiyle ilgili bulgulardır; konuları gönderen cihazdır.
var UploadKinds = []string{UploadSpike, NewUploadDest, SlowUpload, DNSTunnel}

// AccountRisk bir hesabın etkin bulgular ve başarısız denemelerden çıkan riskidir.
type AccountRisk struct {
	Score     int
	Anomalies []store.Anomaly
}

// Accounts hesapların risk puanını verir. fails: küçük harfli kullanıcı adı → başarısız deneme sayısı. Bir
// bulgu hesaba, konusu o kullanıcıysa ya da ayrıntısında o kullanıcı geçiyorsa bağlanır; yalnız denenmiş (girişi
// başarılmamış) adlar parola denemesinden puan almaz.
func Accounts(list []store.Anomaly, fails map[string]uint64) map[string]AccountRisk {
	sum := map[string]float64{}
	out := map[string]AccountRisk{}
	for u, n := range fails {
		sum[u] = min(2*math.Log2(1+float64(n)/5), 15)
		out[u] = AccountRisk{}
	}
	for _, a := range list {
		if a.Status != Open && a.Status != Ack {
			continue
		}
		var names string
		switch a.Kind {
		case ImpossibleTravel, LoginCountry, OddHour:
			names = a.Entity
		case NewAdminSource:
			names = detail(a, "extra")
		case ConfigChange:
			names = detail(a, "users")
		case BruteForce:
			if a.Severity == Critical { // denemelerin ardından başarılı giriş
				names = detail(a, "users")
			}
		case PasswordSpray:
			names = detail(a, "entered")
		}
		seen := map[string]bool{}
		for _, u := range strings.Split(names, ",") {
			u = strings.ToLower(strings.TrimSpace(u))
			r, ok := out[u]
			if !ok || seen[u] {
				continue
			}
			seen[u] = true
			sum[u] += sevWeight[a.Severity]
			r.Anomalies = append(r.Anomalies, a)
			out[u] = r
		}
	}
	for u, r := range out {
		r.Score = score(sum[u])
		out[u] = r
	}
	return out
}
