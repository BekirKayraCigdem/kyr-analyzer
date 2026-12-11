package store

import (
	"context"
	"fmt"
	"strings"

	"kyr-analyzer/backend/internal/query"
)

// GeoRange özel/ayrılmış bir aralığı ve ülke kodunu (XL özel, XR ayrılmış) tutar.
type GeoRange struct{ Prefix, CC string }

// PrivateRanges migration 0013 tohumlarıyla aynı listedir (bir test karşılaştırır).
// Task 2 içe aktarmada geo_country'yi yeniden doldururken bunları tekrar ekler.
var PrivateRanges = []GeoRange{
	{"::ffff:10.0.0.0/104", "XL"}, {"::ffff:172.16.0.0/108", "XL"}, {"::ffff:192.168.0.0/112", "XL"},
	{"::ffff:100.64.0.0/106", "XL"}, {"::ffff:127.0.0.0/104", "XL"}, {"::ffff:169.254.0.0/112", "XL"},
	{"fc00::/7", "XL"}, {"fe80::/10", "XL"}, {"::1/128", "XL"},
	{"::ffff:0.0.0.0/104", "XR"}, {"::ffff:224.0.0.0/100", "XR"}, {"::ffff:240.0.0.0/100", "XR"},
	{"::ffff:192.0.2.0/120", "XR"}, {"::ffff:198.51.100.0/120", "XR"}, {"::ffff:203.0.113.0/120", "XR"},
	{"ff00::/8", "XR"}, {"2001:db8::/32", "XR"},
}

// virtualCol logs tablosunda olmayan, sabit ifadeyle üretilen sütundur.
// expr her zaman koddaki sabittir; kullanıcı girdisi buraya girmez.
type virtualCol struct {
	expr, kind string
	filterable bool
}

var virtualCols = map[string]virtualCol{}

func init() {
	for _, side := range []struct{ pfx, ip string }{{"src", "srcip"}, {"dst", "dstip"}} {
		virtualCols[side.pfx+"_cc"] = virtualCol{"dictGetOrDefault('geo_country_dict','cc', " + side.ip + ", '')", "str", true}
		virtualCols[side.pfx+"_asn"] = virtualCol{"dictGetOrDefault('geo_asn_dict','asn', " + side.ip + ", toUInt32(0))", "u32", true}
		virtualCols[side.pfx+"_org"] = virtualCol{"dictGetOrDefault('geo_asn_dict','org', " + side.ip + ", '')", "str", false}
	}
	for _, k := range query.ExtraKeys {
		virtualCols["extra."+k] = virtualCol{"extra['" + k + "']", "str", true}
	}
	virtualCols["raw_head"] = virtualCol{"substring(raw, 1, 300)", "str", false}
}

// colKind kolonun (gerçek veya sanal) türünü verir.
func colKind(c string) (string, bool) {
	if v, ok := virtualCols[c]; ok {
		return v.kind, true
	}
	k, ok := logColKinds[c]
	return k, ok
}

// selectExpr SELECT listesindeki ifadeyi verir; sanal sütun takma adla döner.
func selectExpr(c string) string {
	if v, ok := virtualCols[c]; ok {
		return v.expr + " AS `" + c + "`"
	}
	return c
}

func selectExprs(cols []string) string {
	out := make([]string, len(cols))
	for i, c := range cols {
		out[i] = selectExpr(c)
	}
	return strings.Join(out, ", ")
}

// EnsureGeoDicts IP_TRIE sözlüklerini (yeniden) yaratır. Kaynak, geo_country ve
// geo_asn tablolarıdır; şifre yalnızca burada, çalışma anında kullanılır.
func (r *Reader) EnsureGeoDicts(ctx context.Context, db, user, password string) error {
	q := func(s string) string { return "'" + strings.NewReplacer(`\`, `\\`, "'", `\'`).Replace(s) + "'" }
	src := func(table string) string {
		return "SOURCE(CLICKHOUSE(TABLE " + q(table) + " DB " + q(db) + " USER " + q(user) + " PASSWORD " + q(password) + "))"
	}
	stmts := []string{
		"CREATE OR REPLACE DICTIONARY geo_country_dict (prefix String, cc String DEFAULT '') PRIMARY KEY prefix " +
			src("geo_country") + " LIFETIME(0) LAYOUT(IP_TRIE)",
		"CREATE OR REPLACE DICTIONARY geo_asn_dict (prefix String, asn UInt32 DEFAULT 0, org String DEFAULT '') PRIMARY KEY prefix " +
			src("geo_asn") + " LIFETIME(0) LAYOUT(IP_TRIE)",
	}
	for _, s := range stmts {
		if err := r.conn.Exec(ctx, s); err != nil {
			return fmt.Errorf("geo sözlüğü: %w", err)
		}
	}
	return nil
}

// ReloadGeoDicts sözlükleri tablolardan yeniden yükler.
func (r *Reader) ReloadGeoDicts(ctx context.Context) error {
	for _, d := range []string{"geo_country_dict", "geo_asn_dict"} {
		if err := r.conn.Exec(ctx, "SYSTEM RELOAD DICTIONARY "+d); err != nil {
			return fmt.Errorf("geo sözlüğü yüklenemedi (%s): %w", d, err)
		}
	}
	return nil
}
