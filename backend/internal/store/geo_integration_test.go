package store

import (
	"net/netip"
	"os"
	"sort"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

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
	if err := r.EnsureGeoDicts(ctx, db, "kyr", os.Getenv("CLICKHOUSE_PASSWORD")); err != nil {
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
