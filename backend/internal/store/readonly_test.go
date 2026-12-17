package store

import (
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/migrations"
)

// API bağlantısının sunucu ayarlarıyla (readonly=2 dahil) tüm okuma yolları
// çalışmalı; yazma/DDL ise reddedilmeli. (Ayarlar cmd/api serverSettings ile aynıdır.)
func TestReadonlyAPIConnection(t *testing.T) {
	rw, ctx := migrated(t)
	base := seedStats(t, rw)

	var db string
	if err := rw.QueryRow(ctx, "SELECT currentDatabase()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	conn, err := Open(ctx, Options{
		Addr: os.Getenv("KYR_TEST_CLICKHOUSE"), Database: db, User: testUser(), Password: os.Getenv("CLICKHOUSE_PASSWORD"),
		Settings: clickhouse.Settings{
			"max_execution_time":                 17,
			"max_memory_usage":                   1 << 30,
			"max_bytes_before_external_group_by": 512 << 20,
			"readonly":                           2,
		},
	})
	if err != nil {
		t.Fatalf("readonly bağlantı: %v", err)
	}
	defer conn.Close()

	if p, err := PendingMigrations(ctx, conn, migrations.FS); err != nil || len(p) != 0 {
		t.Fatalf("PendingMigrations: %v %v", p, err)
	}
	r := NewReader(conn)
	f := query.Filter{From: base, To: base.Add(2 * time.Hour)}
	for _, src := range []query.Source{query.Raw, query.Minute, query.Hour} {
		if _, err := r.Summary(ctx, query.Snap(f, src), src); err != nil {
			t.Errorf("Summary %s: %v", src, err)
		}
		if _, err := r.Top(ctx, query.Snap(f, src), src, "srcip", "bytes", 5); err != nil {
			t.Errorf("Top %s: %v", src, err)
		}
	}
	if _, err := r.SearchLogs(ctx, LogQuery{Filter: f, Limit: 10}); err != nil {
		t.Errorf("SearchLogs: %v", err)
	}
	if _, err := r.Devices(ctx, base); err != nil {
		t.Errorf("Devices: %v", err)
	}
	if _, err := r.System(ctx, base); err != nil {
		t.Errorf("System: %v", err)
	}
	if err := r.Ping(ctx); err != nil {
		t.Errorf("Ping: %v", err)
	}

	// Yazma ve DDL reddedilmeli.
	if err := conn.Exec(ctx, "CREATE TABLE ro_probe (x UInt8) ENGINE = Memory"); err == nil {
		t.Error("readonly bağlantıda CREATE TABLE başarılı oldu")
	}
	if err := conn.Exec(ctx, "INSERT INTO schema_migrations VALUES ('x', now())"); err == nil {
		t.Error("readonly bağlantıda INSERT başarılı oldu")
	}
}
