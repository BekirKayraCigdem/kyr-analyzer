package settings

import (
	"context"
	"errors"
	"log/slog"
	"strings"
	"sync"
	"testing"
)

type fakeSource struct {
	mu      sync.Mutex
	vals    Values
	applied map[string]string
	marks   []string
	puts    []map[string]any
	loadErr error
}

func (f *fakeSource) Load(context.Context) (Values, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.loadErr != nil {
		return nil, f.loadErr
	}
	return Merge(Defaults(), f.vals), nil
}

func (f *fakeSource) Applied(context.Context) (map[string]string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	out := map[string]string{}
	for k, v := range f.applied {
		out[k] = v
	}
	return out, nil
}

func (f *fakeSource) MarkApplied(_ context.Context, k, v string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.applied[k] = v
	f.marks = append(f.marks, k+"="+v)
	return nil
}

func (f *fakeSource) Put(_ context.Context, m map[string]any) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.puts = append(f.puts, m)
	for k, v := range m {
		f.vals[k] = v
	}
	return nil
}

type hookRec struct {
	calls []any
	fail  int
}

func (h *hookRec) fn(_ context.Context, v any) error {
	h.calls = append(h.calls, v)
	if h.fail > 0 {
		h.fail--
		return errors.New("ddl hata")
	}
	return nil
}

// Önceden uygulanmış tüm varsayılanlar: yalnız değişen anahtar çalışmalı.
func allApplied() map[string]string {
	out := map[string]string{}
	for k, v := range Defaults() {
		out[k] = canonical(v)
	}
	return out
}

func TestApplier_OnlyChangedKeyRuns(t *testing.T) {
	src := &fakeSource{vals: Values{"retention.disk_cap_gb": int64(100)}, applied: allApplied()}
	raw, minute := &hookRec{}, &hookRec{}
	a := NewApplier(src, []Hook{
		{Key: "retention.raw_days", Apply: raw.fn},
		{Key: "retention.minute_days", Apply: minute.fn},
	}, nil, nil)
	ctx := context.Background()
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(raw.calls) != 0 || len(minute.calls) != 0 || len(src.marks) != 0 {
		t.Fatalf("değişiklik yokken kanca çalıştı: %v %v %v", raw.calls, minute.calls, src.marks)
	}
	src.vals["retention.raw_days"] = int64(30)
	if err := a.Tick(ctx); err != nil {
		t.Fatal(err)
	}
	if len(raw.calls) != 1 || raw.calls[0] != int64(30) || len(minute.calls) != 0 {
		t.Fatalf("raw=%v minute=%v", raw.calls, minute.calls)
	}
	if src.applied["retention.raw_days"] != "30" || len(src.marks) != 1 {
		t.Fatalf("applied: %v", src.marks)
	}
	// Sonraki tur: artık eşit, çalışmaz.
	_ = a.Tick(ctx)
	if len(raw.calls) != 1 {
		t.Fatalf("tekrar çalıştı: %v", raw.calls)
	}
}

func TestApplier_FailureRetriedNextTick(t *testing.T) {
	src := &fakeSource{vals: Values{"retention.disk_cap_gb": int64(100), "compression.level": "9", "retention.hour_days": int64(100)},
		applied: allApplied()}
	codec := &hookRec{fail: 1}
	hour := &hookRec{}
	a := NewApplier(src, []Hook{
		{Key: "compression.level", Apply: codec.fn},
		{Key: "retention.hour_days", Apply: hour.fn},
	}, nil, nil)
	ctx := context.Background()
	_ = a.Tick(ctx)
	if len(codec.calls) != 1 || src.applied["compression.level"] != `"3"` {
		t.Fatalf("hata sonrası _applied yazılmamalı: %v %v", codec.calls, src.applied["compression.level"])
	}
	// Bir kancanın hatası diğerini durdurmaz.
	if len(hour.calls) != 1 || src.applied["retention.hour_days"] != "100" {
		t.Fatalf("hour: %v %v", hour.calls, src.applied)
	}
	_ = a.Tick(ctx)
	if len(codec.calls) != 2 || src.applied["compression.level"] != `"9"` {
		t.Fatalf("sonraki turda yeniden denenmeli: %v %v", codec.calls, src.applied)
	}
	if len(hour.calls) != 1 {
		t.Fatalf("hour tekrar çalıştı: %v", hour.calls)
	}
}

