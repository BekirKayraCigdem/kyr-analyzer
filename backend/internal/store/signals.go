package store

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// Signal güvenlik dedektörlerinin ortak satırıdır; Target, Extra ve Value'nun anlamı sorguya göredir.
type Signal struct {
	Devid, Entity, Target, Extra string
	Count, Passed, Distinct      uint64
	Value                        float64
}

// passedActions güvenlik modülünün tehdidi görüp geçirdiği eylemlerdir. Bilinmeyen eylem geçmiş sayılmaz.
const passedActions = `('detected','passthrough','pass','pass_session','monitored','accept','allowed','permit')`

// attackSubtypes gerçek saldırı üreten UTM modülleridir (web süzgeci ve uygulama denetimi hariç).
const attackSubtypes = `('ips','virus','anomaly','waf')`

// notBrowsing web, DNS ve uygulama kayıtlarının yalnız engellenenlerini tutar: "log-all-url" açıkken izin
// verilen her sayfa ziyareti de utm kaydıdır, tehdit değildir. threatCond panelin tehdit tanımıdır.
const (
	notBrowsing = "NOT (subtype IN ('webfilter','dns','app-ctrl') AND action IN ('passthrough','pass','monitored','accept','allowed','permit'))"
	threatCond  = "(type = 'utm' AND " + notBrowsing + ")"
	// attackCond gerçek saldırıdır; threatCond'un kalanı politika gereği engellenen kullanımdır.
	attackCond = "(type = 'utm' AND subtype IN " + attackSubtypes + ")"
)

// threatKind güvenlik kaydı türünün (query.Threats*) alt tür koşuludur; boş tür hepsidir.
func threatKind(kind string) string {
	switch kind {
	case query.ThreatsAttack:
		return "subtype IN " + attackSubtypes
	case query.ThreatsPolicy:
		return "(subtype NOT IN " + attackSubtypes + " AND " + notBrowsing + ")"
	}
	return notBrowsing
}

func ipText(col string) string { return "replaceOne(toString(" + col + "), '::ffff:', '')" }

func ipRange(col, lo, hi string) string {
	return "(" + col + " >= toIPv6('" + lo + "') AND " + col + " <= toIPv6('" + hi + "'))"
}

// privateIP sütunun yerel ağ adresi olduğunu sınar.
func privateIP(col string) string {
	return "(" + strings.Join([]string{
		ipRange(col, "::ffff:10.0.0.0", "::ffff:10.255.255.255"), ipRange(col, "::ffff:172.16.0.0", "::ffff:172.31.255.255"),
		ipRange(col, "::ffff:192.168.0.0", "::ffff:192.168.255.255"), ipRange(col, "fc00::", "fdff:ffff:ffff:ffff:ffff:ffff:ffff:ffff"),
	}, " OR ") + ")"
}

// publicIP yerel, boş, geri döngü, bağlantı yerel ve çoklu yayın adreslerini dışlar.
func publicIP(col string) string {
	return "NOT (" + strings.Join([]string{
		privateIP(col), ipRange(col, "::", "::1"), ipRange(col, "::ffff:0.0.0.0", "::ffff:0.255.255.255"), ipRange(col, "::ffff:127.0.0.0", "::ffff:127.255.255.255"),
		ipRange(col, "::ffff:169.254.0.0", "::ffff:169.254.255.255"), ipRange(col, "::ffff:224.0.0.0", "::ffff:255.255.255.255"),
		col + " >= toIPv6('fe80::')",
	}, " OR ") + ")"
}

