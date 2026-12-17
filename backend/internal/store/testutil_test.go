package store

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// newTestDB KYR_TEST_CLICKHOUSE yoksa testi atlar; aksi halde rastgele adlı
// bir veritabanı açar, ona bağlı bir bağlantı döndürür ve test sonunda siler.

// testUser entegrasyon testlerinin ClickHouse kullanıcısıdır: KYR_TEST_CLICKHOUSE_USER, yoksa
// CLICKHOUSE_USER, yoksa kyr. Yerel (Docker'sız) kurulumda install.sh --dev yalnız kyr_test_*
// veritabanlarına yetkili kyr_test kullanıcısını açar.
func testUser() string {
	for _, k := range []string{"KYR_TEST_CLICKHOUSE_USER", "CLICKHOUSE_USER"} {
		if v := os.Getenv(k); v != "" {
			return v
		}
	}
	return "kyr"
}

func newTestDB(t *testing.T) driver.Conn {
	t.Helper()
	addr := os.Getenv("KYR_TEST_CLICKHOUSE")
	if addr == "" {
		t.Skip("KYR_TEST_CLICKHOUSE tanımlı değil")
	}
	pass := os.Getenv("CLICKHOUSE_PASSWORD")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	admin, err := Open(ctx, Options{Addr: addr, Database: "default", User: testUser(), Password: pass})
	if err != nil {
		t.Fatalf("admin bağlantısı: %v", err)
	}
	b := make([]byte, 6)
	if _, err := rand.Read(b); err != nil {
		t.Fatal(err)
	}
	name := "kyr_test_" + hex.EncodeToString(b)
	if err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = admin.Exec(c, "DROP DATABASE IF EXISTS "+name+" SYNC")
		_ = admin.Close()
	})
	conn, err := Open(ctx, Options{Addr: addr, Database: name, User: testUser(), Password: pass})
	if err != nil {
		t.Fatalf("test bağlantısı: %v", err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}
