package store

import (
	"context"
	"fmt"
	"net/netip"
	"time"

	"kyr-analyzer/backend/internal/query"
)

// ThreatTotals saldırı olaylarının dönem toplamlarıdır.
type ThreatTotals struct{ Events, Passed, Sources, Targets uint64 }

// ThreatFlow bir kaynaktan bir hedefe aynı önemdeki saldırıların özetidir.
type ThreatFlow struct {
	Src, Dst, Signature, Severity string
	Signatures, Events, Passed    uint64
	Last                          time.Time
}

// ThreatIP bir adresin saldırılardaki payıdır.
type ThreatIP struct {
	IP                                          string
	Critical, High, Other, Passed, AsSrc, AsDst uint64
	Last                                        time.Time
}

// threatSource özet ya da ham kaynağın tablo adı, imza ifadesi, sayım ifadesi ve ek koşuludur.
func threatSource(f query.Filter, src query.Source) (table, sig, cnt, tcol, where string, args []any, err error) {
	if src != query.Raw {
		src = query.Hour
	}
	where, args, err = buildWhere(f, src, true)
	table, sig, cnt, tcol = "threats_1h", "signature", "cnt", "hour"
	if src == query.Raw {
		table, sig, cnt, tcol = "logs", threatDims["signature"].rawExpr, "toUInt64(1)", "toDateTime(ts, 'UTC')"
		where += " AND type = 'utm'"
	}
	where += " AND subtype IN " + attackSubtypes
	return
}

// Virüs kayıtlarında severity alanı yoktur; yüksek sayılır.
const threatSev = "multiIf(severity != '', toString(severity), subtype = 'virus', 'high', 'medium')"

// ThreatTotals saldırı modüllerinin (IPS, virüs, anomali, WAF) toplamlarıdır.
func (r *Reader) ThreatTotals(ctx context.Context, f query.Filter, src query.Source) (ThreatTotals, error) {
	var t ThreatTotals
	table, _, cnt, _, where, args, err := threatSource(f, src)
	if err != nil {
		return t, err
	}
	err = r.conn.QueryRow(ctx, "SELECT sum("+cnt+"), sumIf("+cnt+", action IN "+passedActions+"), uniqExactIf(srcip, srcip != "+emptyIP+"), uniqExactIf(dstip, dstip != "+emptyIP+") FROM "+table+" WHERE "+where, args...).
		Scan(&t.Events, &t.Passed, &t.Sources, &t.Targets)
	if err != nil {
		return t, fmt.Errorf("saldırı toplamları: %w", err)
	}
	return t, nil
}

