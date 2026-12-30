package store

import (
	"context"
	"fmt"
	"net/netip"
	"strings"
	"time"
)

// TraitDays HostTraits'in baktığı gün sayısıdır.
const TraitDays = 7

// HostTraits yerel bir adresin alışılmış davranışıdır.
type HostTraits struct {
	Targets             []uint64 // son TraitDays 24 saatlik dilimde yönetim portlarından yoklanan yerel cihaz; [0] en yenisi
	Kerberos, LDAP, DNS uint64   // son 24 saatte bu servise bağlanıp yanıt alan yerel cihaz
}

// HostTraits adreslerin günlük davranışını ham loglardan okur.
func (r *Reader) HostTraits(ctx context.Context, ips []string, now time.Time) (map[string]HostTraits, error) {
	out := map[string]HostTraits{}
	var set []string
	for _, s := range ips {
		if a, err := netip.ParseAddr(s); err == nil && a.Zone() == "" {
			set = append(set, "toIPv6('"+a.String()+"')")
		}
	}
	if len(set) == 0 {
		return out, nil
	}
	in := " IN (" + strings.Join(set, ", ") + ")"
	end := now.UnixMilli()
	const day = 24 * time.Hour
	rows, err := r.conn.Query(ctx, "SELECT "+ipText("srcip")+" AS a, toUInt8(least(intDiv(? - toUnixTimestamp64Milli(ts), 86400000), 6)) AS d, uniqExact(dstip) FROM logs "+
		"WHERE type = 'traffic' AND proto = 6 AND dstport IN (22, 23, 135, 139, 445, 3389, 5985, 5986) AND "+tsRange+" AND srcip"+in+" AND "+privateIP("dstip")+" GROUP BY a, d",
		end, now.Add(-TraitDays*day).UnixMilli(), end)
	if err != nil {
		return nil, fmt.Errorf("cihaz davranışı: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var a string
		var d uint8
		var n uint64
		if err := rows.Scan(&a, &d, &n); err != nil {
			return nil, fmt.Errorf("cihaz davranışı tarama: %w", err)
		}
		t := out[a]
		if t.Targets == nil {
			t.Targets = make([]uint64, TraitDays)
		}
		t.Targets[d] = n
		out[a] = t
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("cihaz davranışı: %w", err)
	}
	// Kapalı porta gelen RST de birkaç bayt taşır; gerçek yanıt daha büyüktür.
	served, err := r.conn.Query(ctx, "SELECT "+ipText("dstip")+" AS a, uniqExactIf(srcip, dstport = 88 AND rcvdbyte > 200), uniqExactIf(srcip, dstport IN (389, 636, 3268, 3269) AND rcvdbyte > 200), uniqExactIf(srcip, dstport = 53 AND rcvdbyte > 0) FROM logs "+
		"WHERE type = 'traffic' AND dstport IN (53, 88, 389, 636, 3268, 3269) AND action NOT IN "+blockedActions+" AND "+tsRange+" AND dstip"+in+" AND "+privateIP("srcip")+" GROUP BY a", now.Add(-day).UnixMilli(), end)
	if err != nil {
		return nil, fmt.Errorf("sunucu istemcileri: %w", err)
	}
	defer served.Close()
	for served.Next() {
		var a string
		var k, l, d uint64
		if err := served.Scan(&a, &k, &l, &d); err != nil {
			return nil, fmt.Errorf("sunucu istemcileri tarama: %w", err)
		}
		t := out[a]
		t.Kerberos, t.LDAP, t.DNS = k, l, d
		out[a] = t
	}
	return out, served.Err()
}
