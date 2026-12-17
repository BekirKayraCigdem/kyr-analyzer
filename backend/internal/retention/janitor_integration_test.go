package retention

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"slices"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/settings"
	"kyr-analyzer/backend/internal/store"
	"kyr-analyzer/backend/migrations"
)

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
	admin, err := store.Open(ctx, store.Options{Addr: addr, Database: "default", User: testUser(), Password: pass})
	if err != nil {
		t.Fatal(err)
	}
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	name := "kyr_test_" + hex.EncodeToString(b)
	if err := admin.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		c, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = admin.Exec(c, "DROP DATABASE IF EXISTS "+name+" SYNC")
		_ = admin.Close()
	})
	conn, err := store.Open(ctx, store.Options{Addr: addr, Database: name, User: testUser(), Password: pass})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = conn.Close() })
	if _, err := store.Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	return conn
}

func TestJanitor_RealPartitions(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	for d := 3; d >= 0; d-- {
		ts := today.AddDate(0, 0, -d).Add(time.Hour).Format("2006-01-02 15:04:05")
		q := fmt.Sprintf("INSERT INTO logs (ts, received_at, devid, type, raw) SELECT toDateTime64('%s', 3, 'UTC'), now64(3), 'FG', 'traffic', randomPrintableASCII(200) FROM numbers(2000)", ts)
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	db := NewCHStore(conn)
	parts, err := db.Partitions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(parts) != 4 || parts[3] != today.Format("20060102") {
		t.Fatalf("partitions: %v", parts)
	}
	used, err := db.UsedBytes(ctx)
	if err != nil || used == 0 {
		t.Fatalf("used=%d err=%v", used, err)
	}
	// Sınır kullanılanın 1 bayt altı: yalnız en eski partition düşmeli.
	j := NewJanitor(db, func(context.Context) (uint64, error) { return used - 1, nil }, func() int64 { return 0 }, nil)
	got, err := j.RunOnce(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(got, parts[:1]) {
		t.Fatalf("drops=%v, want %v", got, parts[:1])
	}
	after, _ := db.Partitions(ctx)
	if !slices.Equal(after, parts[1:]) {
		t.Fatalf("kalan: %v", after)
	}
	// Sınır 1 bayt: bugün dışındakiler gider, bugün kalır.
	j = NewJanitor(db, func(context.Context) (uint64, error) { return 1, nil }, func() int64 { return 0 }, nil)
	if _, err := j.RunOnce(ctx); err != nil {
		t.Fatal(err)
	}
	after, _ = db.Partitions(ctx)
	if !slices.Equal(after, []string{today.Format("20060102")}) {
		t.Fatalf("yalnız bugün kalmalı: %v", after)
	}
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM logs").Scan(&n); err != nil || n != 2000 {
		t.Fatalf("bugünün satırları: %d %v", n, err)
	}
}

func TestCapFromSettings(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	capFn := SettingsCap(settings.NewStore(conn))
	if c, err := capFn(ctx); err != nil || c != 0 {
		t.Fatalf("ayar yokken 0: %d %v", c, err)
	}
	if err := conn.Exec(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('retention.disk_cap_gb', '12', now64(3))`); err != nil {
		t.Fatal(err)
	}
	if c, err := capFn(ctx); err != nil || c != 12_000_000_000 {
		t.Fatalf("12 GB: %d %v", c, err)
	}
}

func TestJanitor_RetentionRealPartitions(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	today := time.Now().UTC().Truncate(24 * time.Hour)
	var ids []string
	for _, d := range []int{40, 10, 0} {
		day := today.AddDate(0, 0, -d)
		ids = append(ids, day.Format("20060102"))
		q := fmt.Sprintf("INSERT INTO logs (ts, received_at, devid, type) SELECT toDateTime64('%s', 3, 'UTC'), now64(3), 'FG', 'traffic' FROM numbers(10)", day.Add(time.Hour).Format("2006-01-02 15:04:05"))
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	db := NewCHStore(conn)
	noCap := func(context.Context) (uint64, error) { return 0, nil }
	j := NewJanitor(db, noCap, nil, nil)
	j.RawDays = func(context.Context) (int64, error) { return 0, nil }
	if got, err := j.RunOnce(ctx); err != nil || len(got) != 0 {
		t.Fatalf("N=0: %v %v", got, err)
	}
	j.RawDays = func(context.Context) (int64, error) { return 30, nil }
	got, err := j.RunOnce(ctx)
	if err != nil || !slices.Equal(got, ids[:1]) {
		t.Fatalf("N=30 drops=%v err=%v", got, err)
	}
	after, _ := db.Partitions(ctx)
	if !slices.Equal(after, ids[1:]) {
		t.Fatalf("kalan: %v", after)
	}
}
