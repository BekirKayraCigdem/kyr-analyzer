package store

import (
	"context"
	"fmt"
	"net/netip"
	"sort"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/ext"

	"kyr-analyzer/backend/internal/query"
)

// Tek taramada ayrıntısı sorgulanan en çok eşleşme (sorgu metni sınırını aşmamak için).
const (
	maxIntelIPs   = 2000
	maxIntelHosts = 500
)

// IntelSeen listedeki bir adresin ya da alan adının özet tablolardaki izidir. Out: yerelden ona doğru,
// In: ondan gelen kayıtlar; Passed'ler engellenmeyenlerdir.
type IntelSeen struct {
	Value                        string
	Domain                       bool
	Out, OutPassed, In, InPassed uint64
	Bytes                        uint64
	Last                         time.Time // saat ya da gün başı
}

// IntelSeen aralıkta görülen dış adreslerden nets içinde olanları ve host'un tuttuğu alan adlarını özetlerden
// okur. Ağlar sorguyla birlikte geçici tablo olarak gider: milyonlarca adres istemciye taşınmaz. src Hour ya da Day'dir, f ona hizalanmıştır.
func (r *Reader) IntelSeen(ctx context.Context, f query.Filter, src query.Source, nets []netip.Prefix, host func(string) bool) ([]IntelSeen, error) {
	table, bucket, from, to := "ips_1h", "hour", "fromUnixTimestamp64Milli(?, 'UTC')", "fromUnixTimestamp64Milli(?, 'UTC')"
	if src == query.Day {
		table, bucket = "ips_1d", "day"
		from, to = "toDate("+from+")", "toDate("+to+")"
	}
	dev, args := "", []any{f.From.UnixMilli(), f.To.UnixMilli()}
	if len(f.Devids) > 0 {
		dev = " AND devid IN (?)"
		args = append(args, f.Devids)
	}
	by := map[string]*IntelSeen{}
	if len(nets) > 0 {
		if err := r.intelIPs(ctx, by, nets, table, bucket, bucket+" >= "+from+" AND "+bucket+" < "+to+dev, args); err != nil {
			return nil, err
		}
	}
	list := make([]IntelSeen, 0, len(by))
	for _, s := range by {
		list = append(list, *s)
	}
	if host != nil {
		h, err := r.conn.Query(ctx, "SELECT host, sum(cnt), sumIf(cnt, action NOT IN "+blockedActions+"), max(hour) FROM web_1h WHERE kind IN ('web', 'dns', 'app') AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < fromUnixTimestamp64Milli(?, 'UTC')"+
			dev+" GROUP BY host", args...)
		if err != nil {
			return nil, fmt.Errorf("tehdit listesi alan adları: %w", err)
		}
		defer h.Close()
		for h.Next() {
			s := IntelSeen{Domain: true}
			if err := h.Scan(&s.Value, &s.Out, &s.OutPassed, &s.Last); err != nil {
				return nil, fmt.Errorf("tehdit listesi alan adları tarama: %w", err)
			}
			if host(s.Value) {
				s.Last = s.Last.UTC()
				list = append(list, s)
			}
		}
		if err := h.Err(); err != nil {
			return nil, fmt.Errorf("tehdit listesi alan adları: %w", err)
		}
	}
	// Yerelden dışarıya olanlar, sonra engellenmeyen gelenler önce.
	sort.Slice(list, func(i, j int) bool {
		a, b := list[i], list[j]
		if a.OutPassed != b.OutPassed {
			return a.OutPassed > b.OutPassed
		}
		if a.Out != b.Out {
			return a.Out > b.Out
		}
		if a.InPassed != b.InPassed {
			return a.InPassed > b.InPassed
		}
		if a.In != b.In {
			return a.In > b.In
		}
		return a.Value < b.Value
	})
	return list, nil
}

