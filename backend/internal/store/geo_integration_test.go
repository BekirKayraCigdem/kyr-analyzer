package store

import (
	"context"
	"errors"
	"fmt"
	"github.com/ClickHouse/clickhouse-go/v2"
	"net/netip"
	"os"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/geoip"
	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

// geoReader migrasyonlu test DB'de sözlükleri kurar (kaynak: test sunucusunun kullanıcısı).
func geoReader(t *testing.T) (*Reader, driver.Conn, func() query.Filter) {
	t.Helper()
	conn, ctx := migrated(t)
	var db string
	q1(t, ctx, conn, "SELECT currentDatabase()", &db)
	r := NewReader(conn)
	if err := r.EnsureGeoDicts(ctx, db, testUser(), os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
		t.Fatal(err)
	}
	return r, conn, func() query.Filter {
		n := time.Now().UTC()
		return query.Filter{From: n.Add(-3 * time.Hour), To: n.Add(time.Hour)}
	}
}

func seedGeoLogs(t *testing.T, conn driver.Conn, dsts ...string) {
	t.Helper()
	ctx, cancel := ctxT(t)
	defer cancel()
	base := time.Now().UTC().Add(-time.Hour)
	var logs []model.Log
	for i, d := range dsts {
		ts := base.Add(time.Duration(i) * time.Second)
		logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: "traffic", Subtype: "forward",
			SessionID: uint64(i + 1), SrcIP: netip.MustParseAddr("8.8.8.8"), DstIP: netip.MustParseAddr(d),
			Raw: "geo " + d, Extra: map[string]string{"remip": d}})
	}
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
}

func TestGeoColumns_EmptyDictionary(t *testing.T) {
	r, conn, flt := geoReader(t)
	seedGeoLogs(t, conn, "8.8.4.4")
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := r.ReloadGeoDicts(ctx); err != nil {
		t.Fatal(err)
	}
	p, err := r.SearchLogs(ctx, LogQuery{Filter: flt(), Columns: []string{"src_cc", "dst_asn", "dst_org", "extra.remip", "raw_head"}})
	if err != nil {
		t.Fatal(err)
	}
	if len(p.Rows) != 1 {
		t.Fatalf("satır = %v", p.Rows)
	}
	row := p.Rows[0]
	if row["src_cc"] != "" || row["dst_asn"] != uint32(0) || row["dst_org"] != "" || row["extra.remip"] != "8.8.4.4" || row["raw_head"] != "geo 8.8.4.4" {
		t.Errorf("satır = %v", row)
	}
	f := flt()
	f.Fields = []query.FieldCond{{Field: "dst_cc", Values: []string{"DE"}}}
	p, err = r.SearchLogs(ctx, LogQuery{Filter: f})
	if err != nil || len(p.Rows) != 0 {
		t.Errorf("dst_cc:DE rows=%v err=%v", p.Rows, err)
	}
}

func TestGeoColumns_IPv4MappedLookup(t *testing.T) {
	r, conn, flt := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := conn.Exec(ctx, "INSERT INTO geo_country (prefix, cc) VALUES ('::ffff:1.2.3.0/120', 'DE')"); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "INSERT INTO geo_asn (prefix, asn, org) VALUES ('::ffff:1.2.3.0/120', 64500, 'Test AS')"); err != nil {
		t.Fatal(err)
	}
	if err := r.ReloadGeoDicts(ctx); err != nil {
		t.Fatal(err)
	}
	seedGeoLogs(t, conn, "1.2.3.0", "1.2.3.255", "1.2.4.0", "192.168.1.10")
	p, err := r.SearchLogs(ctx, LogQuery{Filter: flt(), Limit: 10, Columns: []string{"dstip", "dst_cc", "dst_asn", "dst_org"}})
	if err != nil {
		t.Fatal(err)
	}
	type g struct {
		cc  string
		asn uint32
		org string
	}
	got := map[string]g{}
	for _, row := range p.Rows {
		got[row["dstip"].(string)] = g{row["dst_cc"].(string), row["dst_asn"].(uint32), row["dst_org"].(string)}
	}
	want := map[string]g{
		"1.2.3.0": {"DE", 64500, "Test AS"}, "1.2.3.255": {"DE", 64500, "Test AS"},
		"1.2.4.0": {"", 0, ""}, "192.168.1.10": {"XL", 0, ""},
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s: got %+v want %+v", k, got[k], w)
		}
	}
	f := flt()
	f.Fields = []query.FieldCond{{Field: "dst_cc", Values: []string{"DE"}}, {Field: "dst_asn", Values: []string{"64500"}}}
	p, err = r.SearchLogs(ctx, LogQuery{Filter: f})
	if err != nil || len(p.Rows) != 2 {
		t.Errorf("süzgeç rows=%d err=%v", len(p.Rows), err)
	}
}

