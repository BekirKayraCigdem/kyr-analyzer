package settings

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"os"
	"testing"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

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

func TestStore_PutLoadApplied(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	s := NewStore(conn)

	v, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v["retention.raw_days"] != int64(0) || v["profile"] != "balanced" || v["ingest.store_raw"] != true {
		t.Fatalf("varsayılanlar: %v", v)
	}

	if err := s.Put(ctx, map[string]any{"retention.raw_days": int64(30), "profile": "long",
		"filters.rules": []Rule{{Type: "traffic", Action: "accept"}}}); err != nil {
		t.Fatal(err)
	}
	v, _ = s.Load(ctx)
	if v["retention.raw_days"] != int64(30) || v["profile"] != "long" {
		t.Fatalf("Put sonrası: %v", v)
	}
	if rs := v["filters.rules"].([]Rule); len(rs) != 1 || rs[0].Action != "accept" {
		t.Fatalf("kurallar: %v", v["filters.rules"])
	}

	// Ardışık Put'lar (aynı milisaniye dahil): son değer kazanır.
	for i := int64(1); i <= 20; i++ {
		if err := s.Put(ctx, map[string]any{"retention.raw_days": i}); err != nil {
			t.Fatal(err)
		}
	}
	v, _ = s.Load(ctx)
	if v["retention.raw_days"] != int64(20) {
		t.Fatalf("son değer kazanmalı: %v", v["retention.raw_days"])
	}

	// Geçersiz değer / bilinmeyen anahtar: hiçbir şey yazılmaz.
	if err := s.Put(ctx, map[string]any{"retention.raw_days": int64(7), "nope": int64(1)}); err == nil {
		t.Fatal("bilinmeyen anahtar kabul edildi")
	}
	if err := s.Put(ctx, map[string]any{"retention.raw_days": int64(-5)}); err == nil {
		t.Fatal("geçersiz değer kabul edildi")
	}
	v, _ = s.Load(ctx)
	if v["retention.raw_days"] != int64(20) {
		t.Fatalf("hatalı Put yazdı: %v", v["retention.raw_days"])
	}

	// Bilinmeyen / _applied satırlar Load'u bozmaz ve görünmez.
	if err := conn.Exec(ctx, `INSERT INTO settings (key, value, updated_at) VALUES ('old.key','1',now64(3)), ('retention.hour_days','"bozuk"',now64(3))`); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkApplied(ctx, "retention.raw_days", "20"); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkApplied(ctx, "retention.raw_days", "21"); err != nil {
		t.Fatal(err)
	}
	v, err = s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v["retention.hour_days"] != int64(730) {
		t.Fatalf("bozuk değer varsayılana düşmeli: %v", v["retention.hour_days"])
	}
	for k := range v {
		if _, ok := Lookup(k); !ok {
			t.Fatalf("Load bilinmeyen anahtar döndü: %s", k)
		}
	}
	ap, err := s.Applied(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if len(ap) != 1 || ap["retention.raw_days"] != "21" {
		t.Fatalf("applied: %v", ap)
	}
}

func TestStore_PutSingleBatchSameTimestamp(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	s := NewStore(conn)
	if err := s.Put(ctx, map[string]any{"retention.raw_days": int64(1), "retention.minute_days": int64(2), "profile": "long"}); err != nil {
		t.Fatal(err)
	}
	var n uint64
	if err := conn.QueryRow(ctx, "SELECT uniqExact(updated_at) FROM settings").Scan(&n); err != nil {
		t.Fatal(err)
	}
	if n != 1 {
		t.Fatalf("tek Put tek updated_at kullanmalı, %d", n)
	}
	var parts uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM system.parts WHERE database = currentDatabase() AND table = 'settings' AND active").Scan(&parts); err != nil {
		t.Fatal(err)
	}
	if parts != 1 {
		t.Fatalf("tek INSERT tek parça: %d", parts)
	}
}

func TestStore_NextTimeStrictlyIncreasing(t *testing.T) {
	s := NewStore(nil)
	prev := s.next()
	for i := 0; i < 1000; i++ {
		n := s.next()
		if !n.After(prev) {
			t.Fatalf("artmıyor: %v <= %v", n, prev)
		}
		prev = n
	}
}

// FINAL kanıtı: yeni updated_at'li satır ÖNCE, eski updated_at'li satır SONRA
// eklenir. FINAL olmadan son eklenen (eski) satır kazanırdı.
func TestStore_FinalPicksNewestUpdatedAt(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	s := NewStore(conn)
	_ = conn.Exec(ctx, "SYSTEM STOP MERGES settings")
	ins := func(k, v, ts string) {
		t.Helper()
		if err := conn.Exec(ctx, "INSERT INTO settings (key, value, updated_at) VALUES (?, ?, toDateTime64(?, 3, 'UTC'))", k, v, ts); err != nil {
			t.Fatal(err)
		}
	}
	// Okuma sırası parça sırasına bağlı olabileceğinden iki yönü de dener:
	// raw_days'te yeni önce, minute_days'te yeni sonra eklenir.
	for _, k := range []string{"retention.raw_days", "_applied.retention.raw_days"} {
		ins(k, "30", "2026-01-02 00:00:00")
		ins(k, "10", "2026-01-01 00:00:00")
	}
	for _, k := range []string{"retention.minute_days", "_applied.retention.minute_days"} {
		ins(k, "10", "2026-01-01 00:00:00")
		ins(k, "30", "2026-01-02 00:00:00")
	}

	var n uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM settings WHERE key = 'retention.raw_days'").Scan(&n); err != nil || n != 2 {
		t.Fatalf("iki ayrı satır bekleniyordu (birleşme yok): %d %v", n, err)
	}
	v, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v["retention.raw_days"] != int64(30) || v["retention.minute_days"] != int64(30) {
		t.Fatalf("Load en yeni updated_at'i seçmeli: %v %v", v["retention.raw_days"], v["retention.minute_days"])
	}
	ap, err := s.Applied(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ap["retention.raw_days"] != "30" || ap["retention.minute_days"] != "30" {
		t.Fatalf("Applied en yeni updated_at'i seçmeli: %v", ap)
	}
}
