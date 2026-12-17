package retention

import (
	"context"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// chCLI make archive-prune'ın kullanacağı clickhouse-client komutudur: KYR_TEST_CH_CLI, yoksa
// yerel clickhouse-client (KYR_TEST_CLICKHOUSE adresine, testUser ile; parola CLICKHOUSE_PASSWORD
// ortamından), yoksa çalışan test compose konteyneri. Hiçbiri yoksa test atlanır.
func chCLI(t *testing.T, root string) string {
	t.Helper()
	if v := os.Getenv("KYR_TEST_CH_CLI"); v != "" {
		return v
	}
	if _, err := exec.LookPath("clickhouse-client"); err == nil {
		host, port, err := net.SplitHostPort(os.Getenv("KYR_TEST_CLICKHOUSE"))
		if err != nil {
			t.Fatalf("KYR_TEST_CLICKHOUSE: %v", err)
		}
		return "clickhouse-client --host " + host + " --port " + port + " -u " + testUser()
	}
	compose := "docker compose -f " + filepath.Join(root, "docker-compose.test.yml")
	if out, err := exec.Command("sh", "-c", compose+" ps -q clickhouse").Output(); err != nil || strings.TrimSpace(string(out)) == "" {
		t.Skip("clickhouse-client yok ve test compose clickhouse konteyneri çalışmıyor")
	}
	return compose + " exec -T clickhouse clickhouse-client -u kyr"
}

// C2: gerçek `make archive-prune` hedefi CH_DB.archives'i (varsayılan veritabanına güvenmeden) okur,
// yalnız deleted=1 kimliklerin dosyalarını kaldırır ve satırları deleted=2 (temizlendi) işaretler.
// Tablo testin kendi veritabanında açılır (CH_DB); üretim kyr veritabanına dokunulmaz.
func TestMakeArchivePrune_RealTarget(t *testing.T) {
	conn := newTestDB(t)
	root, err := filepath.Abs("../../..")
	if err != nil {
		t.Fatal(err)
	}
	cli := chCLI(t, root)
	ctx := context.Background()
	var db string
	if err := conn.QueryRow(ctx, "SELECT currentDatabase()").Scan(&db); err != nil {
		t.Fatal(err)
	}
	if err := conn.Exec(ctx, "CREATE TABLE IF NOT EXISTS "+db+".archives (partition String, created_at DateTime64(3, 'UTC'), bytes UInt64, deleted UInt8 DEFAULT 0) ENGINE = ReplacingMergeTree(created_at) ORDER BY partition"); err != nil {
		t.Fatal(err)
	}
	_ = conn.Exec(ctx, "TRUNCATE TABLE "+db+".archives")
	if err := conn.Exec(ctx, "INSERT INTO "+db+".archives (partition, created_at, bytes, deleted) VALUES ('20260101', now64(3), 1, 1), ('20260102', now64(3), 1, 1), ('20260103', now64(3), 1, 0)"); err != nil {
		t.Fatal(err)
	}
	cwd := t.TempDir()
	backups := filepath.Join(cwd, "backups")
	dir := filepath.Join(backups, "archive")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"20260101", "20260103"} { // 20260102 için dosya yok: yine temizlendi sayılır
		if err := os.WriteFile(filepath.Join(dir, "logs-"+id+".zip"), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cmd := exec.Command("make", "-f", filepath.Join(root, "Makefile"), "archive-prune",
		"CH_CLI="+cli, "CH_DB="+db, "CH_BACKUPS="+backups, "KYR_ENV=/dev/null")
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
	if err := conn.QueryRow(ctx, "SELECT countIf(deleted = 1), countIf(deleted = 2) FROM "+db+".archives FINAL").Scan(&pending, &purged); err != nil {
		t.Fatal(err)
	}
	if pending != 0 || purged != 2 {
		t.Fatalf("pending=%d purged=%d", pending, purged)
	}
}