func TestGeoMigrationMatchesPrivateRanges(t *testing.T) {
	conn, ctx := migrated(t)
	rows, err := conn.Query(ctx, "SELECT prefix, cc FROM geo_country")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var p, cc string
		if err := rows.Scan(&p, &cc); err != nil {
			t.Fatal(err)
		}
		got = append(got, cc+" "+p)
	}
	var want []string
	for _, pr := range PrivateRanges {
		want = append(want, pr.CC+" "+pr.Prefix)
	}
	sort.Strings(got)
	sort.Strings(want)
	if len(got) != len(want) {
		t.Fatalf("got %v want %v", got, want)
	}
	for i := range got {
		if got[i] != want[i] {
			t.Errorf("got %v want %v", got, want)
			break
		}
	}
}

func countRows(t *testing.T, conn driver.Conn, table string) uint64 {
	t.Helper()
	ctx, cancel := ctxT(t)
	defer cancel()
	var n uint64
	q1(t, ctx, conn, "SELECT count() FROM "+table, &n)
	return n
}

func dictCC(t *testing.T, conn driver.Conn, ip string) string {
	t.Helper()
	ctx, cancel := ctxT(t)
	defer cancel()
	var cc string
	q1(t, ctx, conn, "SELECT dictGetOrDefault('geo_country_dict','cc', toIPv6('::ffff:"+ip+"'), '')", &cc)
	return cc
}

