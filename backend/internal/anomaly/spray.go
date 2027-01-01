package anomaly

import (
	"cmp"
	"context"
	"encoding/json"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/store"
)

// PasswordSpray çok adresten, adres başına az denemeyle yapılan parola saldırısıdır. Konusu saldırılan giriştir: vpn | admin.
const PasswordSpray = "password_spray"

const (
	sprayTTL   = 6 * time.Hour // ara verip süren saldırı tek kayıtta kalır
	sprayNames = 3             // bu kadar başka ad denemiş adresin girişi çalışanın yazım hatası değildir
	sprayLook  = 5000          // geçmişi sorulan en çok ad
	sprayShow  = 6
	sprayKeep  = 500           // bir bulguda izlenen en çok saldıran adres
	sprayFresh = 2 * time.Hour // son denemesi daha eski olan adres listeden düşer
)

// bareName "FIRMA\\ali" ve "ali@firma.com" yazımlarından hesap adını verir.
func bareName(u string) string {
	u = u[strings.LastIndexByte(u, '\\')+1:]
	if i := strings.IndexByte(u, '@'); i > 0 {
		u = u[:i]
	}
	return u
}

type attacker struct {
	cc    string
	fails uint64
	first time.Time
	last  time.Time
	names map[string]bool // hatalı denenen adlar
	ok    []store.LoginTry
}

// sprays iki biçimi arar: hiç giriş yapmamış adların çok adresten denenmesi ve tek hesabın çok adresten denenmesi.
// Kimlik sunucusu çökünce çalışanların kendi hesaplarıyla aldığı hatalar ikisine de uymaz.
func sprays(ctx context.Context, src Source, now time.Time, l Limits) ([]Finding, error) {
	start := now.Add(-window)
	tries, err := src.LoginTries(ctx, start, now)
	if err != nil || len(tries) == 0 {
		return nil, err
	}
	type login struct{ devid, kind string }
	by := map[login]map[string]*attacker{}
	var order []login
	ask := map[string]bool{}
	for _, x := range tries {
		if l.skip != nil && l.skip(PasswordSpray, x.Devid, x.Src) {
			continue
		}
		k := login{x.Devid, x.Kind}
		if by[k] == nil {
			by[k] = map[string]*attacker{}
			order = append(order, k)
		}
		a := by[k][x.Src]
		if a == nil {
			a = &attacker{cc: x.CC, names: map[string]bool{}}
			by[k][x.Src] = a
		}
		if x.Fails > 0 {
			a.fails += x.Fails
			a.names[x.User] = true
			if a.first.IsZero() || x.FirstFail.Before(a.first) {
				a.first = x.FirstFail
			}
			if x.LastFail.After(a.last) {
				a.last = x.LastFail
			}
			if len(ask) < sprayLook {
				ask[x.User], ask[bareName(x.User)] = true, true
			}
		}
		if !x.LastOK.IsZero() {
			a.ok = append(a.ok, x)
		}
	}
	// Sınırı aşan giriş yoksa geçmiş sorgulanmaz.
	order = slices.DeleteFunc(order, func(k login) bool { return len(by[k]) < l.Spray })
	if len(order) == 0 {
		return nil, nil
	}
	names := make([]string, 0, len(ask))
	for n := range ask {
		names = append(names, n)
	}
	slices.Sort(names)
	habits, err := src.LoginHabits(ctx, names, now.Add(-habitBack), start.Truncate(time.Hour), l.tz)
	if err != nil {
		return nil, err
	}
	var out []Finding
	for _, k := range order {
		real := func(u string) bool {
			_, a := habits[k.kind+"|"+u]
			_, b := habits[k.kind+"|"+bareName(u)]
			return a || b
		}
		if f, ok := spray(by[k], real, l); ok {
			f.Devid, f.Entity = k.devid, k.kind
			out = append(out, f)
		}
	}
	return out, nil
}

