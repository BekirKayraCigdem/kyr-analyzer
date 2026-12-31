package store

import (
	"cmp"
	"context"
	"fmt"
	"net"
	"slices"
	"strconv"
	"time"
)

// ExposedService internetten ulaşılabilen bir servistir (exposed_1d, migration 0036). Sayılar istenen dönemden,
// First özetin tamamından gelir. Ports > 1: aynı sunucunun yanıt vermeyen çok sayıda portu tek satırda toplanmıştır.
type ExposedService struct {
	Devid, VD                            string
	Local                                bool // güvenlik duvarının kendi servisi
	IP                                   string
	Port                                 uint16
	Proto                                uint8
	Ports                                int
	Public                               []string // internetten görünen adres:port; en çok 5
	Services, Apps, Policies, Countries  []string // Policies: "numara|ad"
	Sessions, Answered, Sent, Rcvd, Srcs uint64
	Attacks, AttacksPassed               uint64
	Signatures                           []string
	First, Last                          time.Time
}

const (
	maxExposed = 5000
	// Bütün portları açık bir sunucu internet taramasında binlerce satır üretir; bundan çok yanıtsız portu olan toplanır.
	exposedSilent = 10
)

// Hassas servis grupları: internetten yanıt vermesi başlı başına risktir.
const (
	RiskRemote = "remote" // uzaktan yönetim
	RiskFiles  = "files"  // dosya paylaşımı
	RiskDB     = "db"     // veritabanı ve önbellek
)

var riskPorts = map[uint16]string{
	22: RiskRemote, 23: RiskRemote, 135: RiskRemote, 623: RiskRemote, 3389: RiskRemote, 5900: RiskRemote, 5901: RiskRemote, 5938: RiskRemote, 5985: RiskRemote, 5986: RiskRemote, 8291: RiskRemote, 10000: RiskRemote,
	21: RiskFiles, 69: RiskFiles, 111: RiskFiles, 137: RiskFiles, 138: RiskFiles, 139: RiskFiles, 445: RiskFiles, 873: RiskFiles, 2049: RiskFiles,
	389: RiskDB, 1433: RiskDB, 1434: RiskDB, 1521: RiskDB, 3306: RiskDB, 5432: RiskDB, 5984: RiskDB, 6379: RiskDB, 9200: RiskDB, 11211: RiskDB, 27017: RiskDB,
}

// PortRisk portun hassas servis grubudur; boş: değil. Arkadaki port verilir: 50022 → 22 yönlendirmesi de SSH'tır.
func PortRisk(port uint16) string { return riskPorts[port] }