func TestImportCountry_SwapAndReload(t *testing.T) {
	old := minImportRows
	minImportRows = 2
	t.Cleanup(func() { minImportRows = old })
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	n, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		for _, row := range []geoip.CountryRow{{Prefix: "::ffff:1.2.3.0/120", CC: "DE"}, {Prefix: "::ffff:5.6.0.0/112", CC: "FR"}, {Prefix: "2a00::/16", CC: "SE"}} {
			if err := emit(row); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || n != 3 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := countRows(t, conn, "geo_country"); got != uint64(3+len(PrivateRanges)) {
		t.Errorf("geo_country satır = %d", got)
	}
	if cc := dictCC(t, conn, "1.2.3.9"); cc != "DE" {
		t.Errorf("1.2.3.9 = %q", cc)
	}
	if cc := dictCC(t, conn, "192.168.1.1"); cc != "XL" {
		t.Errorf("tohum korunmalı: %q", cc)
	}
	// ikinci içe aktarma eski satırları atar
	if _, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		for _, p := range []string{"::ffff:9.9.9.0/120", "::ffff:9.9.8.0/120"} {
			if err := emit(geoip.CountryRow{Prefix: p, CC: "US"}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if cc := dictCC(t, conn, "1.2.3.9"); cc != "" {
		t.Errorf("eski satır kalmamalı: %q", cc)
	}
	if cc := dictCC(t, conn, "9.9.9.9"); cc != "US" {
		t.Errorf("9.9.9.9 = %q", cc)
	}
}

func TestImportCountry_TooFewRowsKeepsOld(t *testing.T) {
	r, conn, _ := geoReader(t) // minImportRows varsayılan (10000)
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := conn.Exec(ctx, "INSERT INTO geo_country (prefix, cc) VALUES ('::ffff:1.2.3.0/120', 'DE')"); err != nil {
		t.Fatal(err)
	}
	if err := r.ReloadGeoDicts(ctx); err != nil {
		t.Fatal(err)
	}
	before := countRows(t, conn, "geo_country")
	_, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		return emit(geoip.CountryRow{Prefix: "::ffff:7.7.7.0/120", CC: "XX"})
	})
	if err == nil {
		t.Fatal("hata bekleniyordu")
	}
	if got := countRows(t, conn, "geo_country"); got != before {
		t.Errorf("satır %d -> %d", before, got)
	}
	if cc := dictCC(t, conn, "1.2.3.9"); cc != "DE" {
		t.Errorf("eski sözlük bozuldu: %q", cc)
	}
	if cc := dictCC(t, conn, "7.7.7.7"); cc != "" {
		t.Errorf("yeni veri sızdı: %q", cc)
	}
}

func TestImportASN_Swap(t *testing.T) {
	old := minImportRows
	minImportRows = 1
	t.Cleanup(func() { minImportRows = old })
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	n, err := r.ImportASN(ctx, func(emit func(geoip.ASNRow) error) error {
		return emit(geoip.ASNRow{Prefix: "::ffff:1.2.3.0/120", ASN: 64500, Org: "Test, Inc."})
	})
	if err != nil || n != 1 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	var asn uint32
	var org string
	ctx2, c2 := ctxT(t)
	defer c2()
	if err := conn.QueryRow(ctx2, "SELECT dictGet('geo_asn_dict','asn', toIPv6('::ffff:1.2.3.4')), dictGet('geo_asn_dict','org', toIPv6('::ffff:1.2.3.4'))").Scan(&asn, &org); err != nil {
		t.Fatal(err)
	}
	if asn != 64500 || org != "Test, Inc." {
		t.Errorf("asn=%d org=%q", asn, org)
	}
}

// TestGeoColumns_MissingDictionary sözlük yokken sanal geo sütunlu aramanın
// hata döndürdüğünü (API bunu 503'e çevirir), geo'suz aramanın çalıştığını doğrular.
func TestGeoColumns_MissingDictionary(t *testing.T) {
	r, conn, flt := geoReader(t)
	seedGeoLogs(t, conn, "8.8.4.4")
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := conn.Exec(ctx, "DROP DICTIONARY geo_country_dict"); err != nil {
		t.Fatal(err)
	}
	_, err := r.SearchLogs(ctx, LogQuery{Filter: flt(), Columns: []string{"dst_cc"}})
	if err == nil {
		t.Fatal("hata bekleniyordu")
	}
	var ex *clickhouse.Exception
	if !errors.As(err, &ex) {
		t.Fatalf("err = %T %v", err, err)
	}
	t.Logf("code=%d msg=%s", ex.Code, ex.Message)
	if _, err := r.SearchLogs(ctx, LogQuery{Filter: flt()}); err != nil {
		t.Errorf("geo'suz arama: %v", err)
	}
}

func TestImportCountry_MultiBatch(t *testing.T) {
	oldMin, oldBatch := minImportRows, geoBatchSize
	minImportRows, geoBatchSize = 2, 2
	t.Cleanup(func() { minImportRows, geoBatchSize = oldMin, oldBatch })
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	const total = 7
	n, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		for i := 0; i < total; i++ {
			if err := emit(geoip.CountryRow{Prefix: fmt.Sprintf("::ffff:20.0.%d.0/120", i), CC: "NL"}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil || n != total {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if got := countRows(t, conn, "geo_country"); got != uint64(total+len(PrivateRanges)) {
		t.Errorf("satır = %d", got)
	}
	if cc := dictCC(t, conn, "20.0.6.1"); cc != "NL" {
		t.Errorf("20.0.6.1 = %q", cc)
	}
}

func TestImportCountry_ReloadFailureRollsBack(t *testing.T) {
	oldMin, oldReload := minImportRows, geoReload
	minImportRows = 1
	t.Cleanup(func() { minImportRows, geoReload = oldMin, oldReload })
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := conn.Exec(ctx, "INSERT INTO geo_country (prefix, cc) VALUES ('::ffff:1.2.3.0/120', 'DE')"); err != nil {
		t.Fatal(err)
	}
	if err := r.ReloadGeoDicts(ctx); err != nil {
		t.Fatal(err)
	}
	calls := 0
	geoReload = func(ctx context.Context, r *Reader, dict string) error {
		calls++
		if calls == 1 {
			return errors.New("enjekte hata")
		}
		return r.ReloadGeoDict(ctx, dict)
	}
	n, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		return emit(geoip.CountryRow{Prefix: "::ffff:7.7.7.0/120", CC: "XX"})
	})
	if err == nil || n != 0 {
		t.Fatalf("n=%d err=%v", n, err)
	}
	if calls != 2 {
		t.Errorf("reload çağrısı = %d", calls)
	}
	var cnt uint64
	q1(t, ctx, conn, "SELECT count() FROM geo_country WHERE cc = 'XX'", &cnt)
	if cnt != 0 {
		t.Errorf("yeni veri geri alınmalıydı")
	}
	if cc := dictCC(t, conn, "1.2.3.9"); cc != "DE" {
		t.Errorf("eski sözlük = %q", cc)
	}
}

// writerSettings'i taklit eden küçük sınırlı bir bağlantıda içe aktarma, sorgu başına
// ayar bağlamı sayesinde başarılı olmalı ve yalnız eşleşen sözlük yenilenmelidir.
func TestImportGeo_PerQuerySettingsAndMatchingDict(t *testing.T) {
	old, oldReload := minImportRows, geoReload
	minImportRows = 1
	t.Cleanup(func() { minImportRows, geoReload = old, oldReload })
	_, conn0, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	var db string
	q1(t, ctx, conn0, "SELECT currentDatabase()", &db)
	small, err := Open(ctx, Options{Addr: os.Getenv("KYR_TEST_CLICKHOUSE"), Database: db, User: testUser(), Password: os.Getenv("CLICKHOUSE_PASSWORD"),
		Settings: clickhouse.Settings{"max_execution_time": 1, "max_memory_usage": 64 << 20}})
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	// Taban çizgi: bağlantı varsayılanı gerçekten 1 sn'de kesiyor.
	if err := small.Exec(ctx, "SELECT sleep(2)"); err == nil {
		t.Fatal("küçük sınırlı bağlantı sleep(2)'yi kesmeliydi")
	}
	r := NewReader(small)
	var got []string
	geoReload = func(ctx context.Context, r *Reader, dict string) error {
		got = append(got, dict)
		// Yavaş yenilemeyi taklit eder: bağlantı varsayılanı (1 sn) uygulansaydı kesilirdi.
		if err := r.conn.Exec(ctx, "SELECT sleep(2)"); err != nil {
			return err
		}
		return r.ReloadGeoDict(ctx, dict)
	}
	if _, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		return emit(geoip.CountryRow{Prefix: "::ffff:1.2.3.0/120", CC: "DE"})
	}); err != nil {
		t.Fatalf("ImportCountry: %v", err)
	}
	if len(got) != 1 || got[0] != "geo_country_dict" {
		t.Errorf("country yenilenen sözlükler = %v", got)
	}
	got = nil
	if _, err := r.ImportASN(ctx, func(emit func(geoip.ASNRow) error) error {
		return emit(geoip.ASNRow{Prefix: "::ffff:1.2.3.0/120", ASN: 64500, Org: "T"})
	}); err != nil {
		t.Fatalf("ImportASN: %v", err)
	}
	if len(got) != 1 || got[0] != "geo_asn_dict" {
		t.Errorf("asn yenilenen sözlükler = %v", got)
	}
	if cc := dictCC(t, conn0, "1.2.3.9"); cc != "DE" {
		t.Errorf("1.2.3.9 = %q", cc)
	}
}

