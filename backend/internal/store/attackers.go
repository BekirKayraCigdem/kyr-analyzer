package store

import (
	"context"
	"fmt"
	"slices"
	"time"
)

// Saldırganların yöntemleri.
const (
	ByExploit  = "exploit"  // IPS, WAF, virüs ya da DoS kaydı
	ByPassword = "password" // VPN ya da yönetici girişi tahmini
	ByScan     = "scan"     // çok port ya da çok adres denemesi
	ByProbe    = "probe"    // birkaç porta ısrarlı deneme
)

// Saldırganın ulaşabildiği yer; boş: hepsi durduruldu.
const (
	ReachLogin   = "login"   // denemelerin ardından başarılı giriş
	ReachPassed  = "passed"  // engellenmeyen saldırı
	ReachService = "service" // dışa açık bir servisten yanıt aldı
)

const (
	scanWide      = 10 // bu kadar port ya da adres deneyen tarıyordur
	probeMany     = 50 // daha az denemesi olan adres listelenmez
	guessFails    = 5
	guessReal     = 20                 // yalnız gerçek adları deneyen adreste aranan en az hata: çalışanın yazım hatası değildir
	guessNames    = 3                  // bir günde bu kadar uydurma ad denedikten sonraki giriş çalışanın değildir
	attackerPool  = 20000              // portları ve hedefleri birleştirilen en çok aday
	attackerSpan  = 3 * 24 * time.Hour // ayrıntıdaki hedeflerin okunduğu süre
	attackerPorts = 100
)

// Attacker internetten saldıran bir adresin dönem özetidir. Ports ve Targets en çok 100 sayılır.
type Attacker struct {
	IP, CC, Org                                     string
	ASN                                             uint32
	Devids, Signatures, Users                       []string
	Ports, OpenPorts                                []uint16
	Targets                                         uint64
	Denied, Answered, Taken, Attacks, Passed, Fails uint64
	Login                                           bool // tahminlerin ardından giriş yaptı
	Days                                            uint64
	First, Last                                     time.Time
}

// Methods adresin kullandığı yöntemlerdir, en ağırı önce.
func (a Attacker) Methods() []string {
	var out []string
	if a.Attacks > 0 {
		out = append(out, ByExploit)
	}
	if a.Fails > 0 {
		out = append(out, ByPassword)
	}
	if len(a.Ports) >= scanWide || a.Targets >= scanWide {
		out = append(out, ByScan)
	} else if a.Denied >= probeMany {
		out = append(out, ByProbe)
	}
	return out
}

// Reach adresin ulaşabildiği en ileri yerdir.
func (a Attacker) Reach() string {
	switch {
	case a.Login:
		return ReachLogin
	case a.Passed > 0:
		return ReachPassed
	case a.Answered > 0:
		return ReachService
	}
	return ""
}

const attackerGeo = "replaceRegexpOne(dictGetOrDefault('geo_country_dict', 'cc', src, ''), '^X[LR]$', ''), dictGetOrDefault('geo_asn_dict', 'org', src, ''), toUInt32(dictGetOrDefault('geo_asn_dict', 'asn', src, 0))"

// guessers VPN ve yönetici girişinde parola deneyen dış adreslerdir. Hiç giriş yapmamış ad uydurmadır;
// yalnız kendi adını yanlış yazan çalışan ve çalışanların ortak çıkış adresi sayılmaz.
func (r *Reader) guessers(ctx context.Context, from, now time.Time, devids []string) ([]Attacker, error) {
	w, args := "hour >= toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC')) AND hour <= fromUnixTimestamp64Milli(?, 'UTC')", []any{guessNames, from.UnixMilli(), now.UnixMilli()}
	if len(devids) > 0 {
		w, args = w+" AND devid IN (?)", append(args, devids)
	}
	args = append(args, guessFails, guessReal, guessNames, attackerPool)
	var out []Attacker
	err := r.scanAll(ctx, "parola deneyenler", "SELECT "+ipText("src")+", "+attackerGeo+", tf, us, dv, inn, nd, t0, t1 FROM ("+
		"SELECT src, sum(f) AS tf, max(b) AS bad, sum(o) AS good, groupUniqArrayArray(20)(u) AS us, groupUniqArrayArray(20)(d) AS dv, max(b >= ? AND lo > ff) AS inn, countIf(f > 0) AS nd, min(ff) AS t0, max(greatest(lf, lo)) AS t1 FROM ("+
		"SELECT src, toDate(hour) AS day, sum(fail) AS f, uniqExactIf(usr, fail > 0 AND usr NOT IN (SELECT usr FROM logins_1h WHERE ok + web > 0)) AS b, sum(greatest(ok, web)) AS o, "+
		"groupUniqArrayIf(20)(usr, fail > 0) AS u, groupUniqArrayIf(20)(toString(devid), fail > 0) AS d, max(last_ok) AS lo, minIf(hour, fail > 0) AS ff, max(last_fail) AS lf "+
		"FROM logins_1h WHERE "+w+" AND "+publicIP("src")+" GROUP BY src, day HAVING f > 0) GROUP BY src) "+
		"WHERE tf >= ? AND (bad > 0 OR tf >= ?) AND (bad >= ? OR good = 0) ORDER BY inn DESC, tf DESC, src LIMIT ?", args, func(scan func(...any) error) error {
		var a Attacker
		err := scan(&a.IP, &a.CC, &a.Org, &a.ASN, &a.Fails, &a.Users, &a.Devids, &a.Login, &a.Days, &a.First, &a.Last)
		a.First, a.Last = a.First.UTC(), a.Last.UTC()
		slices.Sort(a.Users)
		out = append(out, a)
		return err
	})
	return out, err
}

