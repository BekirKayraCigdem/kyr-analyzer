package store

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/migrations"
)

func migrated(t *testing.T) (driver.Conn, context.Context) {
	t.Helper()
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	t.Cleanup(cancel)
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return conn, ctx
}

func q1(t *testing.T, ctx context.Context, conn driver.Conn, q string, dst ...any) {
	t.Helper()
	if err := conn.QueryRow(ctx, q).Scan(dst...); err != nil {
		t.Fatalf("%s: %v", q, err)
	}
}

// Uzun oturum: ara log (0000000020) + kapanış (0000000013). sentbyte birikimli,
// sentdelta satıra ait. Rollup toplamı deltaların toplamı olmalı (43506+49942 değil).
func insertLongSession(t *testing.T, ctx context.Context, conn driver.Conn, base time.Time) {
	t.Helper()
	ts1 := base.Format("2006-01-02 15:04:05.000")
	ts2 := base.Add(30 * time.Second).Format("2006-01-02 15:04:05.000")
	ins := fmt.Sprintf(`INSERT INTO logs (ts, received_at, devid, vd, logid, type, subtype, action, level,
	srcip, dstip, app, appcat, srccountry, dstcountry, sessionid, sentbyte, rcvdbyte, sentdelta, rcvddelta) VALUES
	('%[1]s','%[1]s','FG1','root','0000000020','traffic','forward','accept','notice','::ffff:10.0.0.1','::ffff:8.8.8.8','HTTPS.BROWSER','Web.Client','Reserved','United States',7,43506,1000,5793,100),
	('%[2]s','%[2]s','FG1','root','0000000013','traffic','forward','close','notice','::ffff:10.0.0.1','::ffff:8.8.8.8','HTTPS.BROWSER','Web.Client','Reserved','United States',7,49942,1300,6436,300)`, ts1, ts2)
	if err := conn.Exec(ctx, ins); err != nil {
		t.Fatal(err)
	}
}

func TestRollups_LongSessionUsesDelta(t *testing.T) {
	conn, ctx := migrated(t)
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Minute)
	insertLongSession(t, ctx, conn, base)

	var cnt, sessions, sent, rcvd uint64
	q1(t, ctx, conn, "SELECT sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes) FROM events_1m", &cnt, &sessions, &sent, &rcvd)
	if sent != 12229 || rcvd != 400 || cnt != 2 || sessions != 1 {
		t.Errorf("events_1m: cnt=%d sessions=%d sent=%d rcvd=%d, 2/1/12229/400 bekleniyordu", cnt, sessions, sent, rcvd)
	}
	for _, tbl := range []string{"events_1h", "talkers_1h", "apps_1h", "countries_1h"} {
		q1(t, ctx, conn, "SELECT sum(cnt), sum(sessions), sum(sent_bytes), sum(rcvd_bytes) FROM "+tbl, &cnt, &sessions, &sent, &rcvd)
		if sent != 12229 || rcvd != 400 || cnt != 2 || sessions != 1 {
			t.Errorf("%s: cnt=%d sessions=%d sent=%d rcvd=%d", tbl, cnt, sessions, sent, rcvd)
		}
	}
}

func TestRollups_Dimensions(t *testing.T) {
	conn, ctx := migrated(t)
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Hour)
	insertLongSession(t, ctx, conn, base)
	hour := base.Format("2006-01-02 15:04:05")

	var sent uint64
	q1(t, ctx, conn, fmt.Sprintf(`SELECT sum(sent_bytes) FROM events_1h WHERE hour = '%s' AND devid='FG1' AND vd='root'
		AND type='traffic' AND subtype='forward' AND action='close' AND level='notice'`, hour), &sent)
	if sent != 6436 {
		t.Errorf("events_1h close: %d", sent)
	}
	q1(t, ctx, conn, `SELECT sum(sent_bytes) FROM talkers_1h WHERE vd='root' AND action='accept'
		AND srcip=toIPv6('::ffff:10.0.0.1') AND dstip=toIPv6('::ffff:8.8.8.8')`, &sent)
	if sent != 5793 {
		t.Errorf("talkers_1h accept: %d", sent)
	}
	q1(t, ctx, conn, `SELECT sum(sent_bytes) FROM apps_1h WHERE vd='root' AND action='close' AND app='HTTPS.BROWSER' AND appcat='Web.Client'`, &sent)
	if sent != 6436 {
		t.Errorf("apps_1h close: %d", sent)
	}
	q1(t, ctx, conn, `SELECT sum(sent_bytes) FROM countries_1h WHERE vd='root' AND action='accept' AND srccountry='Reserved' AND dstcountry='United States'`, &sent)
	if sent != 5793 {
		t.Errorf("countries_1h accept: %d", sent)
	}
}