func TestWarmGeoDicts_LoadsBoth(t *testing.T) {
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	if err := r.WarmGeoDicts(ctx); err != nil {
		t.Fatal(err)
	}
	var n uint64
	q1(t, ctx, conn, "SELECT count() FROM system.dictionaries WHERE database = currentDatabase() AND name IN ('geo_country_dict','geo_asn_dict') AND status = 'LOADED'", &n)
	if n != 2 {
		t.Fatalf("LOADED sözlük sayısı = %d, 2 bekleniyordu", n)
	}
}

// Sözlük DDL'i kaynak parolasını içerir (CH, kaynağı kullanıcı/şifresiz çalıştırmaz); bu yüzden
// yedeğe girmemelidir. Makefile'daki BACKUP deyimi sözlük ve stage tablolarını dışlamalıdır.
func TestBackupExcludesGeoDictsAndStage(t *testing.T) {
	mk, err := os.ReadFile("../../../Makefile")
	if err != nil {
		t.Fatal(err)
	}
	var except string
	for _, l := range strings.Split(string(mk), "\n") {
		if i := strings.Index(l, "BACKUP DATABASE $(CH_DB) "); i >= 0 {
			if j := strings.Index(l, " EXCEPT TABLES "); j >= 0 {
				k := strings.Index(l, " TO Disk")
				except = l[j:k]
			}
		}
	}
	if except == "" {
		t.Fatal("Makefile BACKUP deyiminde EXCEPT TABLES yok")
	}
	_, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	var db string
	q1(t, ctx, conn, "SELECT currentDatabase()", &db)
	if err := conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS geo_country_stage AS geo_country"); err != nil {
		t.Fatal(err)
	}
	name := fmt.Sprintf("t-%d.zip", time.Now().UnixNano())
	if err := conn.Exec(ctx, "BACKUP DATABASE "+db+except+" TO Disk('backups','"+name+"')"); err != nil {
		t.Fatal(err)
	}
	rst := db + "_rst"
	if err := conn.Exec(ctx, "RESTORE DATABASE "+db+" AS "+rst+" FROM Disk('backups','"+name+"')"); err != nil {
		t.Fatal(err)
	}
	defer conn.Exec(context.Background(), "DROP DATABASE IF EXISTS "+rst+" SYNC")
	var bad uint64
	q1(t, ctx, conn, "SELECT count() FROM system.tables WHERE database = '"+rst+"' AND name IN ('geo_country_dict','geo_asn_dict','geo_country_stage','geo_asn_stage')", &bad)
	if bad != 0 {
		t.Fatalf("yedekte sözlük/stage tablosu var: %d", bad)
	}
	var pw uint64
	q1(t, ctx, conn, "SELECT count() FROM system.tables WHERE database = '"+rst+"' AND (position(create_table_query, '"+os.Getenv("CLICKHOUSE_PASSWORD")+"') > 0 OR create_table_query LIKE '%PASSWORD ''%')", &pw)
	if pw != 0 {
		t.Fatal("yedeklenen DDL'de PASSWORD var")
	}
}