func TestApplier_PanicInHookDoesNotCrash(t *testing.T) {
	src := &fakeSource{vals: Values{"retention.disk_cap_gb": int64(100), "retention.raw_days": int64(5)}, applied: allApplied()}
	a := NewApplier(src, []Hook{{Key: "retention.raw_days", Apply: func(context.Context, any) error { panic("boom") }}}, nil, nil)
	_ = a.Tick(context.Background())
	if src.applied["retention.raw_days"] != "0" {
		t.Fatalf("panik sonrası _applied yazıldı: %v", src.applied)
	}
}

// Süreç içi (Local) kancalar _applied eşit olsa da süreç başına bir kez çalışır:
// yeniden başlatılan collector'ın pipeline'ı varsayılanla açılır.
func TestApplier_LocalHookRunsOncePerProcess(t *testing.T) {
	src := &fakeSource{vals: Values{"retention.disk_cap_gb": int64(100), "ingest.store_raw": false}, applied: allApplied()}
	src.applied["ingest.store_raw"] = "false"
	raw := &hookRec{}
	a := NewApplier(src, []Hook{{Key: "ingest.store_raw", Local: true, Apply: raw.fn}}, nil, nil)
	ctx := context.Background()
	_ = a.Tick(ctx)
	if len(raw.calls) != 1 || raw.calls[0] != false || len(src.marks) != 0 {
		t.Fatalf("calls=%v marks=%v", raw.calls, src.marks)
	}
	_ = a.Tick(ctx)
	if len(raw.calls) != 1 {
		t.Fatalf("ikinci turda çalışmamalı: %v", raw.calls)
	}
	src.vals["ingest.store_raw"] = true
	_ = a.Tick(ctx)
	if len(raw.calls) != 2 || src.applied["ingest.store_raw"] != "true" {
		t.Fatalf("değişince çalışmalı ve _applied yazmalı: %v %v", raw.calls, src.applied)
	}
}

func TestApplier_DiskCapComputedOnce(t *testing.T) {
	src := &fakeSource{vals: Values{}, applied: allApplied()}
	calls := 0
	// 50 GB mevcut veri + 200 GB boş -> 50 + 140 = 190 GB.
	usage := func(context.Context) (uint64, uint64, error) { calls++; return 50_000_000_000, 200_000_000_000, nil }
	a := NewApplier(src, nil, usage, nil)
	ctx := context.Background()
	_ = a.Tick(ctx)
	if len(src.puts) != 1 || src.puts[0]["retention.disk_cap_gb"] != int64(190) {
		t.Fatalf("puts: %v", src.puts)
	}
	_ = a.Tick(ctx)
	if len(src.puts) != 1 || calls != 1 {
		t.Fatalf("bir kez yazılmalı: puts=%v calls=%d", src.puts, calls)
	}
}

func TestDefaultDiskCapGB(t *testing.T) {
	cases := []struct {
		used, free uint64
		want       int64
	}{
		{0, 200_000_000_000, 140},
		{600_000_000_000, 400_000_000_000, 880}, // mevcut veri korunur: ilk janitor turu silmez
		{1_999_999_999, 0, 1},                   // aşağı yuvarlanır
		{0, 0, 1},                               // en az 1 GB
		{0, 1_000_000_000, 1},
		{500_000_000, 1_000_000_000, 1}, // 0.5 + 0.7 = 1.2 -> 1
	}
	for _, c := range cases {
		if got := DefaultDiskCapGB(c.used, c.free); got != c.want {
			t.Errorf("used=%d free=%d: %d, want %d", c.used, c.free, got, c.want)
		}
	}
}

// Load ile Put arasında kullanıcı sınırı yazdıysa varsayılan onun üstüne yazılmaz.
func TestApplier_DiskCapNotOverwrittenIfUserSetMeanwhile(t *testing.T) {
	src := &fakeSource{vals: Values{}, applied: allApplied()}
	usage := func(context.Context) (uint64, uint64, error) {
		src.mu.Lock()
		src.vals["retention.disk_cap_gb"] = int64(42) // kullanıcı PUT'u
		src.mu.Unlock()
		return 0, 200_000_000_000, nil
	}
	_ = NewApplier(src, nil, usage, nil).Tick(context.Background())
	if len(src.puts) != 0 {
		t.Fatalf("kullanıcı değeri ezildi: %v", src.puts)
	}
}

