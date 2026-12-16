package store

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"sync"

	"github.com/ClickHouse/clickhouse-go/v2"

	"kyr-analyzer/backend/internal/geoip"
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

// WarmGeoDicts sözlükleri hemen yükler (EnsureGeoDicts yükleri düşürür; ilk sorgu bedelini ödemesin).
// İçe aktarmayla aynı kilidi ve sorgu başına sınırları kullanır (yazıcı bağlantısının 5 sn sınırı yetmez).
func (r *Reader) WarmGeoDicts(ctx context.Context) error {
	geoImportMu.Lock()
	defer geoImportMu.Unlock()
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(geoImportSettings))
	return r.ReloadGeoDicts(ctx)
}

// ReloadGeoDict tek bir sözlüğü (geo_country_dict | geo_asn_dict) tablosundan yeniden yükler.
func (r *Reader) ReloadGeoDict(ctx context.Context, dict string) error {
	if err := r.conn.Exec(ctx, "SYSTEM RELOAD DICTIONARY "+dict); err != nil {
		return fmt.Errorf("geo sözlüğü yüklenemedi (%s): %w", dict, err)
	}
	return nil
}

// geoImportSettings içe aktarma ve sözlük yenileme deyimlerinin sorgu başına sınırlarıdır;
// yazıcı bağlantısının (5 sn / 64 MiB) varsayılanlarını yalnız bu deyimler için aşar.
var geoImportSettings = clickhouse.Settings{
	"max_execution_time": 300,
	"max_memory_usage":   1 << 30,
}

// minImportRows içe aktarmada kabul edilen en az satır sayısıdır; bunun altı
// bozuk/boş dosya sayılır ve takas yapılmaz. Testlerde düşürülebilir.
var minImportRows = 10000

// geoBatchSize toplu insert boyutudur; testlerde düşürülebilir.
var geoBatchSize = 50000

// geoImportMu içe aktarmaları serileştirir: iki içe aktarma aynı *_stage tablosunu paylaşır.
var geoImportMu sync.Mutex

// geoReload sözlük yenileme adımıdır; testlerde hata enjekte etmek için değiştirilebilir.
// dict yalnız içe aktarılan tabloya ait sözlüktür.
var geoReload = func(ctx context.Context, r *Reader, dict string) error { return r.ReloadGeoDict(ctx, dict) }

// ImportCountry geo_country tablosunu rows'tan gelen satırlarla (ve PrivateRanges ile)
// stage tablosu üzerinden atomik olarak yeniler, sonra sözlükleri yeniden yükler.
func (r *Reader) ImportCountry(ctx context.Context, rows func(emit func(geoip.CountryRow) error) error) (int, error) {
	return importGeo(ctx, r, "geo_country", "(prefix, cc)", rows,
		func(b interface{ Append(...any) error }, v geoip.CountryRow) error { return b.Append(v.Prefix, v.CC) },
		func(add func(geoip.CountryRow) error) error {
			for _, pr := range PrivateRanges {
				if err := add(geoip.CountryRow{Prefix: pr.Prefix, CC: pr.CC}); err != nil {
					return err
				}
			}
			return nil
		})
}

// ImportASN geo_asn tablosunu ImportCountry ile aynı yöntemle yeniler.
func (r *Reader) ImportASN(ctx context.Context, rows func(emit func(geoip.ASNRow) error) error) (int, error) {
	return importGeo(ctx, r, "geo_asn", "(prefix, asn, org)", rows,
		func(b interface{ Append(...any) error }, v geoip.ASNRow) error {
			return b.Append(v.Prefix, v.ASN, v.Org)
		},
		nil)
}