func TestGeoStage_TruncatedAfterImportAndOnStartup(t *testing.T) {
	old := minImportRows
	minImportRows = 2
	t.Cleanup(func() { minImportRows = old })
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	if _, err := r.ImportCountry(ctx, func(emit func(geoip.CountryRow) error) error {
		for _, p := range []string{"::ffff:9.9.9.0/120", "::ffff:9.9.8.0/120"} {
			if err := emit(geoip.CountryRow{Prefix: p, CC: "US"}); err != nil {
				return err
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if n := countRows(t, conn, "geo_country_stage"); n != 0 {
		t.Fatalf("import sonrası stage boş olmalı: %d", n)
	}
	// Başlangıç temizliği: kalıntıyı boşaltır, tablo yokken de hata vermez.
	if err := conn.Exec(ctx, "INSERT INTO geo_country_stage (prefix, cc) VALUES ('::ffff:1.1.1.0/120', 'AU')"); err != nil {
		t.Fatal(err)
	}
	r.TruncateGeoStages(ctx)
	if n := countRows(t, conn, "geo_country_stage"); n != 0 {
		t.Fatalf("başlangıç temizliği sonrası stage boş olmalı: %d", n)
	}
	if err := conn.Exec(ctx, "DROP TABLE geo_country_stage SYNC"); err != nil {
		t.Fatal(err)
	}
	r.TruncateGeoStages(ctx) // tablo yok: panik/hata yok
}