func TestApplier_HookErrorLogThrottled(t *testing.T) {
	var buf strings.Builder
	log := slog.New(slog.NewTextHandler(&buf, nil))
	src := &fakeSource{vals: Values{"retention.disk_cap_gb": int64(100), "retention.raw_days": int64(5)}, applied: allApplied()}
	h := &hookRec{fail: 100}
	a := NewApplier(src, []Hook{{Key: "retention.raw_days", Apply: h.fn}}, nil, log)
	for i := 0; i < 5; i++ {
		_ = a.Tick(context.Background())
	}
	if len(h.calls) != 5 {
		t.Fatalf("her turda denenmeli: %d", len(h.calls))
	}
	if n := strings.Count(buf.String(), "ayar uygulanamadı"); n != 1 {
		t.Fatalf("hata logu sınırlanmalı: %d", n)
	}
}

func TestHooks_RejectInvalidValues(t *testing.T) {
	hooks := DDLHooks(nil) // geçersiz değerde bağlantıya dokunulmamalı
	ctx := context.Background()
	for _, c := range []struct {
		key string
		v   any
	}{
		{"retention.minute_days", int64(0)},
		{"retention.hour_days", int64(0)},
		{"retention.raw_days", int64(-1)},
		{"compression.level", "0"},
		{"compression.level", "00"},
		{"compression.level", "23"},
		{"compression.level", 9},
	} {
		for _, h := range hooks {
			if h.Key == c.key {
				if err := h.Apply(ctx, c.v); err == nil {
					t.Errorf("%s=%v kabul edildi", c.key, c.v)
				}
			}
		}
	}
}

func TestApplier_LoadErrorNoHooks(t *testing.T) {
	src := &fakeSource{loadErr: errors.New("ch yok"), applied: map[string]string{}}
	h := &hookRec{}
	a := NewApplier(src, []Hook{{Key: "retention.raw_days", Apply: h.fn}}, nil, nil)
	if err := a.Tick(context.Background()); err == nil || len(h.calls) != 0 {
		t.Fatalf("err=%v calls=%v", err, h.calls)
	}
}

func TestReplaceZstdLevel(t *testing.T) {
	cases := []struct {
		in, want string
		ok       bool
	}{
		{"CODEC(DoubleDelta, ZSTD(3))", "DoubleDelta, ZSTD(9)", true},
		{"CODEC(ZSTD(3))", "ZSTD(9)", true},
		{"CODEC(ZSTD)", "ZSTD(9)", true},
		{"CODEC(Delta(4), ZSTD(1))", "Delta(4), ZSTD(9)", true},
		{"CODEC(LZ4)", "", false},
		{"", "", false},
		{"CODEC(T64, LZ4HC(9))", "", false},
	}
	for _, c := range cases {
		got, ok := replaceZstdLevel(c.in, "9")
		if ok != c.ok || got != c.want {
			t.Errorf("%q: %q %v, want %q %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestReplaceZstdLevel_OtherZstdLike(t *testing.T) {
	if got, ok := replaceZstdLevel("CODEC(ZSTD_QAT(1))", "9"); ok {
		t.Fatalf("ZSTD_QAT değiştirilmemeli: %q", got)
	}
}

func TestHourTables_NoTalkers(t *testing.T) {
	for _, tb := range HourTables {
		if tb == "talkers_1h" {
			t.Fatal("HourTables talkers_1h içermemeli (0011 ile kaldırıldı)")
		}
	}
}

func TestColumnLevel(t *testing.T) {
	cases := []struct{ col, level, want string }{
		{"raw", "1", "6"}, {"raw", "3", "6"}, {"raw", "9", "9"},
		{"msg", "1", "6"}, {"url", "3", "6"}, {"extra", "6", "6"},
		{"ts", "1", "1"}, {"sessionid", "3", "3"}, {"devid", "9", "9"},
	}
	for _, c := range cases {
		if got := columnLevel(c.col, c.level); got != c.want {
			t.Errorf("%s/%s = %s, want %s", c.col, c.level, got, c.want)
		}
	}
	// Delta ön eki korunur, ZSTD seviyesi değişir.
	if got, ok := replaceZstdLevel("CODEC(Delta(8), ZSTD(3))", columnLevel("ts", "9")); !ok || got != "Delta(8), ZSTD(9)" {
		t.Errorf("Delta ön eki: %q %v", got, ok)
	}
}

func TestLogsTTL(t *testing.T) {
	if got := logsTTL(0); got != "toDateTime(ts) + INTERVAL 2 DAY RECOMPRESS CODEC(ZSTD(19))" {
		t.Errorf("raw_days=0: %q", got)
	}
	want := "toDateTime(ts) + INTERVAL 2 DAY RECOMPRESS CODEC(ZSTD(19)), toDateTime(ts) + INTERVAL 30 DAY DELETE"
	if got := logsTTL(30); got != want {
		t.Errorf("raw_days=30: %q", got)
	}
}
