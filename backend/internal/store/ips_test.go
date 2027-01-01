package store

import (
	"context"
	"fmt"
	"io/fs"
	"net/netip"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/migrations"
)

// seedIPs son ~11 güne (bugünün UTC başından 10 gün öncesinden şimdiye) yayılan
// trafik satırları yazar: değişen srcip/dstip/devid/action, ara loglar
// (0000000020), her gün bir unparsed satır ve srcip'siz bir utm satırı.
func seedIPs(t *testing.T, conn driver.Conn) {
	t.Helper()
	now := time.Now().UTC()
	day0 := now.Truncate(24 * time.Hour).Add(-10 * 24 * time.Hour)
	var logs []model.Log
	for d := 0; d <= 10; d++ {
		for k := 0; k < 12; k++ {
			ts := day0.Add(time.Duration(d)*24*time.Hour + time.Duration(2*k)*time.Hour + 7*time.Minute)
			if !ts.Before(now) {
				continue
			}
			l := model.Log{
				Ts: ts, ReceivedAt: ts, VD: "root", LogID: "0000000013", Type: "traffic", Subtype: "forward",
				Action: "accept", Level: "notice", DevID: "FGTA",
				SrcIP:     netip.MustParseAddr(fmt.Sprintf("10.0.0.%d", k%5+d%3+1)),
				DstIP:     netip.MustParseAddr(fmt.Sprintf("8.8.%d.%d", d%4, k%3+1)),
				SentDelta: uint64(100*(k+1) + d), RcvdDelta: uint64(10 * (k + 1)),
			}
			l.SentByte, l.RcvdByte = l.SentDelta, l.RcvdDelta
			if k%2 == 1 {
				l.DevID = "FGTB"
			}
			if k%4 == 3 {
				l.Action = "deny"
			}
			if k%5 == 4 {
				l.LogID = "0000000020"
			}
			logs = append(logs, l)
		}
		ts := day0.Add(time.Duration(d)*24*time.Hour + 30*time.Minute)
		if ts.Before(now) {
			logs = append(logs,
				model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTA", Type: "unparsed", SrcIP: netip.MustParseAddr("10.0.0.1"), SentDelta: 9999},
				model.Log{Ts: ts, ReceivedAt: ts, DevID: "FGTB", Type: "utm", Subtype: "ips", Action: "dropped", DstIP: netip.MustParseAddr("203.0.113.7")})
		}
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
}

func topEqual(t *testing.T, name string, got, want []TopRow) {
	t.Helper()
	if len(want) == 0 {
		t.Fatalf("%s: ham sonuç boş (seed hatalı)", name)
	}
	if fmt.Sprint(got) != fmt.Sprint(want) {
		t.Errorf("%s:\n özet %+v\n ham  %+v", name, got, want)
	}
}

// Top srcip/dstip: 3 gün ips_1h (Hour), 10 gün ips_1d (Day) okur ve ham tabloyla
// aynı top-N'i ve sayaçları verir. talkers_1h kaldırıldı (0011).
func TestTop_IPRollupsMatchRaw(t *testing.T) {
	conn, ctx := migrated(t)
	seedIPs(t, conn)
	r := NewReader(conn)
	now := time.Now().UTC()

	f3 := query.Snap(query.Filter{From: now.Add(-3 * 24 * time.Hour), To: now}, query.Hour)
	f10 := query.Snap(query.Filter{From: now.Add(-10 * 24 * time.Hour), To: now}, query.Day)
	if !f10.From.Equal(f10.From.Truncate(24*time.Hour)) || !f10.To.Equal(f10.To.Truncate(24*time.Hour)) {
		t.Fatalf("gün hizası yok: %v %v", f10.From, f10.To)
	}
	fDev := f10
	fDev.Devids = []string{"FGTB"}
	fDev.Actions = []string{"accept"}

	type tc struct {
		name   string
		f      query.Filter
		src    query.Source
		dim    string
		metric string
	}
	var cases []tc
	for _, m := range []string{"logs", "sessions", "bytes"} {
		cases = append(cases,
			tc{"3d srcip " + m, f3, query.Hour, "srcip", m},
			tc{"3d dstip " + m, f3, query.Hour, "dstip", m},
			tc{"10d dstip " + m, f10, query.Day, "dstip", m},
			tc{"10d srcip " + m, f10, query.Day, "srcip", m},
			tc{"10d dev+action srcip " + m, fDev, query.Day, "srcip", m},
		)
	}
	check := func(c tc) {
		t.Helper()
		got, err := r.Top(ctx, c.f, c.src, c.dim, c.metric, 5)
		if err != nil {
			t.Fatalf("%s %s: %v", c.name, c.src, err)
		}
		// Özet, istenen aralığı verir: saatlikte dakikaya, günlükte saate hizalı.
		raw := c.f
		raw.From = c.f.Asked.From.Truncate(map[query.Source]time.Duration{query.Hour: time.Minute, query.Day: time.Hour}[c.src])
		want, err := r.Top(ctx, raw, query.Raw, c.dim, c.metric, 5)
		if err != nil {
			t.Fatalf("%s raw: %v", c.name, err)
		}
		topEqual(t, c.name+" "+c.src.String(), got, want)
	}
	for _, c := range cases {
		check(c)
	}

	// Kaynak tablolar: ips_1d boşaltılınca Hour sonuçları değişmez
	// (ips_1h okunur), Day sonuçları boşalır (ips_1d okunur).
	for _, tb := range []string{"ips_1d"} {
		if err := conn.Exec(ctx, "TRUNCATE TABLE "+tb); err != nil {
			t.Fatal(err)
		}
	}
	for _, c := range cases {
		if c.src == query.Hour {
			check(c)
		}
	}
	f10.Asked = nil // kenarsız: yalnız ips_1d
	if rows, err := r.Top(ctx, f10, query.Day, "dstip", "logs", 5); err != nil || len(rows) != 0 {
		t.Errorf("ips_1d boşken Day: %+v %v", rows, err)
	}
	// Day kaynağı IP dışı boyutlarda desteklenmez.
	if _, err := r.Top(ctx, f10, query.Day, "app", "logs", 5); err == nil {
		t.Error("Day + app hata vermeliydi")
	}
}

// ipSums ips tablosundaki bir tarafın IP başına toplamlarını ve ham karşılığını
// karşılaştırılabilir metin olarak döner.
func ipSums(t *testing.T, ctx context.Context, conn driver.Conn, table, side string) (got, want string) {
	t.Helper()
	col := side + "ip"
	q1(t, ctx, conn, "SELECT toString(groupArray((ip, c, s, sb, rb))) FROM (SELECT ip, sum(cnt) c, sum(sessions) s, sum(sent_bytes) sb, sum(rcvd_bytes) rb FROM "+
		table+" WHERE side = '"+side+"' GROUP BY ip ORDER BY ip)", &got)
	q1(t, ctx, conn, "SELECT toString(groupArray((ip, c, s, sb, rb))) FROM (SELECT "+col+" AS ip, toUInt64(count()) c, toUInt64(countIf(logid != '0000000020')) s, sum(sentdelta) sb, sum(rcvddelta) rb FROM logs WHERE type != 'unparsed' GROUP BY ip ORDER BY ip)", &want)
	return got, want
}

func checkIPTables(t *testing.T, ctx context.Context, conn driver.Conn, when string) {
	t.Helper()
	for _, tb := range []string{"ips_1h", "ips_1d"} {
		for _, side := range []string{"src", "dst"} {
			got, want := ipSums(t, ctx, conn, tb, side)
			if got != want || want == "[]" {
				t.Errorf("%s %s %s:\n özet %s\n ham  %s", when, tb, side, got, want)
			}
		}
	}
}

// 0009 mevcut veriyle uygulanır: ips_1h/ips_1d iki taraf için ham logs'tan
// doldurulur; ifadeler yeniden çalıştırıldığında çift sayılmaz; MV'ler canlı
// satırları her iki tabloya ve iki tarafa yazar.
func TestMigration0009_BackfillsIPRollups(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	old := fstest.MapFS{}
	files, _ := fs.Glob(migrations.FS, "000[1-8]_*.sql")
	for _, f := range files {
		b, _ := fs.ReadFile(migrations.FS, f)
		old[f] = &fstest.MapFile{Data: b}
	}
	if _, err := Migrate(ctx, conn, old); err != nil {
		t.Fatal(err)
	}
	seedIPs(t, conn)
	applied, err := Migrate(ctx, conn, migrations.FS)
	if err != nil || len(applied) != 34 || applied[0] != "0009_ip_rollups.sql" {
		t.Fatalf("applied = %v, %v", applied, err)
	}
	checkIPTables(t, ctx, conn, "backfill")

	// Gün tablosu UTC gün kovası tutar.
	var badDays uint64
	q1(t, ctx, conn, "SELECT count() FROM ips_1d WHERE day NOT IN (SELECT DISTINCT toDate(ts) FROM logs)", &badDays)
	if badDays != 0 {
		t.Errorf("ips_1d logs'ta olmayan gün içeriyor: %d", badDays)
	}

	// Yeniden çalıştırma (kısmi hata sonrası tekrar): dosya tabloları baştan
	// kurar, toplamlar ikiye katlanmaz.
	runFile := func(when string) {
		t.Helper()
		b, _ := fs.ReadFile(migrations.FS, "0009_ip_rollups.sql")
		for _, s := range splitStatements(string(b)) {
			if err := conn.Exec(ctx, s); err != nil {
				t.Fatalf("%s: %v", when, err)
			}
		}
	}
	runFile("tekrar")
	checkIPTables(t, ctx, conn, "tekrar")
	runFile("üçüncü")
	checkIPTables(t, ctx, conn, "üçüncü")

	// Canlı akış: MV'ler yeni satırı iki tabloya ve iki tarafa yazar.
	insertLongSession(t, ctx, conn, time.Now().UTC().Add(-time.Hour).Truncate(time.Minute))
	checkIPTables(t, ctx, conn, "canlı")

	// Kısmi backfill + canlı satır: tablo yarım (yalnız MV'nin yazdığı satırlar)
	// iken dosya tekrar çalışınca geçmiş eksiksiz kurulur.
	for _, tb := range []string{"ips_1h", "ips_1d"} {
		if err := conn.Exec(ctx, "TRUNCATE TABLE "+tb); err != nil {
			t.Fatal(err)
		}
	}
	insertLongSession(t, ctx, conn, time.Now().UTC().Add(-30*time.Minute).Truncate(time.Minute))
	runFile("kısmi sonrası")
	checkIPTables(t, ctx, conn, "kısmi sonrası")

	var left, mvs uint64
	q1(t, ctx, conn, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name IN ('ips_1h_new', 'ips_1d_new')", &left)
	q1(t, ctx, conn, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name LIKE 'ips_1%_mv'", &mvs)
	if left != 0 || mvs != 4 {
		t.Errorf("_new tablo=%d (0 beklenir), MV=%d (4 beklenir)", left, mvs)
	}
}
