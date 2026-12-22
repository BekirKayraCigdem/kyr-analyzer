package store

import (
	"context"
	"io/fs"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/migrations"
)

// 0008 mevcut collector_stats satırlarıyla uygulanır; filtered eklenir (eski satırlar 0),
// logs ttl_only_drop_parts = 1 alır ve ifadeler yeniden çalıştırılabilir.
func TestMigration0008_FilteredCounter(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	old := fstest.MapFS{}
	files, _ := fs.Glob(migrations.FS, "000[1-7]_*.sql")
	for _, f := range files {
		b, _ := fs.ReadFile(migrations.FS, f)
		old[f] = &fstest.MapFile{Data: b}
	}
	if _, err := Migrate(ctx, conn, old); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "INSERT INTO collector_stats (ts, host, received) VALUES (now(), 'h', 5)"); err != nil {
		t.Fatal(err)
	}
	applied, err := Migrate(ctx, conn, migrations.FS)
	if err != nil || len(applied) != 19 || applied[0] != "0008_filtered_counter.sql" {
		t.Fatalf("applied = %v, %v", applied, err)
	}
	var n, f uint64
	q1(t, ctx, conn, "SELECT count(), sum(filtered) FROM collector_stats", &n, &f)
	if n != 1 || f != 0 {
		t.Fatalf("n=%d filtered=%d", n, f)
	}
	var create string
	q1(t, ctx, conn, "SHOW CREATE TABLE logs", &create)
	if !strings.Contains(create, "ttl_only_drop_parts = 1") {
		t.Fatalf("logs ayarı yok: %s", create)
	}
	// İdempotent: dosyanın ifadeleri tekrar çalıştırılabilir.
	b, _ := fs.ReadFile(migrations.FS, "0008_filtered_counter.sql")
	for _, s := range splitStatements(string(b)) {
		if err := conn.Exec(ctx, s); err != nil {
			t.Fatalf("tekrar: %v", err)
		}
	}
	w := NewWriter(conn)
	if err := w.InsertStats(ctx, model.Stats{Ts: time.Now().UTC(), Host: "h", Filtered: 9}); err != nil {
		t.Fatal(err)
	}
	q1(t, ctx, conn, "SELECT sum(filtered) FROM collector_stats", &f)
	if f != 9 {
		t.Fatalf("filtered yazılmadı: %d", f)
	}
}
