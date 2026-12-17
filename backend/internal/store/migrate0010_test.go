package store

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/migrations"
)

// TestMigrate0010_0011 yönetim tabloları, rejected kolonu ve talkers_1h'ın
// kaldırılmasını doğrular; ikinci çalıştırma hiçbir şey uygulamaz.
func TestMigrate0010_0011(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(ctx, conn, migrations.FS)
	if err != nil || len(applied) != 0 {
		t.Fatalf("2. çalıştırma: applied=%v err=%v", applied, err)
	}

	cols := func(table string) map[string]string {
		t.Helper()
		rows, err := conn.Query(ctx, "SELECT name, type FROM system.columns WHERE database = currentDatabase() AND table = ?", table)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		m := map[string]string{}
		for rows.Next() {
			var n, ty string
			if err := rows.Scan(&n, &ty); err != nil {
				t.Fatal(err)
			}
			m[n] = ty
		}
		return m
	}
	want := map[string]map[string]string{
		"device_meta": {"devid": "String", "source_ip": "IPv6", "devname": "String", "note": "String",
			"status": "Enum8('active' = 1, 'blocked' = 2)", "origin": "Enum8('auto' = 1, 'manual' = 2)",
			"updated_at": "DateTime64(3, 'UTC')", "deleted": "UInt8"}, // deleted: 0012
		"users": {"username": "String", "password_hash": "String", "role": "Enum8('yonetici' = 1, 'izleyici' = 2)",
			"disabled": "UInt8", "deleted": "UInt8", "created_at": "DateTime64(3, 'UTC')",
			"updated_at": "DateTime64(3, 'UTC')", "password_changed_at": "DateTime64(3, 'UTC')",
			"last_login":  "DateTime64(3, 'UTC')",
			"totp_secret": "String", "totp_enabled": "UInt8", "totp_recovery": "Array(String)"}, // 0020
		"unknown_senders": {"day": "Date", "source_ip": "IPv6", "devid": "String",
			"devname": "SimpleAggregateFunction(anyLast, String)", "cnt": "SimpleAggregateFunction(sum, UInt64)",
			"first_seen": "SimpleAggregateFunction(min, DateTime64(3, 'UTC'))",
			"last_seen":  "SimpleAggregateFunction(max, DateTime64(3, 'UTC'))",
			"sample":     "SimpleAggregateFunction(anyLast, String)"},
	}
	for tb, w := range want {
		got := cols(tb)
		if len(got) != len(w) {
			t.Errorf("%s: kolonlar %v", tb, got)
		}
		for n, ty := range w {
			if got[n] != ty {
				t.Errorf("%s.%s = %q, beklenen %q", tb, n, got[n], ty)
			}
		}
	}
	if got := cols("collector_stats")["rejected"]; got != "UInt64" {
		t.Errorf("collector_stats.rejected = %q", got)
	}

	var engine, ttl string
	for tb, e := range map[string]string{"device_meta": "ReplacingMergeTree", "users": "ReplacingMergeTree", "unknown_senders": "AggregatingMergeTree"} {
		if err := conn.QueryRow(ctx, "SELECT engine FROM system.tables WHERE database = currentDatabase() AND name = ?", tb).Scan(&engine); err != nil || engine != e {
			t.Errorf("%s engine = %q (%v), beklenen %s", tb, engine, err, e)
		}
	}
	q1(t, ctx, conn, "SHOW CREATE TABLE unknown_senders", &ttl)
	if !strings.Contains(ttl, "TTL day + toIntervalDay(30)") {
		t.Errorf("unknown_senders TTL: %s", ttl)
	}

	var n uint64
	q1(t, ctx, conn, "SELECT count() FROM system.tables WHERE database = currentDatabase() AND name IN ('talkers_1h', 'talkers_1h_mv')", &n)
	if n != 0 {
		t.Errorf("talkers_1h veya MV hâlâ var: %d", n)
	}
}

// 0011 büyük talkers_1h'ta max_table_size_to_drop sınırına takılmamalıdır.
func TestMigration0011_DropIgnoresSizeLimit(t *testing.T) {
	b, err := fs.ReadFile(migrations.FS, "0011_drop_talkers.sql")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(b), "DROP TABLE IF EXISTS talkers_1h SYNC SETTINGS max_table_size_to_drop = 0") {
		t.Fatalf("DROP TABLE max_table_size_to_drop = 0 ile verilmeli:\n%s", b)
	}
}