// Attackers dönemde internetten saldıran adreslerdir; en ağırı önce, en çok attackerPool. total hepsinin
// sayısıdır; more adayların en zayıflarının bakılmadan bırakıldığını söyler.
func (r *Reader) Attackers(ctx context.Context, from, now time.Time, devids []string) (list []Attacker, total uint64, more bool, err error) {
	guess, err := r.guessers(ctx, from, now, devids)
	if err != nil {
		return nil, 0, false, err
	}
	at, ips := make(map[string]int, len(guess)), []string{"::"}
	for i, g := range guess {
		at[g.IP] = i
		ips = append(ips, g.IP)
	}
	w, wargs := "day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND day <= toDate(fromUnixTimestamp64Milli(?, 'UTC'))", []any{from.UnixMilli(), now.UnixMilli()}
	if len(devids) > 0 {
		w, wargs = w+" AND devid IN (?)", append(wargs, devids)
	}
	const known = "src IN (SELECT toIPv6(arrayJoin(?)))"
	args := slices.Concat(wargs, wargs, []any{scanWide, ips, ips, attackerPool, scanWide, scanWide, probeMany, ips, attackerPool})
	var pool uint64
	seen := map[string]bool{}
	// Portlar ve hedefler yalnız aday adresler için birleştirilir: birkaç denemelik adresler çoğunluktadır.
	err = r.scanAll(ctx, "saldırganlar", "SELECT "+ipText("src")+", "+attackerGeo+", dv, sg, arraySort(p), arraySort(op), nt, d, an, tk, at, ap, nd, f, l, count() OVER (), pool FROM (SELECT *, count() OVER () AS pool FROM ("+
		"SELECT src, groupUniqArray(20)(toString(devid)) AS dv, groupUniqArrayArray(10)(sigs) AS sg, groupUniqArrayArray("+fmt.Sprint(attackerPorts)+")(ports) AS p, groupUniqArrayArray(20)(open_ports) AS op, "+
		"toUInt64(length(groupUniqArrayArray("+fmt.Sprint(attackerPorts)+")(dsts))) AS nt, sum(denied) AS d, sum(answered) AS an, sum(taken) AS tk, sum(attacks) AS at, sum(attacks_passed) AS ap, uniqExact(day) AS nd, min(first) AS f, max(last) AS l "+
		"FROM outside_1d WHERE "+w+" AND src IN (SELECT src FROM outside_1d WHERE "+w+" GROUP BY src HAVING sum(denied) >= ? OR sum(attacks) > 0 OR "+known+" ORDER BY sum(attacks_passed) > 0 DESC, sum(attacks) > 0 DESC, "+known+" DESC, sum(denied) DESC, src LIMIT ?) GROUP BY src)) "+
		"WHERE at > 0 OR length(p) >= ? OR nt >= ? OR d >= ? OR "+known+" ORDER BY ap > 0 DESC, at > 0 DESC, d + at DESC, src LIMIT ?", args, func(scan func(...any) error) error {
		var a Attacker
		err := scan(&a.IP, &a.CC, &a.Org, &a.ASN, &a.Devids, &a.Signatures, &a.Ports, &a.OpenPorts, &a.Targets, &a.Denied, &a.Answered, &a.Taken, &a.Attacks, &a.Passed, &a.Days, &a.First, &a.Last, &total, &pool)
		a.First, a.Last = a.First.UTC(), a.Last.UTC()
		if i, ok := at[a.IP]; ok {
			g := guess[i]
			a.Fails, a.Users, a.Login, a.Days = g.Fails, g.Users, g.Login, max(a.Days, g.Days)
			if a.Last.Before(g.Last) {
				a.Last = g.Last
			}
			if g.First.Before(a.First) {
				a.First = g.First
			}
			for _, d := range g.Devids {
				if !slices.Contains(a.Devids, d) {
					a.Devids = append(a.Devids, d)
				}
			}
		}
		slices.Sort(a.Devids)
		seen[a.IP] = true
		list = append(list, a)
		return err
	})
	for _, g := range guess {
		if !seen[g.IP] { // güvenlik duvarının kendisine gelen trafik loglanmıyordur
			list = append(list, g)
			total++
		}
	}
	return list, total, pool >= attackerPool, err
}

// AttackerDay bir günün denemeleridir.
type AttackerDay struct {
	Day                               time.Time
	Denied, Attacks, Passed, Answered uint64
}