func (r *Reader) signals(ctx context.Context, what, sql string, args ...any) ([]Signal, error) {
	rows, err := r.conn.Query(ctx, sql, args...)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", what, err)
	}
	defer rows.Close()
	var out []Signal
	for rows.Next() {
		var s Signal
		if err := rows.Scan(&s.Devid, &s.Entity, &s.Target, &s.Extra, &s.Count, &s.Passed, &s.Distinct, &s.Value); err != nil {
			return nil, fmt.Errorf("%s tarama: %w", what, err)
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

// Compromised botnet/C2 bağlantısı deneyen ya da zararlı dosyası engellenmeyen yerel adreslerdir.
// Target: hedef, Extra: imza, Value: botnet olayı sayısı.
func (r *Reader) Compromised(ctx context.Context, from, to time.Time) ([]Signal, error) {
	const bot = "(extra['botnetdomain'] != '' OR extra['botnetip'] != '' OR appcat = 'Botnet' OR positionCaseInsensitive(attack, 'botnet') > 0)"
	sig := "if(extra['botnetdomain'] != '', extra['botnetdomain'], " + threatDims["signature"].rawExpr + ")"
	return r.signals(ctx, "ele geçirilmiş cihazlar", "SELECT devid, "+ipText("srcip")+", any("+ipText("dstip")+"), any("+sig+"), count() AS n, countIf(action IN "+passedActions+
		"), uniqExact(dstip), toFloat64(countIf("+bot+")) FROM logs WHERE type = 'utm' AND "+tsRange+" AND "+privateIP("srcip")+
		" AND ("+bot+" OR (subtype = 'virus' AND action IN "+passedActions+")) GROUP BY devid, srcip ORDER BY n DESC LIMIT 50", from.UnixMilli(), to.UnixMilli())
}

// UnblockedThreats yüksek/kritik önemde olup engellenmeyen tehditlerdir. Target: örnek hedef,
// Extra: örnek kaynak, Value: 1 ise kritik.
func (r *Reader) UnblockedThreats(ctx context.Context, from, to time.Time) ([]Signal, error) {
	return r.signals(ctx, "engellenmeyen tehditler", "SELECT devid, "+threatDims["signature"].rawExpr+" AS s, any("+ipText("dstip")+"), any("+ipText("srcip")+
		"), count() AS n, count(), uniqExact(dstip), toFloat64(max(severity = 'critical')) FROM logs WHERE type = 'utm' AND subtype IN "+attackSubtypes+" AND "+tsRange+
		" AND (severity IN ('high', 'critical') OR subtype = 'virus') AND action IN "+passedActions+" AND s != '' GROUP BY devid, s ORDER BY n DESC LIMIT 50", from.UnixMilli(), to.UnixMilli())
}

// LateralMoves yönetim/dosya paylaşım portlarından en az min farklı yerel adrese bağlanan yerel
// kaynaklardır. Target: örnek hedef, Extra: portlar.
func (r *Reader) LateralMoves(ctx context.Context, from, to time.Time, min int) ([]Signal, error) {
	return r.signals(ctx, "yanal hareket", "SELECT devid, "+ipText("srcip")+", any("+ipText("dstip")+"), arrayStringConcat(arrayMap(x -> toString(x), arraySort(groupUniqArray(dstport))), ', '), "+
		"count(), countIf(action NOT IN "+blockedActions+"), uniqExact(dstip) AS n, toFloat64(0) FROM logs WHERE type = 'traffic' AND proto = 6 AND dstport IN (22, 23, 135, 139, 445, 3389, 5985, 5986) AND "+
		tsRange+" AND "+privateIP("srcip")+" AND "+privateIP("dstip")+" GROUP BY devid, srcip HAVING n >= ? ORDER BY n DESC LIMIT 50", from.UnixMilli(), to.UnixMilli(), min)
}

// lookupNames işi gereği uzun ve hep farklı ad sorgulayan hizmetlerdir: ters DNS, kara liste ve virüs koruma itibar sorguları.
const lookupNames = `(^|\\.)(arpa|spamhaus\\.(org|net)|spamcop\\.net|sorbs\\.net|surbl\\.org|uribl\\.com|barracudacentral\\.org|dnswl\\.org|senderbase\\.org|mcafee\\.com|trellix\\.com|sophosxl\\.net|e5\\.sk|trendmicro\\.com|kaspersky-labs\\.com|fortiguard\\.(com|net)|cymru\\.com)\\.?$`

// DNSTunnels tek alan adının altında çok sayıda uzun ve farklı ad sorgulayan kaynaklardır.
// Target: alan adı, Extra: örnek sorgu, Value: ortalama ad uzunluğu.
func (r *Reader) DNSTunnels(ctx context.Context, from, to time.Time, min int) ([]Signal, error) {
	return r.signals(ctx, "DNS tüneli", "SELECT devid, "+ipText("srcip")+", cutToFirstSignificantSubdomain(lower(extra['qname'])) AS dom, any(extra['qname']), count(), countIf(action NOT IN "+blockedActions+
		"), uniqExact(extra['qname']) AS n, avg(length(extra['qname'])) AS len FROM logs WHERE type = 'utm' AND subtype = 'dns' AND "+tsRange+
		" AND extra['qname'] != '' AND NOT match(lower(extra['qname']), '"+lookupNames+"') GROUP BY devid, srcip, dom HAVING dom != '' AND n >= ? AND len >= 45 ORDER BY n DESC LIMIT 50", from.UnixMilli(), to.UnixMilli(), min)
}

// ConfigChanges güvenliği etkileyen ayar değişiklikleridir. Entity: ayar yolu, Target: kullanıcılar,
// Extra: eylemler, Passed: silme sayısı.
func (r *Reader) ConfigChanges(ctx context.Context, from, to time.Time) ([]Signal, error) {
	return r.signals(ctx, "yapılandırma değişiklikleri", "SELECT devid, extra['cfgpath'] AS p, arrayStringConcat(arraySort(groupUniqArray(5)(user)), ', '), arrayStringConcat(arraySort(groupUniqArray(5)(toString(action))), ', '), "+
		"count() AS n, countIf(lower(action) = 'delete'), uniqExact(extra['cfgobj']), toFloat64(0) FROM logs WHERE type = 'event' AND subtype = 'system' AND "+tsRange+
		" AND (p IN ('system.admin', 'system.api-user', 'system.accprofile', 'system.interface', 'system.ha', 'firewall.policy', 'firewall.vip', 'vpn.ssl.settings', 'vpn.ipsec.phase1-interface', 'user.local', 'user.group') OR startsWith(p, 'log.'))"+
		" GROUP BY devid, p ORDER BY n DESC LIMIT 50", from.UnixMilli(), to.UnixMilli())
}

const beaconCond = "type = 'traffic' AND logid != '0000000020' AND dstport NOT IN (0, 53, 123, 853) AND "

// Beacons düzenli aralıklarla aynı dış adrese bağlanan yerel kaynaklardır. Yalnız
// en çok iki yerel cihazın konuştuğu ve knownBefore'dan önce hiç görülmemiş hedefler sayılır:
// güncelleme ve izleme servisleri böyle elenir. Düzen, aralıkların %10-%80 diliminin ortancaya göre dar olmasıdır:
// birkaç kaçan bağlantı düzeni gizlemez. Target: hedef, Extra: port, Value: ortanca aralık (sn).
func (r *Reader) Beacons(ctx context.Context, from, to, knownBefore time.Time) ([]Signal, error) {
	cond := beaconCond + tsRange + " AND " + privateIP("srcip") + " AND " + publicIP("dstip")
	list, err := r.signals(ctx, "düzenli bağlantılar", `SELECT devid, src, dst, port, n, passed, toUInt64(1), mean FROM (
		SELECT devid, `+ipText("srcip")+` AS src, `+ipText("dstip")+` AS dst, toString(dstport) AS port, count() AS n, countIf(action NOT IN `+blockedActions+`) AS passed,
			arrayReduce('quantilesExact(0.1, 0.5, 0.8)', arrayPopFront(arrayDifference(arraySort(groupArray(toUnixTimestamp64Milli(ts)))))) AS q,
			q[2] / 1000 AS mean, (q[3] - q[1]) / 1000 AS spread
		FROM logs WHERE `+cond+` AND (devid, srcip, dstip, dstport) IN (
			SELECT devid, srcip, dstip, dstport FROM logs WHERE `+cond+` GROUP BY devid, srcip, dstip, dstport HAVING count() BETWEEN 12 AND 400)
		GROUP BY devid, srcip, dstip, dstport) WHERE mean BETWEEN 30 AND 900 AND spread <= 0.4 * mean ORDER BY n DESC LIMIT 200`,
		from.UnixMilli(), to.UnixMilli(), from.UnixMilli(), to.UnixMilli())
	if err != nil || len(list) == 0 {
		return nil, err
	}
	dsts := make([]string, 0, len(list))
	for _, s := range list {
		dsts = append(dsts, s.Target)
	}
	known := map[string]bool{}
	in := " IN (SELECT arrayJoin(arrayMap(x -> toIPv6(x), ?)))"
	for _, q := range []struct {
		sql  string
		args []any
	}{
		{"SELECT DISTINCT " + ipText("ip") + " FROM ips_1d WHERE side = 'dst' AND day < toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND ip" + in, []any{knownBefore.UnixMilli(), dsts}},
		{"SELECT " + ipText("dstip") + " FROM logs WHERE type = 'traffic' AND " + tsRange + " AND dstip" + in + " GROUP BY dstip HAVING uniqExact(srcip) > 2", []any{from.UnixMilli(), to.UnixMilli(), dsts}},
	} {
		rows, err := r.conn.Query(ctx, q.sql, q.args...)
		if err != nil {
			return nil, fmt.Errorf("bilinen hedefler: %w", err)
		}
		for rows.Next() {
			var ip string
			if err := rows.Scan(&ip); err != nil {
				rows.Close()
				return nil, err
			}
			known[ip] = true
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			return nil, err
		}
	}
	out := list[:0]
	for _, s := range list {
		if !known[s.Target] {
			out = append(out, s)
		}
	}
	return out, nil
}

// Outbreaks aynı zararlı yazılım ya da ağır saldırı imzasının birden çok yerel cihazda görülmesidir.
// Entity: imza, Target: cihazlar (en çok 20), Extra: modül, Passed: engellenmeyen kayıt, Distinct: cihaz sayısı.
func (r *Reader) Outbreaks(ctx context.Context, from, to time.Time, min int) ([]Signal, error) {
	return r.signals(ctx, "yayılan zararlı", "SELECT devid, "+threatDims["signature"].rawExpr+" AS s, arrayStringConcat(arraySort(groupUniqArray(20)("+ipText("srcip")+")), ', '), toString(any(subtype)), count(), countIf(action IN "+passedActions+
		"), uniqExact(srcip) AS n, toFloat64(0) FROM logs WHERE type = 'utm' AND "+tsRange+" AND "+privateIP("srcip")+" AND (subtype = 'virus' OR subtype = 'ips' AND severity IN ('high', 'critical')) AND s != '' GROUP BY devid, s HAVING n >= ? ORDER BY n DESC LIMIT 50",
		from.UnixMilli(), to.UnixMilli(), min)
}

// loginPorts parola soran servislerdir; internete açıksa en çok denenenler bunlardır.
const loginPorts = "(21, 22, 23, 1433, 3306, 3389, 5432, 5900, 5985, 5986)"

// ServiceGuess dışarıdan yayındaki bir giriş servisine art arda açılan kısa oturumlardır.
type ServiceGuess struct {
	Devid, Src, Dst string
	Port            uint16
	Sessions        uint64
	Days            uint64 // adresin pencereden önce görüldüğü gün sayısı (son 30 gün)
}

// ServiceGuesses güvenlik duvarının izin verdiği, oturum başına 30 KB'tan az veri taşıyan denemeleri sayar. Parola
// kaydı sunucuda kaldığından deneme yalnız bu ritimden anlaşılır. Oturumun ara ve kapanış kayıtları bir kez sayılır.
func (r *Reader) ServiceGuesses(ctx context.Context, from, to time.Time, min int) ([]ServiceGuess, error) {
	var out []ServiceGuess
	var ips []string
	err := r.scanAll(ctx, "servis denemeleri", "SELECT devid, "+ipText("srcip")+", "+ipText("dstip")+", dstport, uniqExact(sessionid, srcport) AS n FROM logs WHERE type = 'traffic' AND proto = 6 AND dstport IN "+loginPorts+
		" AND action NOT IN "+blockedActions+" AND "+tsRange+" AND "+publicIP("srcip")+" GROUP BY devid, srcip, dstip, dstport HAVING n >= ? AND sum(sentdelta + rcvddelta) < n * 30000 AND max(rcvdbyte) > 200 ORDER BY n DESC LIMIT 50",
		[]any{from.UnixMilli(), to.UnixMilli(), min}, func(scan func(...any) error) error {
			var g ServiceGuess
			err := scan(&g.Devid, &g.Src, &g.Dst, &g.Port, &g.Sessions)
			out, ips = append(out, g), append(ips, g.Src)
			return err
		})
	if err != nil || len(out) == 0 {
		return nil, err
	}
	days := map[string]uint64{}
	err = r.scanAll(ctx, "servis denemesi geçmişi", "SELECT "+ipText("ip")+", uniqExact(day) FROM ips_1d WHERE side = 'src' AND action NOT IN "+blockedActions+" AND day >= toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND day < toDate(fromUnixTimestamp64Milli(?, 'UTC')) AND ip IN (SELECT toIPv6(arrayJoin(?))) GROUP BY ip",
		[]any{to.Add(-30 * 24 * time.Hour).UnixMilli(), from.UnixMilli(), ips}, func(scan func(...any) error) error {
			var ip string
			var n uint64
			err := scan(&ip, &n)
			days[ip] = n
			return err
		})
	for i := range out {
		out[i].Days = days[out[i].Src]
	}
	return out, err
}

// WatchHits izleme listesindeki adres ve alan adlarıyla trafiktir. Entity: eşleşen değer, Target: karşı
// adres, Extra: out (yerelden listeye) | in, Passed: engellenmeyen sayısı.
func (r *Reader) WatchHits(ctx context.Context, from, to time.Time, nets []netip.Prefix, domains []string) ([]Signal, error) {
	var out []Signal
	if len(nets) > 0 {
		// Adresler ön ek uzunluğuna göre kümelenir: her satır, ağ başına değil uzunluk başına bir kez aranır.
		// Değerler ayrıştırılmış netip türünden yazılır, kullanıcı metni SQL'e girmez.
		sets := map[int][]string{}
		for _, p := range nets {
			bits := p.Bits()
			if p.Addr().Is4() {
				bits += 96
			}
			sets[bits] = append(sets[bits], "toIPv6('"+netip.AddrFrom16(p.Masked().Addr().As16()).String()+"')")
		}
		match := func(col string) string {
			var c []string
			for bits, set := range sets {
				x := col
				if bits < 128 {
					x = fmt.Sprintf("tupleElement(IPv6CIDRToRange(%s, %d), 1)", col, bits)
				}
				c = append(c, x+" IN ("+strings.Join(set, ", ")+")")
			}
			sort.Strings(c)
			return "(" + strings.Join(c, " OR ") + ")"
		}
		s, err := r.signals(ctx, "izleme listesi (IP)", "SELECT devid, "+ipText("if(o, dstip, srcip)")+" AS hit, any("+ipText("if(o, srcip, dstip)")+"), if(o, 'out', 'in'), count() AS n, countIf(action NOT IN "+blockedActions+
			"), uniqExact(if(o, srcip, dstip)), toFloat64(0) FROM (SELECT devid, srcip, dstip, action, "+match("dstip")+" AS o FROM logs WHERE type IN ('traffic', 'utm') AND "+tsRange+
			" AND (o OR "+match("srcip")+")) GROUP BY devid, hit, o ORDER BY n DESC LIMIT 100", from.UnixMilli(), to.UnixMilli())
		if err != nil {
			return nil, err
		}
		out = append(out, s...)
	}
	if len(domains) > 0 {
		s, err := r.signals(ctx, "izleme listesi (alan adı)", "SELECT devid, arrayFirst(d -> d IN (?), arrayMap(i -> arrayStringConcat(arraySlice(splitByChar('.', h), i), '.'), range(1, 1 + length(splitByChar('.', h))))) AS hit, any("+ipText("srcip")+"), 'out', count() AS n, countIf(action NOT IN "+blockedActions+
			"), uniqExact(srcip), toFloat64(0) FROM (SELECT devid, srcip, action, lower(if(hostname != '', hostname, extra['qname'])) AS h FROM logs WHERE type IN ('traffic', 'utm') AND "+tsRange+
			" AND h != '') WHERE hit != '' GROUP BY devid, hit ORDER BY n DESC LIMIT 100", domains, from.UnixMilli(), to.UnixMilli())
		if err != nil {
			return nil, err
		}
		out = append(out, s...)
	}
	return out, nil
}
