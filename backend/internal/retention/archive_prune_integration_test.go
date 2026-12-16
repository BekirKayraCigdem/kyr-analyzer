package retention

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// C2: gerçek `make archive-prune` hedefi kyr.archives'i (varsayılan veritabanına güvenmeden) okur,
// yalnız deleted=1 kimliklerin dosyalarını kaldırır ve satırları deleted=2 (temizlendi) işaretler.
func TestMakeArchivePrune_RealTarget(t *testing.T) {
	conn := newTestDB(t)
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	compose := "docker compose -f " + filepath.Join(root, "docker-compose.test.yml")
	if out, err := exec.Command("sh", "-c", compose+" ps -q clickhouse").Output(); err != nil || strings.TrimSpace(string(out)) == "" {
		t.Skip("test compose clickhouse konteyneri çalışmıyor")
	}
	ctx := context.Background()
	// kyr kullanıcısının varsayılan veritabanı default'tur: hedef kyr.archives'i açıkça kullanmalı.
	if err := conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS kyr.archives (partition String, created_at DateTime64(3, 'UTC'), bytes UInt64, deleted UInt8 DEFAULT 0) ENGINE = ReplacingMergeTree(created_at) ORDER BY partition"); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Exec(context.Background(), "DROP TABLE IF EXISTS kyr.archives SYNC") })
	_ = conn.Exec(ctx, "TRUNCATE TABLE kyr.archives")
	if err := conn.Exec(ctx, "INSERT INTO kyr.archives (partition, created_at, bytes, deleted) VALUES ('20260101', now64(3), 1, 1), ('20260102', now64(3), 1, 1), ('20260103', now64(3), 1, 0)"); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	dir := filepath.Join(cwd, "data/clickhouse/backups/archive")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"20260101", "20260103"} { // 20260102 için dosya yok: yine temizlendi sayılır
		if err := os.WriteFile(filepath.Join(dir, "logs-"+id+".zip"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("make", "-f", filepath.Join(root, "Makefile"), "archive-prune", "COMPOSE="+compose)
	cmd.Dir = cwd
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("make archive-prune: %v\n%s", err, out)
	}
	if _, err := os.Stat(filepath.Join(dir, "logs-20260101.zip")); !os.IsNotExist(err) {
		t.Fatalf("deleted=1 arşivin dosyası kalmış: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "logs-20260103.zip")); err != nil {
		t.Fatalf("silinmemiş arşivin dosyasına dokunulmamalı: %v", err)
	}
	var pending, purged uint64
	if err := conn.QueryRow(ctx, "SELECT countIf(deleted = 1), countIf(deleted = 2) FROM kyr.archives FINAL").Scan(&pending, &purged); err != nil {
		t.Fatal(err)
	}
	if pending != 0 || purged != 2 {
		t.Fatalf("pending=%d purged=%d", pending, purged)
	}
}