// AttackerTarget saldırganın denediği bir adres ve porttur.
type AttackerTarget struct {
	IP, Proto, Service string
	Port               uint16
	Denied, Answered   uint64
	Last               time.Time
}

// AttackerSig saldırganın tetiklediği bir imzadır.
type AttackerSig struct {
	Name, Severity string
	Count, Passed  uint64
}

// AttackerLogin saldırganın denediği bir hesaptır. Real: hesap bir yerden başarıyla giriş yapmış.
type AttackerLogin struct {
	Kind, User string
	Fail, OK   uint64
	Real       bool
	Last       time.Time
}

// AttackerDetail tek adresin ayrıntısıdır. Hedefler ham loglardan, son görüldüğü 3 günden okunur.
type AttackerDetail struct {
	Days    []AttackerDay
	Targets []AttackerTarget
	Sigs    []AttackerSig
	Logins  []AttackerLogin
}

// AttackerDetail tek adresin günlerini, hedeflerini, imzalarını ve denediği hesapları verir.
func (r *Reader) AttackerDetail(ctx context.Context, ip string, from, now time.Time, devids []string) (AttackerDetail, error) {
	var out AttackerDetail
	dev := ""
	with := func(a ...any) []any {
		if len(devids) > 0 {
			a = append(a, devids)
		}
		return a
	}
	if len(devids) > 0 {
		dev = " AND devid IN (?)"
	}
	var last time.Time
	err := r.scanAll(ctx, "saldırganın günleri", "SELECT day, sum(denied), sum(attacks), sum(attacks_passed), sum(answered), max(last) FROM outside_1d WHERE src = toIPv6(?) AND day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND day <= toDate(fromUnixTimestamp64Milli(?, 'UTC'))"+dev+" GROUP BY day ORDER BY day",
		with(ip, from.UnixMilli(), now.UnixMilli()), func(scan func(...any) error) error {
			var d AttackerDay
			err := scan(&d.Day, &d.Denied, &d.Attacks, &d.Passed, &d.Answered, &last)
			d.Day = utcDay(d.Day)
			out.Days = append(out.Days, d)
			return err
		})
	if err != nil {
		return out, err
	}
	if !last.IsZero() {
		err = r.scanAll(ctx, "saldırganın hedefleri", "SELECT "+ipText("dstip")+", dstport, if(proto = 6, 'tcp', 'udp'), toString(any(service)), countIf(action IN "+blockedActions+") AS d, countIf(action NOT IN "+blockedActions+" AND rcvdbyte > if(proto = 6, 200, 0)) AS a, max(ts) FROM logs "+
			"PREWHERE srcip = toIPv6(?) WHERE type = 'traffic' AND proto IN (6, 17) AND dstport != 0 AND "+tsRange+dev+" GROUP BY dstip, dstport, proto ORDER BY a > 0 DESC, d + a DESC, dstport, dstip LIMIT 50",
			with(ip, last.Add(-attackerSpan).UnixMilli(), last.Add(time.Second).UnixMilli()), func(scan func(...any) error) error {
				var t AttackerTarget
				err := scan(&t.IP, &t.Port, &t.Proto, &t.Service, &t.Denied, &t.Answered, &t.Last)
				t.Last = t.Last.UTC()
				out.Targets = append(out.Targets, t)
				return err
			})
		if err != nil {
			return out, err
		}
	}
	span := "hour >= toStartOfHour(fromUnixTimestamp64Milli(?, 'UTC')) AND hour <= fromUnixTimestamp64Milli(?, 'UTC')"
	err = r.scanAll(ctx, "saldırganın imzaları", "SELECT signature, toString(any(severity)), sum(cnt) AS n, sumIf(cnt, action IN ('detected','passthrough','pass','pass_session','monitored','accept','allowed','permit')) FROM threats_1h WHERE srcip = toIPv6(?) AND subtype IN "+attackSubtypes+" AND "+span+dev+" GROUP BY signature ORDER BY n DESC, signature LIMIT 30",
		with(ip, from.UnixMilli(), now.UnixMilli()), func(scan func(...any) error) error {
			var s AttackerSig
			err := scan(&s.Name, &s.Severity, &s.Count, &s.Passed)
			out.Sigs = append(out.Sigs, s)
			return err
		})
	if err != nil {
		return out, err
	}
	err = r.scanAll(ctx, "saldırganın hesapları", "SELECT kind, usr, sum(fail) AS f, sum(greatest(ok, web)) AS o, usr IN (SELECT usr FROM logins_1h WHERE ok + web > 0), greatest(max(last_fail), max(last_ok)) FROM logins_1h WHERE src = toIPv6(?) AND "+span+dev+" GROUP BY kind, usr ORDER BY o > 0 DESC, f DESC, usr LIMIT 50",
		with(ip, from.UnixMilli(), now.UnixMilli()), func(scan func(...any) error) error {
			var l AttackerLogin
			err := scan(&l.Kind, &l.User, &l.Fail, &l.OK, &l.Real, &l.Last)
			l.Last = l.Last.UTC()
			out.Logins = append(out.Logins, l)
			return err
		})
	return out, err
}
