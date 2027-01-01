package store

import (
	"context"
	"fmt"
	"time"
)

// LoginTry bir adresin bir kullanıcı adıyla yaptığı giriş denemeleridir. Kind: vpn | admin. Olmayan zaman sıfırdır.
type LoginTry struct {
	Devid, Kind, Src, CC, User  string
	Fails                       uint64
	FirstFail, LastFail, LastOK time.Time
}

// LoginTries [from, to) içindeki denemelerdir; yalnız hatalı denemesi olan adresler, adresi ve adı bilinen girişler.
func (r *Reader) LoginTries(ctx context.Context, from, to time.Time) ([]LoginTry, error) {
	rows, err := r.conn.Query(ctx, "SELECT devid, k, "+ipText("src")+", "+loginCountry()+", usr, n, ff, lf, lo FROM ("+
		"SELECT devid, k, src, usr, n, ff, lf, lo, sum(n) OVER (PARTITION BY devid, k, src) AS total FROM ("+
		"SELECT devid, k, src, usr, countIf(bad) AS n, minIf(ts, bad) AS ff, maxIf(ts, bad) AS lf, maxIf(ts, NOT bad) AS lo FROM ("+
		"SELECT ts, toString(devid) AS devid, if(subtype = 'vpn', 'vpn', 'admin') AS k, "+loginFail+" AS bad, toIPv6OrDefault("+loginSource+") AS src, "+
		"lower(arrayFirst(x -> x != '' AND lower(x) != 'n/a' AND x != extra['vpntunnel'] AND toIPv4OrNull(x) IS NULL AND toIPv6OrNull(x) IS NULL, [extra['xauthuser'], extra['eapuser'], toString(user)])) AS usr "+
		"FROM logs WHERE type = 'event' AND subtype IN ('vpn', 'system') AND "+tsRange+" AND ("+loginFail+" OR "+loginOK+") AND usr != '' AND src != toIPv6('::')"+
		") GROUP BY devid, k, src, usr)) WHERE total > 0 ORDER BY total DESC, devid, k, src, usr LIMIT 50000", from.UnixMilli(), to.UnixMilli())
	if err != nil {
		return nil, fmt.Errorf("giriş denemeleri: %w", err)
	}
	defer rows.Close()
	var out []LoginTry
	for rows.Next() {
		var x LoginTry
		if err := rows.Scan(&x.Devid, &x.Kind, &x.Src, &x.CC, &x.User, &x.Fails, &x.FirstFail, &x.LastFail, &x.LastOK); err != nil {
			return nil, fmt.Errorf("giriş denemesi tarama: %w", err)
		}
		for _, p := range []*time.Time{&x.FirstFail, &x.LastFail, &x.LastOK} {
			if *p = p.UTC(); p.Unix() <= 0 {
				*p = time.Time{}
			}
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// LoginSources ips içinden [from, to) arasında başarılı giriş yapılmış olanlardır.
func (r *Reader) LoginSources(ctx context.Context, ips []string, from, to time.Time) (map[string]bool, error) {
	out := map[string]bool{}
	if len(ips) == 0 {
		return out, nil
	}
	list, err := r.texts(ctx, "giriş adresleri", "SELECT DISTINCT "+ipText("src")+" AS s FROM logins_1h WHERE ok + web > 0 AND hour >= fromUnixTimestamp64Milli(?, 'UTC') AND hour < fromUnixTimestamp64Milli(?, 'UTC') "+
		"AND src IN (SELECT toIPv6(arrayJoin(?)))", from.UnixMilli(), to.UnixMilli(), ips)
	for _, ip := range list {
		out[ip] = true
	}
	return out, err
}
