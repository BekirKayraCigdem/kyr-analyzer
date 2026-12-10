package settings

import (
	"context"
	"strings"
	"testing"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

func hookByKey(t *testing.T, hooks []Hook, key string) Hook {
	t.Helper()
	for _, h := range hooks {
		if h.Key == key {
			return h
		}
	}
	t.Fatalf("kanca yok: %s", key)
	return Hook{}
}

func showCreate(t *testing.T, conn driver.Conn, table string) string {
	t.Helper()
	var s string
	if err := conn.QueryRow(context.Background(), "SHOW CREATE TABLE "+table).Scan(&s); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestHooks_RawDaysTTL(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	h := hookByKey(t, DDLHooks(conn), "retention.raw_days")
	// İlk açılış: TTL yokken 0 uygulamak hata vermemeli (idempotent).
	if err := h.Apply(ctx, int64(0)); err != nil {
		t.Fatalf("TTL yokken REMOVE: %v", err)
	}
	if err := h.Apply(ctx, int64(30)); err != nil {
		t.Fatal(err)
	}
	s := showCreate(t, conn, "logs")
	if !strings.Contains(s, "TTL toDateTime(ts) + toIntervalDay(30)") {
		t.Fatalf("TTL yok: %s", s)
	}
	if !strings.Contains(s, "ttl_only_drop_parts = 1") {
		t.Fatalf("0008 ttl_only_drop_parts yok: %s", s)
	}
	if err := h.Apply(ctx, int64(30)); err != nil {
		t.Fatalf("tekrar: %v", err)
	}
	if err := h.Apply(ctx, int64(0)); err != nil {
		t.Fatal(err)
	}
	if s := showCreate(t, conn, "logs"); strings.Contains(s, "TTL ") {
		t.Fatalf("TTL kalktı sanılıyordu: %s", s)
	}
	if err := h.Apply(ctx, int64(0)); err != nil {
		t.Fatalf("ikinci REMOVE: %v", err)
	}
	var muts uint64
	if err := conn.QueryRow(ctx, "SELECT count() FROM system.mutations WHERE database = currentDatabase() AND table = 'logs'").Scan(&muts); err != nil {
		t.Fatal(err)
	}
	if muts != 0 {
		t.Fatalf("TTL değişimi mutasyon başlatmamalı (materialize_ttl_after_modify = 0): %d", muts)
	}
}

func TestHooks_RollupTTL(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	hooks := DDLHooks(conn)
	if err := hookByKey(t, hooks, "retention.minute_days").Apply(ctx, int64(45)); err != nil {
		t.Fatal(err)
	}
	if s := showCreate(t, conn, "events_1m"); !strings.Contains(s, "TTL minute + toIntervalDay(45)") {
		t.Fatalf("events_1m: %s", s)
	}
	if err := hookByKey(t, hooks, "retention.hour_days").Apply(ctx, int64(400)); err != nil {
		t.Fatal(err)
	}
	for _, tb := range HourTables {
		if s := showCreate(t, conn, tb); !strings.Contains(s, "TTL hour + toIntervalDay(400)") {
			t.Fatalf("%s: %s", tb, s)
		}
	}
	// IP özetleri: ips_1h saat, ips_1d gün kolonuyla aynı süreyi alır.
	if s := showCreate(t, conn, "ips_1h"); !strings.Contains(s, "TTL hour + toIntervalDay(400)") {
		t.Fatalf("ips_1h: %s", s)
	}
	if s := showCreate(t, conn, "ips_1d"); !strings.Contains(s, "TTL day + toIntervalDay(400)") {
		t.Fatalf("ips_1d: %s", s)
	}
	// Yükseltme: yeni tablolar 730 günle gelir (migration varsayılanı) ama
	// _applied zaten 400'dür. Kanca Local olduğundan süreç başına bir kez çalışır
	// ve yalnız TTL'i farklı olan tabloları değiştirir.
	if !hookByKey(t, hooks, "retention.hour_days").Local {
		t.Fatal("retention.hour_days Local olmalı (yükseltmede yeni tablolara uygulanır)")
	}
	mutations := func(tb string) uint64 {
		var n uint64
		if err := conn.QueryRow(ctx, "SELECT count() FROM system.mutations WHERE database = currentDatabase() AND table = ?", tb).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := mutations("events_1h")
	if before == 0 {
		t.Fatal("ilk MODIFY TTL mutasyon kaydı bırakmalıydı (ölçüt geçersiz)")
	}
	for _, q := range []string{"ALTER TABLE ips_1h MODIFY TTL hour + INTERVAL 730 DAY", "ALTER TABLE ips_1d MODIFY TTL day + INTERVAL 730 DAY"} {
		if err := conn.Exec(ctx, q); err != nil {
			t.Fatal(err)
		}
	}
	if err := hookByKey(t, hooks, "retention.hour_days").Apply(ctx, int64(400)); err != nil {
		t.Fatalf("tekrar: %v", err)
	}
	if s := showCreate(t, conn, "ips_1h"); !strings.Contains(s, "TTL hour + toIntervalDay(400)") {
		t.Fatalf("ips_1h yeniden uygulanmadı: %s", s)
	}
	if s := showCreate(t, conn, "ips_1d"); !strings.Contains(s, "TTL day + toIntervalDay(400)") {
		t.Fatalf("ips_1d yeniden uygulanmadı: %s", s)
	}
	if after := mutations("events_1h"); after != before {
		t.Errorf("TTL'i zaten doğru olan events_1h yeniden değiştirildi: mutasyon %d -> %d", before, after)
	}
}

func TestHooks_CompressionLevel(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	h := hookByKey(t, DDLHooks(conn), "compression.level")
	if err := h.Apply(ctx, "9"); err != nil {
		t.Fatal(err)
	}
	codecs := map[string]string{}
	rows, err := conn.Query(ctx, "SELECT name, compression_codec FROM system.columns WHERE database = currentDatabase() AND table = 'logs'")
	if err != nil {
		t.Fatal(err)
	}
	for rows.Next() {
		var n, c string
		if err := rows.Scan(&n, &c); err != nil {
			t.Fatal(err)
		}
		codecs[n] = c
	}
	_ = rows.Close()
	if codecs["ts"] != "CODEC(DoubleDelta, ZSTD(9))" || codecs["received_at"] != "CODEC(DoubleDelta, ZSTD(9))" {
		t.Fatalf("ön ek korunmalı: ts=%q received_at=%q", codecs["ts"], codecs["received_at"])
	}
	for n, c := range codecs {
		if strings.Contains(c, "ZSTD") && !strings.Contains(c, "ZSTD(9)") {
			t.Errorf("%s: %s", n, c)
		}
	}
	if codecs["raw"] != "CODEC(ZSTD(9))" {
		t.Fatalf("raw: %q", codecs["raw"])
	}
	// Tekrar uygulamak (değişiklik yok) hata vermez.
	if err := h.Apply(ctx, "9"); err != nil {
		t.Fatal(err)
	}
	if err := h.Apply(ctx, "1"); err != nil {
		t.Fatal(err)
	}
	var c string
	if err := conn.QueryRow(ctx, "SELECT compression_codec FROM system.columns WHERE database = currentDatabase() AND table = 'logs' AND name = 'ts'").Scan(&c); err != nil {
		t.Fatal(err)
	}
	if c != "CODEC(DoubleDelta, ZSTD(1))" {
		t.Fatalf("ts: %q", c)
	}
}

func TestApplier_Integration(t *testing.T) {
	conn := newTestDB(t)
	ctx := context.Background()
	s := NewStore(conn)
	if err := s.Put(ctx, map[string]any{"retention.raw_days": int64(14)}); err != nil {
		t.Fatal(err)
	}
	free := DiskFreeFunc(conn)
	a := NewApplier(s, DDLHooks(conn), func(ctx context.Context) (uint64, uint64, error) {
		f, err := free(ctx)
		return 0, f, err
	}, nil)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(showCreate(t, conn, "logs"), "toIntervalDay(14)") {
		t.Fatal("raw_days uygulanmadı")
	}
	ap, err := s.Applied(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if ap["retention.raw_days"] != "14" || ap["compression.level"] != `"3"` || ap["retention.hour_days"] != "730" {
		t.Fatalf("applied: %v", ap)
	}
	v, err := s.Load(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if v["retention.disk_cap_gb"].(int64) < 1 {
		t.Fatalf("disk sınırı hesaplanmalı: %v", v["retention.disk_cap_gb"])
	}
}
