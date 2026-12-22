package store

import (
	"context"
	"fmt"

	"kyr-analyzer/backend/internal/query"
)

// CountryRow ülke başına güvenlik olayı sayısıdır.
type CountryRow struct {
	CC              string
	Events, Blocked uint64
}

// ThreatCountries saldırı ve engellenen bağlantı kayıtlarını dış adresin ülkesine göre sayar; izin
// verilen web ve uygulama kayıtları (sıradan gezinti) sayılmaz.
// Ülke, FortiGate'in yazdığı addan değil GeoIP sözlüğünden gelir: harita iki harfli kod ister.
// Yerel (XL) ve ayrılmış (XR) adresler sayılmaz. side: src | dst.
func (r *Reader) ThreatCountries(ctx context.Context, f query.Filter, src query.Source, side string) ([]CountryRow, error) {
	if side != "src" && side != "dst" {
		return nil, &query.Error{Msg: "geçersiz side değeri"}
	}
	f.Types, f.Actions = nil, nil
	if src == query.Minute {
		src = query.Hour
	}
	where, args, err := buildWhere(f, src, true)
	if err != nil {
		return nil, err
	}
	cc := func(col string) string { return "dictGetOrDefault('geo_country_dict','cc', " + col + ", '')" }
	var inner string
	if src == query.Raw {
		inner = "SELECT " + cc(side+"ip") + " AS cc, count() AS n, countIf(action IN " + blockedActions + ") AS b FROM logs WHERE " + where +
			" AND (action IN " + blockedActions + " OR (type = 'utm' AND subtype IN " + attackSubtypes + ")) GROUP BY cc"
	} else {
		// Engellenen utm kayıtları iki tabloda da vardır; ips_1h'den yalnız engellenen, threats_1h'den yalnız geçen alınır.
		inner = "SELECT " + cc("ip") + " AS cc, sum(cnt) AS n, sum(cnt) AS b FROM ips_1h WHERE side = '" + side + "' AND action IN " + blockedActions + " AND " + where + " GROUP BY cc" +
			" UNION ALL SELECT " + cc(side+"ip") + " AS cc, sum(cnt) AS n, toUInt64(0) AS b FROM threats_1h WHERE subtype IN " + attackSubtypes + " AND action NOT IN " + blockedActions + " AND " + where + " GROUP BY cc"
		args = append(args, args...)
	}
	rows, err := r.conn.Query(ctx, "SELECT cc, sum(n) AS t, sum(b) FROM ("+inner+") WHERE cc NOT IN ('', 'XL', 'XR') GROUP BY cc ORDER BY t DESC, cc LIMIT 250", args...)
	if err != nil {
		return nil, fmt.Errorf("ülke sorgusu: %w", err)
	}
	defer rows.Close()
	var out []CountryRow
	for rows.Next() {
		var c CountryRow
		if err := rows.Scan(&c.CC, &c.Events, &c.Blocked); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}