// ThreatFlows en yüksek önem ve sayıdan başlayarak saldırgan → hedef eşleşmeleridir; passedOnly
// yalnız engellenmeyenleri verir.
func (r *Reader) ThreatFlows(ctx context.Context, f query.Filter, src query.Source, passedOnly bool, limit int) ([]ThreatFlow, error) {
	table, sig, cnt, tcol, where, args, err := threatSource(f, src)
	if err != nil {
		return nil, err
	}
	if passedOnly {
		where += " AND action IN " + passedActions
	}
	rows, err := r.conn.Query(ctx, "SELECT s, d, argMax(g, c), sev, uniqExact(g), sum(c) AS n, sum(p), max(l) FROM (SELECT srcip AS s, dstip AS d, "+sig+" AS g, "+threatSev+" AS sev, sum("+cnt+") AS c, sumIf("+cnt+
		", action IN "+passedActions+") AS p, max("+tcol+") AS l FROM "+table+" WHERE "+where+" GROUP BY s, d, g, sev) GROUP BY s, d, sev"+
		" ORDER BY transform(sev, ['critical', 'high', 'medium', 'low'], [4, 3, 2, 1], 0) DESC, n DESC, s, d LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("saldırı akışları: %w", err)
	}
	defer rows.Close()
	out := []ThreatFlow{}
	for rows.Next() {
		var x ThreatFlow
		var s, d netip.Addr
		if err := rows.Scan(&s, &d, &x.Signature, &x.Severity, &x.Signatures, &x.Events, &x.Passed, &x.Last); err != nil {
			return nil, fmt.Errorf("saldırı akışı tarama: %w", err)
		}
		x.Src, x.Dst, x.Last = ipString(s), ipString(d), x.Last.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// ThreatUser tehdit kaydı olan bir kullanıcının (adı yoksa yerel adresin) özetidir.
type ThreatUser struct {
	Key                             string
	Events, Blocked, Passed, Severe uint64
	Signature                       string // en sık tehdit
	Signatures                      uint64
	Last                            time.Time
	IPs                             []string
}

// ThreatUsers f.Threats türündeki güvenlik kayıtlarını kullanıcıya göre toplar. Adı bilinmeyen dış adresler
// kullanıcı değildir, sayılmaz.
func (r *Reader) ThreatUsers(ctx context.Context, f query.Filter, src query.Source, limit int) ([]ThreatUser, error) {
	if limit < 1 || limit > 100 {
		return nil, &query.Error{Msg: "limit 1 ile 100 arasında olmalı"}
	}
	if src != query.Raw {
		src = query.Hour
	}
	kind := threatKind(f.Threats)
	f.Threats = "" // özet tabloda type kolonu yoktur
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return nil, err
	}
	where += " AND " + kind
	table, usr, sig, cnt, last := "threat_users_1h", "user", "signature", "cnt", "hour"
	if src == query.Raw {
		table, usr, sig, cnt, last = "logs", rawUser, threatDims["signature"].rawExpr, "toUInt64(1)", "toDateTime(ts, 'UTC')"
		where += " AND type = 'utm'"
	}
	rows, err := r.conn.Query(ctx, "SELECT if(u != '', u, "+ipText("srcip")+") AS k, sum(c) AS n, sumIf(c, action IN "+blockedActions+"), sumIf(c, action IN "+passedActions+"), sumIf(c, sev IN ('critical', 'high')), "+
		"arrayElement(topKWeightedIf(1)(g, c, g != ''), 1), uniqIf(g, g != ''), max(l), groupUniqArray(3)("+ipText("srcip")+") FROM (SELECT "+usr+" AS u, srcip, action, toString(severity) AS sev, toString("+sig+") AS g, "+cnt+" AS c, "+last+" AS l FROM "+table+
		" WHERE "+where+") WHERE u != '' OR "+privateIP("srcip")+" GROUP BY k ORDER BY n DESC, k LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("tehdit kullanıcıları: %w", err)
	}
	defer rows.Close()
	out := []ThreatUser{}
	for rows.Next() {
		var x ThreatUser
		if err := rows.Scan(&x.Key, &x.Events, &x.Blocked, &x.Passed, &x.Severe, &x.Signature, &x.Signatures, &x.Last, &x.IPs); err != nil {
			return nil, fmt.Errorf("tehdit kullanıcısı tarama: %w", err)
		}
		x.Last = x.Last.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}

// ThreatIPs saldırılarda en çok geçen adreslerdir (kaynak ve hedef birlikte).
func (r *Reader) ThreatIPs(ctx context.Context, f query.Filter, src query.Source, limit int) ([]ThreatIP, error) {
	table, _, cnt, tcol, where, args, err := threatSource(f, src)
	if err != nil {
		return nil, err
	}
	rows, err := r.conn.Query(ctx, "SELECT e.1 AS ip, sumIf(c, sev = 'critical') AS cr, sumIf(c, sev = 'high') AS hi, sumIf(c, sev NOT IN ('critical', 'high')) AS ot, sum(p), sumIf(c, e.2 = 'src'), sumIf(c, e.2 = 'dst'), max(l) FROM "+
		"(SELECT srcip, dstip, "+threatSev+" AS sev, sum("+cnt+") AS c, sumIf("+cnt+", action IN "+passedActions+") AS p, max("+tcol+") AS l FROM "+table+" WHERE "+where+" GROUP BY srcip, dstip, sev) "+
		"ARRAY JOIN [(srcip, 'src'), (dstip, 'dst')] AS e WHERE ip != "+emptyIP+" GROUP BY ip ORDER BY cr * 4 + hi * 2 + ot DESC, ip LIMIT ?", append(args, limit)...)
	if err != nil {
		return nil, fmt.Errorf("saldırı adresleri: %w", err)
	}
	defer rows.Close()
	var out []ThreatIP
	for rows.Next() {
		var x ThreatIP
		var ip netip.Addr
		if err := rows.Scan(&ip, &x.Critical, &x.High, &x.Other, &x.Passed, &x.AsSrc, &x.AsDst, &x.Last); err != nil {
			return nil, fmt.Errorf("saldırı adresi tarama: %w", err)
		}
		x.IP, x.Last = ipString(ip), x.Last.UTC()
		out = append(out, x)
	}
	return out, rows.Err()
}