// Exposed dönemde trafik geçen dışa açık servisleri ve cihaz başına ilk kaydın zamanını verir.
func (r *Reader) Exposed(ctx context.Context, from, now time.Time, devids []string) ([]ExposedService, map[string]time.Time, error) {
	dev, dargs := "", []any{}
	if len(devids) > 0 {
		dev, dargs = " AND devid IN (?)", []any{devids}
	}
	period := "day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND day <= toDate(fromUnixTimestamp64Milli(?, 'UTC'))" + dev
	args := append([]any{from.UnixMilli(), now.UnixMilli()}, dargs...)
	key := "devid, vd, local, srv, sport, proto"
	rows, err := r.conn.Query(ctx, "SELECT devid, vd, local, "+ipText("srv")+", sport, proto, groupUniqArray(5)((replaceOne(toString(pub), '::ffff:', ''), pport)), groupUniqArrayArray(5)(svcs), groupUniqArrayArray(5)(apps), "+
		"groupUniqArrayArray(5)(pols), groupUniqArrayArray(50)(ccs), sum(sessions) AS n, sum(answered) AS ok, sum(sent), sum(rcvd), uniqCombinedMerge(12)(srcs), min(first), max(last) "+
		"FROM exposed_1d WHERE sessions > 0 AND "+period+" GROUP BY "+key+" ORDER BY ok > 0 DESC, n DESC LIMIT ?", append(slices.Clone(args), maxExposed)...)
	if err != nil {
		return nil, nil, fmt.Errorf("dışa açık servisler: %w", err)
	}
	defer rows.Close()
	type svc struct {
		dev, vd, ip string
		port        uint16
		proto       uint8
	}
	type full struct {
		svc
		local bool
	}
	at, front := map[full]int{}, map[svc][]int{}
	var out []ExposedService
	for rows.Next() {
		var s ExposedService
		var local uint8
		var pub [][]any
		if err := rows.Scan(&s.Devid, &s.VD, &local, &s.IP, &s.Port, &s.Proto, &pub, &s.Services, &s.Apps, &s.Policies, &s.Countries, &s.Sessions, &s.Answered, &s.Sent, &s.Rcvd, &s.Srcs, &s.First, &s.Last); err != nil {
			return nil, nil, fmt.Errorf("dışa açık servis tarama: %w", err)
		}
		s.Local, s.Ports, s.First, s.Last = local == 1, 1, s.First.UTC(), s.Last.UTC()
		i := len(out)
		at[full{svc{s.Devid, s.VD, s.IP, s.Port, s.Proto}, s.Local}] = i
		own := svc{s.Devid, s.VD, s.IP, s.Port, s.Proto}
		front[own] = append(front[own], i)
		for _, p := range pub {
			ip, _ := p[0].(string)
			port, _ := p[1].(uint16)
			s.Public = append(s.Public, net.JoinHostPort(ip, strconv.Itoa(int(port))))
			if k := (svc{s.Devid, s.VD, ip, port, s.Proto}); k != own {
				front[k] = append(front[k], i)
			}
		}
		for _, l := range [][]string{s.Public, s.Services, s.Apps, s.Policies, s.Countries} {
			slices.Sort(l)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		return nil, nil, err
	}

	first, err := r.conn.Query(ctx, "SELECT devid, vd, local, "+ipText("srv")+", sport, proto, min(first) FROM exposed_1d WHERE sessions > 0"+dev+" GROUP BY "+key, dargs...)
	if err != nil {
		return nil, nil, fmt.Errorf("dışa açık servis ilk görülme: %w", err)
	}
	defer first.Close()
	for first.Next() {
		var k full
		var local uint8
		var t time.Time
		if err := first.Scan(&k.dev, &k.vd, &local, &k.ip, &k.port, &k.proto, &t); err != nil {
			return nil, nil, err
		}
		k.local = local == 1
		if i, ok := at[k]; ok {
			out[i].First = t.UTC()
		}
	}
	if err := first.Err(); err != nil {
		return nil, nil, err
	}

	// Saldırı kaydı hedefi dış ya da iç adresle yazabilir; ikisi de aranır.
	att, err := r.conn.Query(ctx, "SELECT devid, vd, "+ipText("srv")+", sport, proto, sum(attacks) AS n, sum(attacks_passed), groupUniqArrayArray(5)(sigs) FROM exposed_1d WHERE attacks > 0 AND "+period+" GROUP BY devid, vd, srv, sport, proto", args...)
	if err != nil {
		return nil, nil, fmt.Errorf("dışa açık servis saldırıları: %w", err)
	}
	defer att.Close()
	for att.Next() {
		var k svc
		var n, passed uint64
		var sigs []string
		if err := att.Scan(&k.dev, &k.vd, &k.ip, &k.port, &k.proto, &n, &passed, &sigs); err != nil {
			return nil, nil, err
		}
		for _, i := range front[k] {
			s := &out[i]
			s.Attacks, s.AttacksPassed = s.Attacks+n, s.AttacksPassed+passed
			for _, x := range sigs {
				if len(s.Signatures) < 5 && !slices.Contains(s.Signatures, x) {
					s.Signatures = append(s.Signatures, x)
				}
			}
			slices.Sort(s.Signatures)
		}
	}
	if err := att.Err(); err != nil {
		return nil, nil, err
	}

	since := map[string]time.Time{}
	dv, err := r.conn.Query(ctx, "SELECT devid, min(f) FROM (SELECT devid, min(first) AS f FROM policies_1d WHERE 1"+dev+" GROUP BY devid UNION ALL SELECT devid, min(first) AS f FROM exposed_1d WHERE 1"+dev+" GROUP BY devid) GROUP BY devid", append(slices.Clone(dargs), dargs...)...)
	if err != nil {
		return nil, nil, fmt.Errorf("cihaz geçmişi: %w", err)
	}
	defer dv.Close()
	for dv.Next() {
		var id string
		var t time.Time
		if err := dv.Scan(&id, &t); err != nil {
			return nil, nil, err
		}
		since[id] = t.UTC()
	}
	return mergeSilent(out), since, dv.Err()
}

// mergeSilent sunucunun yanıt vermeyen ve saldırı görmeyen portlarını, sayıları exposedSilent'ı aşarsa tek satırda toplar.
func mergeSilent(list []ExposedService) []ExposedService {
	type host struct {
		dev, vd, ip string
		local       bool
	}
	key := func(s ExposedService) host { return host{s.Devid, s.VD, s.IP, s.Local} }
	silent := func(s ExposedService) bool { return s.Answered == 0 && s.Attacks == 0 }
	n := map[host]int{}
	for _, s := range list {
		if silent(s) {
			n[key(s)]++
		}
	}
	at := map[host]int{}
	out := make([]ExposedService, 0, len(list))
	for _, s := range list {
		k := key(s)
		if !silent(s) || n[k] <= exposedSilent {
			out = append(out, s)
			continue
		}
		i, ok := at[k]
		if !ok {
			at[k] = len(out)
			s.Ports, s.Port, s.Proto, s.Public, s.Services, s.Apps = n[k], 0, 0, nil, nil, nil
			out = append(out, s)
			continue
		}
		m := &out[i]
		m.Sessions, m.Sent, m.Rcvd, m.Srcs = m.Sessions+s.Sessions, m.Sent+s.Sent, m.Rcvd+s.Rcvd, max(m.Srcs, s.Srcs)
		m.Countries, m.Policies = mergeSet(m.Countries, s.Countries, 50), mergeSet(m.Policies, s.Policies, 5)
		if s.First.Before(m.First) {
			m.First = s.First
		}
		if s.Last.After(m.Last) {
			m.Last = s.Last
		}
	}
	return out
}

func mergeSet[T cmp.Ordered](a, b []T, limit int) []T {
	out := slices.Compact(slices.Sorted(slices.Values(append(slices.Clone(a), b...))))
	return out[:min(len(out), limit)]
}

// NewExposed pencerede ilk kez internete yanıt veren servislerdir (Value: "adres:port" ya da "adres:port/udp",
// Extra: hassas servis grubu). Bir sunucuda bir anda çok port açıldıysa tek satır ve yalnız adres gelir.
func (r *Reader) NewExposed(ctx context.Context, baseFrom, from, to time.Time) ([]Fresh, error) {
	rows, err := r.conn.Query(ctx, "SELECT devid, "+ipText("srv")+" AS ip, sport, proto, sum(answered) AS n, min(first_ok) AS f FROM exposed_1d WHERE sessions > 0 "+
		"AND day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) GROUP BY devid, srv, sport, proto HAVING f >= fromUnixTimestamp64Milli(?, 'UTC') AND f < fromUnixTimestamp64Milli(?, 'UTC') ORDER BY devid, ip, sport, proto LIMIT 5000",
		baseFrom.UnixMilli(), from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("yeni açılan servisler: %w", err)
	}
	defer rows.Close()
	type host struct{ dev, ip string }
	by := map[host][]Fresh{}
	var order []host
	for rows.Next() {
		var h host
		var port uint16
		var proto uint8
		var n uint64
		var t time.Time
		if err := rows.Scan(&h.dev, &h.ip, &port, &proto, &n, &t); err != nil {
			return nil, err
		}
		v := net.JoinHostPort(h.ip, strconv.Itoa(int(port)))
		if proto == 17 {
			v += "/udp"
		}
		if by[h] == nil {
			order = append(order, h)
		}
		by[h] = append(by[h], Fresh{Devid: h.dev, Value: v, Extra: PortRisk(port), Count: n})
	}
	var out []Fresh
	for _, h := range order {
		l := by[h]
		if len(l) > 5 {
			m := Fresh{Devid: h.dev, Value: h.ip}
			for _, f := range l {
				m.Count += f.Count
				if m.Extra == "" {
					m.Extra = f.Extra
				}
			}
			l = []Fresh{m}
		}
		out = append(out, l...)
	}
	return out[:min(len(out), 100)], rows.Err()
}