// importGeo ortak içe aktarma akışıdır: stage'i boşalt, doldur, eşik kontrolü, EXCHANGE, sözlük yenile.
// Dönen sayı, kaynaktan gelen satır sayısıdır (tohum/özel aralıklar hariç).
func importGeo[T any](ctx context.Context, r *Reader, table, cols string,
	rows func(emit func(T) error) error,
	appendRow func(b interface{ Append(...any) error }, v T) error,
	seeds func(add func(T) error) error,
) (int, error) {
	geoImportMu.Lock()
	defer geoImportMu.Unlock()
	ctx = clickhouse.Context(ctx, clickhouse.WithSettings(geoImportSettings))
	dict := table + "_dict"
	stage := table + "_stage"
	if err := r.conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS "+stage+" AS "+table); err != nil {
		return 0, fmt.Errorf("geo stage tablosu: %w", err)
	}
	if err := r.conn.Exec(ctx, "TRUNCATE TABLE "+stage); err != nil {
		return 0, fmt.Errorf("geo stage temizlenemedi: %w", err)
	}
	batch, err := r.conn.PrepareBatch(ctx, "INSERT INTO "+stage+" "+cols)
	if err != nil {
		return 0, fmt.Errorf("geo toplu ekleme: %w", err)
	}
	pending, sent := 0, false
	add := func(v T) error {
		if err := appendRow(batch, v); err != nil {
			return err
		}
		pending++
		if pending >= geoBatchSize {
			if err := batch.Send(); err != nil {
				return err
			}
			sent = true
			pending = 0
			nb, err := r.conn.PrepareBatch(ctx, "INSERT INTO "+stage+" "+cols)
			if err != nil {
				batch = nil
				return err
			}
			batch = nb
		}
		return nil
	}
	n := 0
	fail := func(err error) (int, error) {
		if batch != nil {
			_ = batch.Abort()
		}
		return 0, err
	}
	if err := rows(func(v T) error { n++; return add(v) }); err != nil {
		return fail(err)
	}
	if n < minImportRows {
		return fail(fmt.Errorf("geo dosyası çok az satır içeriyor (%d < %d); mevcut veri korundu", n, minImportRows))
	}
	if seeds != nil {
		if err := seeds(add); err != nil {
			return fail(err)
		}
	}
	if pending > 0 || !sent {
		if err := batch.Send(); err != nil {
			return 0, fmt.Errorf("geo toplu ekleme: %w", err)
		}
	} else {
		_ = batch.Abort()
	}
	if err := r.conn.Exec(ctx, "EXCHANGE TABLES "+stage+" AND "+table); err != nil {
		return 0, fmt.Errorf("geo tabloları takas edilemedi: %w", err)
	}
	if err := geoReload(ctx, r, dict); err != nil {
		// Tablo yeni, sözlük eski kalmasın: geri takas et (stage artık eski veriyi tutar).
		if err2 := r.conn.Exec(ctx, "EXCHANGE TABLES "+stage+" AND "+table); err2 != nil {
			return 0, fmt.Errorf("sözlük yenilenemedi (%v) ve geri alınamadı: %w", err, err2)
		}
		_ = geoReload(ctx, r, dict)
		return 0, fmt.Errorf("sözlük yenilenemedi, önceki veri geri yüklendi: %w", err)
	}
	// Takas sonrası stage eski verinin tam kopyasını tutar; yer kaplamasın.
	r.truncateStage(ctx, stage)
	return n, nil
}

// geoStageTables içe aktarma ara tablolarıdır.
var geoStageTables = []string{"geo_country_stage", "geo_asn_stage"}

// TruncateGeoStages stage tablolarını boşaltır (API açılışında bir kez; içe aktarma
// bitince importGeo kendi stage'ini boşaltır). Tablo yoksa sessizce geçilir.
func (r *Reader) TruncateGeoStages(ctx context.Context) {
	geoImportMu.Lock()
	defer geoImportMu.Unlock()
	for _, st := range geoStageTables {
		r.truncateStage(ctx, st)
	}
}

// truncateStage en iyi çabayla boşaltır; "tablo yok" (ilk kurulum) hata değildir.
func (r *Reader) truncateStage(ctx context.Context, stage string) {
	if err := r.conn.Exec(ctx, "TRUNCATE TABLE IF EXISTS "+stage); err != nil {
		slog.Warn("geo stage table could not be truncated", "table", stage, "err", err)
	}
}