func TestRollups_Threats(t *testing.T) {
	conn, ctx := migrated(t)
	ts := time.Now().UTC().Add(-time.Hour).Format("2006-01-02 15:04:05.000")
	ins := fmt.Sprintf(`INSERT INTO logs (ts, received_at, devid, vd, type, subtype, severity, action, srcip, attack, virus, app, hostname) VALUES
	('%[1]s','%[1]s','FG1','root','utm','ips','high','dropped','::ffff:10.0.0.9','Atk.A','','App.X','h.example'),
	('%[1]s','%[1]s','FG1','root','utm','ips','high','dropped','::ffff:10.0.0.9','Atk.A','','',''),
	('%[1]s','%[1]s','FG1','root','utm','virus','critical','blocked','::ffff:10.0.0.9','','EICAR','App.X',''),
	('%[1]s','%[1]s','FG1','dmz','utm','app-ctrl','low','pass','::ffff:10.0.0.9','','','App.X','h.example'),
	('%[1]s','%[1]s','FG1','root','utm','webfilter','low','blocked','::ffff:10.0.0.9','','','','bad.example'),
	('%[1]s','%[1]s','FG1','root','traffic','forward','','accept','::ffff:10.0.0.9','Atk.A','','','')`, ts)
	if err := conn.Exec(ctx, ins); err != nil {
		t.Fatal(err)
	}
	rows, err := conn.Query(ctx, "SELECT vd, subtype, signature, sum(cnt) FROM threats_1h GROUP BY vd, subtype, signature ORDER BY subtype")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var vd, st, sig string
		var c uint64
		if err := rows.Scan(&vd, &st, &sig, &c); err != nil {
			t.Fatal(err)
		}
		got = append(got, fmt.Sprintf("%s/%s/%s=%d", vd, st, sig, c))
	}
	want := "dmz/app-ctrl/App.X=1 root/ips/Atk.A=2 root/virus/EICAR=1 root/webfilter/bad.example=1"
	if strings.Join(got, " ") != want {
		t.Errorf("threats_1h = %v, want %s", got, want)
	}
}