func spray(from map[string]*attacker, real func(string) bool, l Limits) (Finding, bool) {
	perUser := map[string]int{}
	guess := map[string]bool{} // gerçek olmayan ad deneyen adresler
	for ip, a := range from {
		for u := range a.names {
			perUser[u]++
			if !real(u) {
				guess[ip] = true
			}
		}
	}
	wide := 0
	for ip := range guess {
		wide += int(from[ip].fails)
	}
	if len(guess) < l.Spray || wide < 3*l.Spray {
		guess = map[string]bool{}
	}
	var aimed []string // çok adresten denenen tek hesaplar
	for u, n := range perUser {
		if n >= l.Spray {
			aimed = append(aimed, u)
		}
	}
	in := guess
	for ip, a := range from {
		if slices.ContainsFunc(aimed, func(u string) bool { return a.names[u] }) {
			in[ip] = true
		}
	}
	var fails uint64
	users, ccs, ips := map[string]uint64{}, map[string]uint64{}, map[string]uint64{}
	var entered, door string
	var at time.Time
	for ip := range in {
		a := from[ip]
		fails += a.fails
		ips[ip] = a.fails
		if a.cc != "" {
			ccs[a.cc]++
		}
		for u := range a.names {
			users[u]++
		}
		for _, x := range a.ok {
			others := len(a.names)
			if a.names[x.User] {
				others--
			}
			if others >= sprayNames && x.LastOK.After(a.first) && x.LastOK.After(at) {
				entered, door, at = x.User, ip, x.LastOK
			}
		}
	}
	if len(in) < l.Spray || fails < uint64(3*l.Spray) {
		return Finding{}, false
	}
	accounts := map[string]uint64{}
	for u, n := range users {
		if real(u) {
			accounts[u] = n
		}
	}
	sev := Medium
	switch {
	case entered != "":
		sev = Critical
	case len(in) >= 5*l.Spray || len(accounts) >= 3:
		sev = High
	}
	// Engellenebilecek adresler: gerçek olmayan birkaç ad denemiş olanlar. Kendi hesabıyla hata alan burada yer almaz.
	attackers := map[string]int64{}
	for ip := range in {
		fake := 0
		for u := range from[ip].names {
			if !real(u) {
				fake++
			}
		}
		if fake >= sprayNames {
			attackers[ip] = from[ip].last.Unix()
		}
	}
	d := map[string]any{"attackers": attackers, "sources": len(in), "names": len(users), "users": topKeys(users, sprayShow), "countries": topKeys(ccs, sprayShow), "ips": topKeys(ips, sprayShow), "success": entered != ""}
	if len(accounts) > 0 {
		d["accounts"] = topKeys(accounts, sprayShow)
	}
	if entered != "" {
		d["entered"], d["peer"] = entered, door
	}
	return Finding{Kind: PasswordSpray, Severity: sev, Score: float64(fails), Observed: float64(fails), Expected: float64(3 * l.Spray), Details: d}, true
}

// topKeys en yüksek değerli n anahtarı virgülle verir.
func topKeys(m map[string]uint64, n int) string {
	list := make([]string, 0, len(m))
	for k := range m {
		list = append(list, k)
	}
	slices.SortFunc(list, func(a, b string) int {
		if m[a] != m[b] {
			if m[a] > m[b] {
				return -1
			}
			return 1
		}
		return strings.Compare(a, b)
	})
	return strings.Join(list[:min(n, len(list))], ", ")
}

// Attackers parola saldırısı bulgusundaki adresler ve son deneme zamanlarıdır (unix saniye).
func Attackers(details string) map[string]int64 {
	var d struct {
		Attackers map[string]int64 `json:"attackers"`
	}
	_ = json.Unmarshal([]byte(details), &d)
	return d.Attackers
}

// mergeAttackers eski ve yeni taramanın adreslerini details'e yazar: saldırı sürerken adresler değişir, bulgu ise
// yalnız en kötü anın ayrıntısını taşır.
func mergeAttackers(details, old, found string, at time.Time) string {
	all := map[string]int64{}
	for _, m := range []map[string]int64{Attackers(old), Attackers(found)} {
		for ip, t := range m {
			if t >= at.Add(-sprayFresh).Unix() {
				all[ip] = max(all[ip], t)
			}
		}
	}
	if len(all) > sprayKeep {
		ips := make([]string, 0, len(all))
		for ip := range all {
			ips = append(ips, ip)
		}
		slices.SortFunc(ips, func(a, b string) int { return cmp.Or(cmp.Compare(all[b], all[a]), strings.Compare(a, b)) })
		for _, ip := range ips[sprayKeep:] {
			delete(all, ip)
		}
	}
	var d map[string]any
	if json.Unmarshal([]byte(details), &d) != nil || d == nil {
		return details
	}
	d["attackers"] = all
	b, err := json.Marshal(d)
	if err != nil {
		return details
	}
	return string(b)
}