func (r *Reader) intelIPs(ctx context.Context, by map[string]*IntelSeen, nets []netip.Prefix, table, bucket, where string, args []any) error {
	t, err := ext.NewTable("intel_nets", ext.Column("bits", "UInt8"), ext.Column("net", "IPv6"))
	if err != nil {
		return fmt.Errorf("tehdit listesi tablosu: %w", err)
	}
	lens := map[int]bool{}
	for _, p := range nets {
		bits := p.Bits()
		if p.Addr().Is4() {
			bits += 96
		}
		lens[bits] = true
		if err := t.Append(uint8(bits), netip.AddrFrom16(p.Masked().Addr().As16())); err != nil {
			return fmt.Errorf("tehdit listesi tablosu: %w", err)
		}
	}
	// Ön ek uzunluğu başına tek arama: her satır, ağ sayısı kadar değil uzunluk sayısı kadar denenir.
	var match []string
	for bits := range lens {
		x := "ip"
		if bits < 128 {
			x = fmt.Sprintf("tupleElement(IPv6CIDRToRange(ip, %d), 1)", bits)
		}
		match = append(match, fmt.Sprintf("%s IN (SELECT net FROM intel_nets WHERE bits = %d)", x, bits))
	}
	sort.Strings(match)
	rows, err := r.conn.Query(clickhouse.Context(ctx, clickhouse.WithExternalTable(t)), "SELECT "+ipText("ip")+" AS a, toUInt8(side = 'dst'), sum(cnt), sumIf(cnt, action NOT IN "+blockedActions+"), sum(sent_bytes) + sum(rcvd_bytes), toDateTime(max("+bucket+"), 'UTC') FROM "+table+
		" WHERE "+where+" AND ("+strings.Join(match, " OR ")+") AND "+publicIP("ip")+" GROUP BY ip, side", args...)
	if err != nil {
		return fmt.Errorf("tehdit listesi adresleri: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		var out uint8
		var n, passed, b uint64
		var last time.Time
		if err := rows.Scan(&a, &out, &n, &passed, &b, &last); err != nil {
			return fmt.Errorf("tehdit listesi adresleri tarama: %w", err)
		}
		s := by[a]
		if s == nil {
			s = &IntelSeen{Value: a}
			by[a] = s
		}
		if out == 1 {
			s.Out, s.OutPassed = n, passed
		} else {
			s.In, s.InPassed = n, passed
		}
		s.Bytes += b
		if last.After(s.Last) {
			s.Last = last.UTC()
		}
	}
	if err := rows.Err(); err != nil {
		return fmt.Errorf("tehdit listesi adresleri: %w", err)
	}
	return nil
}

// IntelContact listedeki bir değerle konuşan adrestir. Out: Host ona bağlandı, değilse o Host'a bağlandı.
// Sayılar kayıt değil oturumdur: aynı oturumun trafik, uygulama ve web süzgeci kayıtları bir kez sayılır ve
// herhangi biri engel diyorsa oturum engellenmiştir. Real, saat eşitleme (NTP) ve ping dışındaki oturumlardır;
// gelen bağlantıda Host'un yanıt vermiş olması da gerekir.
type IntelContact struct {
	Devid, Host, User, Value string
	Domain, Out              bool
	Sessions, Passed, Real   uint64
	Services                 string
	Last                     time.Time
}

// Weak bağlantının kanıt sayılmayacağını söyler: yalnız NTP ya da ping (ortak zaman sunucusu havuzları listeli
// ağlarda da olabilir) ya da internetteki bir tarayıcının yanıtsız kalan paketi.
func (c IntelContact) Weak() bool { return !c.Domain && c.Real == 0 }

const (
	intelBlocked = "(action IN " + blockedActions + " OR extra['utmaction'] IN ('block', 'blocked', 'reset'))"
	intelWeak    = "(proto IN (1, 58) OR dstport = 123)"
	intelService = "multiIf(proto IN (1, 58), 'PING', dstport = 123, 'NTP', concat(toString(dstport), if(proto = 17, '/UDP', '/TCP')))"
	// intelSilent: trafik kaydı var ama karşılık yok. TCP'de 200 bayta kadarı yalnız el sıkışmadır (bkz. exposed_1d).
	// IPsec kapısı (UDP 500/4500) soran herkese birkaç paketle yanıt verir; kurulan tünel bundan çok veri taşır.
	intelSilent  = "(countIf(type = 'traffic') > 0 AND countIf(type = 'traffic' AND rcvdbyte > multiIf(proto = 6, 200, proto = 17 AND dstport IN (500, 4500), 10000, 0)) = 0)"
	intelOuter   = "any(u), count() AS n, countIf(b = 0) AS passed, countIf(w = 0), arrayStringConcat(arraySort(arraySlice(arrayDistinct(arrayFlatten(groupArray(20)(svc))), 1, 4)), ', '), max(last)"
	intelSession = "anyIf(user, user != '') AS u, max(" + intelBlocked + ") AS b, max(" + intelWeak + ") AS w, groupUniqArrayIf(2)(" + intelService + ", proto IN (1, 6, 17, 58)) AS svc, max(ts) AS last"
)

// IntelContacts aralıkta listedekilerle konuşan adresleri ham loglardan verir. inbound değilse yalnız
// yerelden dışarıya olanlar alınır. Engellenen gelen bağlantılar hiç alınmaz: internetteki taramalar güvenlik
// duvarında zaten durmuştur.
func (r *Reader) IntelContacts(ctx context.Context, f query.Filter, nets []netip.Prefix, host func(string) bool, inbound bool) ([]IntelContact, error) {
	seen, err := r.IntelSeen(ctx, query.Snap(f, query.Hour), query.Hour, nets, host)
	if err != nil {
		return nil, err
	}
	var set, hosts []string
	for _, s := range seen {
		switch {
		case s.Domain:
			if len(hosts) < maxIntelHosts {
				hosts = append(hosts, s.Value)
			}
		case (s.Out > 0 || inbound && s.InPassed > 0) && len(set) < maxIntelIPs:
			// Metin netip türünden gelir, kullanıcı girdisi SQL'e girmez.
			set = append(set, "toIPv6('"+s.Value+"')")
		}
	}
	dev, args := "", []any{f.From.UnixMilli(), f.To.UnixMilli()}
	if len(f.Devids) > 0 {
		dev = " AND devid IN (?)"
		args = append(args, f.Devids)
	}
	var out []IntelContact
	read := func(domain bool, sql string, args ...any) error {
		rows, err := r.conn.Query(ctx, sql, args...)
		if err != nil {
			return fmt.Errorf("tehdit listesi bağlantıları: %w", err)
		}
		defer rows.Close()
		for rows.Next() {
			c := IntelContact{Domain: domain}
			var o uint8
			if err := rows.Scan(&c.Devid, &c.Host, &c.Value, &o, &c.User, &c.Sessions, &c.Passed, &c.Real, &c.Services, &c.Last); err != nil {
				return fmt.Errorf("tehdit listesi bağlantıları tarama: %w", err)
			}
			c.Out, c.Last = o == 1, c.Last.UTC()
			out = append(out, c)
		}
		return rows.Err()
	}
	if len(set) > 0 {
		in := " IN (" + strings.Join(set, ", ") + ")"
		cond := "dstip" + in
		if inbound {
			cond = "(" + cond + " OR srcip" + in + ")"
		}
		if err := read(false, "SELECT devid, "+ipText("if(o, srcip, dstip)")+" AS host, "+ipText("if(o, dstip, srcip)")+" AS hit, toUInt8(o), "+strings.Replace(intelOuter, "countIf(w = 0)", "countIf(w = 0 AND (o OR NOT silent))", 1)+
			" FROM (SELECT devid, srcip, dstip, dstip"+in+" AS o, "+intelSession+", "+intelSilent+" AS silent FROM logs WHERE type IN ('traffic', 'utm') AND "+tsRange+dev+" AND "+cond+
			" GROUP BY devid, srcip, dstip, sessionid) GROUP BY devid, host, hit, o HAVING o OR passed > 0 ORDER BY passed DESC, n DESC LIMIT 5000", args...); err != nil {
			return nil, err
		}
	}
	if len(hosts) > 0 {
		if err := read(true, "SELECT devid, "+ipText("srcip")+" AS host, h, toUInt8(1), "+intelOuter+
			" FROM (SELECT devid, srcip, lower(if(hostname != '', hostname, extra['qname'])) AS h, "+intelSession+" FROM logs WHERE type = 'utm' AND "+tsRange+dev+
			" AND h IN (?) GROUP BY devid, srcip, h, sessionid) GROUP BY devid, host, h ORDER BY passed DESC, n DESC LIMIT 5000", append(args, hosts)...); err != nil {
			return nil, err
		}
	}
	return out, nil
}