// 0006 mevcut veriyle uygulanır: yeni kolonlar extra'dan türetilir ve rollup'lar geriye dönük doldurulur.
func TestMigration0006_BackfillAndDefaults(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	old := fstest.MapFS{}
	files, _ := fs.Glob(migrations.FS, "000[1-5]_*.sql")
	for _, f := range files {
		b, _ := fs.ReadFile(migrations.FS, f)
		old[f] = &fstest.MapFile{Data: b}
	}
	if _, err := Migrate(ctx, conn, old); err != nil {
		t.Fatal(err)
	}
	ts1 := time.Now().UTC().Add(-2 * time.Hour).Format("2006-01-02 15:04:05.000")
	ts2 := time.Now().UTC().Add(-2*time.Hour + time.Minute).Format("2006-01-02 15:04:05.000")
	ins := fmt.Sprintf(`INSERT INTO logs (ts, received_at, devid, vd, logid, type, sentbyte, rcvdbyte, extra) VALUES
	('%[1]s','%[1]s','FG1','root','0000000020','traffic',43506,1000,{'sentdelta':'5793','rcvddelta':'100','trandisp':'snat','craction':'131072'}),
	('%[2]s','%[2]s','FG1','root','0000000013','traffic',49942,1300,{'sentdelta':'6436','rcvddelta':'300'}),
	('%[2]s','%[2]s','FG1','root','0000000013','traffic',777,11,{}),
	('%[2]s','%[2]s','','','','unparsed',999,0,{})`, ts1, ts2)
	if err := conn.Exec(ctx, ins); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(ctx, conn, migrations.FS)
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != 3 || applied[0] != "0006_rollups_v2.sql" || applied[2] != "0008_filtered_counter.sql" {
		t.Fatalf("applied = %v", applied)
	}
	var sd, rd uint64
	var td string
	var cra uint32
	q1(t, ctx, conn, "SELECT sum(sentdelta), sum(rcvddelta), max(trandisp), max(craction) FROM logs WHERE type != 'unparsed'", &sd, &rd, &td, &cra)
	if sd != 5793+6436+777 || rd != 100+300+11 || td != "snat" || cra != 131072 {
		t.Errorf("defaults: sd=%d rd=%d td=%q cra=%d", sd, rd, td, cra)
	}
	for _, tbl := range []string{"events_1m", "events_1h", "talkers_1h", "apps_1h", "countries_1h"} {
		var cnt, sessions, sent uint64
		q1(t, ctx, conn, "SELECT sum(cnt), sum(sessions), sum(sent_bytes) FROM "+tbl, &cnt, &sessions, &sent)
		if cnt != 3 || sessions != 2 || sent != 5793+6436+777 {
			t.Errorf("%s backfill: cnt=%d sessions=%d sent=%d", tbl, cnt, sessions, sent)
		}
	}
	// MV'ler backfill sonrası canlı akışta çalışıyor
	insertLongSession(t, ctx, conn, time.Now().UTC().Add(-time.Hour).Truncate(time.Minute))
	var sent uint64
	q1(t, ctx, conn, "SELECT sum(sent_bytes) FROM events_1h", &sent)
	if sent != 5793+6436+777+12229 {
		t.Errorf("canlı sonrası events_1h sent=%d", sent)
	}
}

// 0007 mevcut utm verisiyle uygulanır: threats_1h dstip ile yeniden doldurulur, satır sayısı ham utm ile tutar.
func TestMigration0007_BackfillsThreatsDstip(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	old := fstest.MapFS{}
	files, _ := fs.Glob(migrations.FS, "000[1-6]_*.sql")
	for _, f := range files {
		b, _ := fs.ReadFile(migrations.FS, f)
		old[f] = &fstest.MapFile{Data: b}
	}
	if _, err := Migrate(ctx, conn, old); err != nil {
		t.Fatal(err)
	}
	ts := time.Now().UTC().Add(-2 * time.Hour).Format("2006-01-02 15:04:05.000")
	ins := fmt.Sprintf(`INSERT INTO logs (ts, received_at, devid, vd, type, subtype, severity, action, srcip, dstip, attack) VALUES
	('%[1]s','%[1]s','FG1','root','utm','ips','high','dropped','::ffff:10.0.0.9','::ffff:203.0.113.7','A'),
	('%[1]s','%[1]s','FG1','root','utm','ips','high','dropped','::ffff:10.0.0.9','::ffff:203.0.113.7','A'),
	('%[1]s','%[1]s','FG1','root','utm','ips','high','dropped','::ffff:10.0.0.9','::ffff:198.51.100.1','A'),
	('%[1]s','%[1]s','FG1','root','traffic','','','accept','::ffff:10.0.0.9','::ffff:8.8.8.8','')`, ts)
	if err := conn.Exec(ctx, ins); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(ctx, conn, migrations.FS)
	if err != nil || len(applied) != 2 || applied[0] != "0007_threats_dstip.sql" || applied[1] != "0008_filtered_counter.sql" {
		t.Fatalf("applied = %v, %v", applied, err)
	}
	var total, d1 uint64
	q1(t, ctx, conn, "SELECT sum(cnt), sumIf(cnt, toString(dstip) = '::ffff:203.0.113.7') FROM threats_1h", &total, &d1)
	if total != 3 || d1 != 2 {
		t.Errorf("threats_1h total=%d d1=%d, want 3 ve 2", total, d1)
	}
	var tables uint64
	q1(t, ctx, conn, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name = 'threats_1h_v2'", &tables)
	if tables != 0 {
		t.Errorf("threats_1h_v2 kalmış")
	}
}
