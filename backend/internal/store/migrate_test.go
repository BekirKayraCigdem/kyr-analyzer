package store

import (
	"context"
	"fmt"
	"io/fs"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/migrations"
)

func TestMigrate_AppliesAllOnce(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()

	applied, err := Migrate(ctx, conn, migrations.FS)
	if err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	files, err := fs.Glob(migrations.FS, "*.sql")
	if err != nil {
		t.Fatal(err)
	}
	if len(applied) != len(files) || len(files) < 7 {
		t.Fatalf("applied = %v, %d dosya bekleniyordu", applied, len(files))
	}
	applied, err = Migrate(ctx, conn, migrations.FS)
	if err != nil {
		t.Fatalf("2. Migrate: %v", err)
	}
	if len(applied) != 0 {
		t.Fatalf("2. çağrıda applied = %v, boş bekleniyordu", applied)
	}

	rows, err := conn.Query(ctx, "SELECT name FROM system.tables WHERE database = currentDatabase()")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	have := map[string]bool{}
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		have[n] = true
	}
	for _, n := range []string{"logs", "devices", "events_1m", "events_1h", "talkers_1h", "apps_1h",
		"countries_1h", "threats_1h", "collector_stats", "settings", "schema_migrations"} {
		if !have[n] {
			t.Errorf("tablo yok: %s", n)
		}
	}
}

func TestRollups_Populate(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	// events_1m TTL'si 90 gün; eski zaman damgaları eklenirken düşer, bu yüzden yakın bir an kullanılır.
	base := time.Now().UTC().Add(-time.Hour).Truncate(time.Minute)
	ts := func(sec int) string {
		return base.Add(time.Duration(sec) * time.Second).Format("2006-01-02 15:04:05.000")
	}
	ins := fmt.Sprintf(`INSERT INTO logs (ts, received_at, devid, vd, type, subtype, action, level, srcip, dstip, sentbyte, rcvdbyte) VALUES
	('%[1]s','%[1]s','FG1','root','traffic','forward','accept','notice','::ffff:10.0.0.1','::ffff:8.8.8.8',100,0),
	('%[2]s','%[2]s','FG1','root','traffic','forward','accept','notice','::ffff:10.0.0.1','::ffff:8.8.8.8',200,0),
	('%[3]s','%[3]s','FG1','root','traffic','forward','deny','notice','::ffff:10.0.0.1','::ffff:8.8.8.8',300,0),
	('%[4]s','%[4]s','FG1','','unparsed','','accept','','::','::',999,0)`, ts(5), ts(20), ts(40), ts(50))
	if err := conn.Exec(ctx, ins); err != nil {
		t.Fatal(err)
	}
	var cnt, sent uint64
	if err := conn.QueryRow(ctx, "SELECT sum(cnt), sum(sent_bytes) FROM events_1m WHERE action = 'accept'").Scan(&cnt, &sent); err != nil {
		t.Fatal(err)
	}
	if cnt != 2 || sent != 300 {
		t.Errorf("accept: cnt=%d sent=%d, 2/300 bekleniyordu", cnt, sent)
	}
	var total uint64
	if err := conn.QueryRow(ctx, "SELECT sum(cnt) FROM events_1m").Scan(&total); err != nil {
		t.Fatal(err)
	}
	if total != 3 {
		t.Errorf("toplam cnt=%d, unparsed hariç 3 bekleniyordu", total)
	}
}

func TestSplitStatements(t *testing.T) {
	got := splitStatements("-- c\n;\nCREATE TABLE a (x Int8);\n\n-- yalnız yorum\n;\nSELECT 1;\n")
	if len(got) != 2 || got[0] != "CREATE TABLE a (x Int8)" || got[1] != "SELECT 1" {
		t.Fatalf("got %q", got)
	}
}

// 0009 yapısı: takas (0007 deseni) ile yeniden kurulur, MV'ler en sonda yaratılır,
// boşluk koşulu yoktur ve logs'u okuyan/gruplayan INSERT'ler bellek sınırı taşır.
func TestMigration0009_Shape(t *testing.T) {
	b, err := fs.ReadFile(migrations.FS, "0009_ip_rollups.sql")
	if err != nil {
		t.Fatal(err)
	}
	stmts := splitStatements(string(b))
	if len(stmts) < 4 {
		t.Fatalf("ifade sayısı %d", len(stmts))
	}
	for _, s := range stmts[len(stmts)-4:] {
		if !strings.HasPrefix(s, "CREATE MATERIALIZED VIEW") {
			t.Errorf("son 4 ifade MV olmalı: %.60q", s)
		}
	}
	var inserts, exchanges int
	for _, s := range stmts {
		if strings.Contains(s, "count() FROM ips_") {
			t.Errorf("boşluk koşulu kalmış: %.80q", s)
		}
		if strings.HasPrefix(s, "EXCHANGE TABLES") {
			exchanges++
		}
		if strings.HasPrefix(s, "INSERT") {
			inserts++
			if !strings.Contains(s, "_new") {
				t.Errorf("INSERT ara tabloya gitmeli: %.80q", s)
			}
			for _, k := range []string{"max_bytes_before_external_group_by", "max_memory_usage"} {
				if !strings.Contains(s, k) {
					t.Errorf("INSERT %s içermiyor: %.80q", k, s)
				}
			}
		}
		if strings.HasPrefix(s, "CREATE MATERIALIZED VIEW") && !strings.Contains(s, "IF NOT EXISTS") {
			t.Errorf("MV IF NOT EXISTS değil")
		}
	}
	if inserts != 2 || exchanges != 2 {
		t.Errorf("inserts=%d exchanges=%d, beklenen 2 ve 2 (1d, 1h'ten türetilir)", inserts, exchanges)
	}
}
