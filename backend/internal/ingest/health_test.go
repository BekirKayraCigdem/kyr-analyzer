package ingest

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/settings"
)

func checkHealth(t *testing.T, h Health, now time.Time) error {
	t.Helper()
	path := filepath.Join(t.TempDir(), "health.json")
	if err := WriteHealth(path, h); err != nil {
		t.Fatal(err)
	}
	return CheckHealth(path, now)
}

func TestHealthQuietIsHealthy(t *testing.T) {
	now := time.Now()
	if err := checkHealth(t, Health{Updated: now.Add(-5 * time.Second)}, now); err != nil {
		t.Fatalf("beklenen nil: %v", err)
	}
}

func TestHealthStuckSpool(t *testing.T) {
	now := time.Now()
	err := checkHealth(t, Health{Updated: now.Add(-5 * time.Second), LastWriteOK: now.Add(-61 * time.Second), SpoolBytes: 4096}, now)
	if err == nil || !strings.Contains(err.Error(), "spool") {
		t.Fatalf("spool hatası bekleniyordu: %v", err)
	}
}

func TestHealthSpoolButWriting(t *testing.T) {
	now := time.Now()
	if err := checkHealth(t, Health{Updated: now.Add(-5 * time.Second), LastWriteOK: now.Add(-10 * time.Second), SpoolBytes: 4096}, now); err != nil {
		t.Fatalf("beklenen nil: %v", err)
	}
}

func TestHealthStaleFile(t *testing.T) {
	now := time.Now()
	if err := checkHealth(t, Health{Updated: now.Add(-61 * time.Second)}, now); err == nil {
		t.Fatal("bayat dosya hata vermeli")
	}
}

func TestHealthMissingFile(t *testing.T) {
	if err := CheckHealth(filepath.Join(t.TempDir(), "health.json"), time.Now()); err == nil {
		t.Fatal("eksik dosya hata vermeli")
	}
}

func TestHealthCorruptFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	if err := os.WriteFile(path, []byte("{"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := CheckHealth(path, time.Now()); err == nil {
		t.Fatal("bozuk dosya hata vermeli")
	}
}

func TestHealthRoundTripMillis(t *testing.T) {
	path := filepath.Join(t.TempDir(), "health.json")
	ts := time.UnixMilli(1700000000123)
	if err := WriteHealth(path, Health{Updated: ts, LastWriteOK: ts, SpoolBytes: 7}); err != nil {
		t.Fatal(err)
	}
	b, _ := os.ReadFile(path)
	for _, k := range []string{`"updated":1700000000123`, `"last_write_ok":1700000000123`, `"spool_bytes":7`} {
		if !strings.Contains(string(b), k) {
			t.Errorf("%s yok: %s", k, b)
		}
	}
}

func TestPipeline_LastWriteOK(t *testing.T) {
	sink := &fakeSink{}
	p := NewPipeline(PipelineConfig{}, sink, newSpool(t), &Counters{})
	if !p.LastWriteOK().IsZero() {
		t.Fatal("başlangıçta sıfır olmalı")
	}
	sink.failN = 1
	p.flush(context.Background(), []model.Message{fgMsg("A", 1)})
	if !p.LastWriteOK().IsZero() {
		t.Fatal("başarısız insert değeri değiştirmemeli")
	}
	p.open.Store(false)
	p.flush(context.Background(), []model.Message{fgMsg("A", 2)})
	if p.LastWriteOK().IsZero() {
		t.Fatal("başarılı flush sonrası sıfır olmamalı")
	}
}

func TestPipeline_LastWriteOK_Replay(t *testing.T) {
	sp := newSpool(t)
	if err := sp.Write([]model.Message{fgMsg("A", 1)}); err != nil {
		t.Fatal(err)
	}
	sink := &fakeSink{failN: 1}
	p := NewPipeline(PipelineConfig{}, sink, sp, &Counters{})
	p.replayOne(context.Background())
	if !p.LastWriteOK().IsZero() {
		t.Fatal("başarısız aktarım değeri değiştirmemeli")
	}
	p.replayOne(context.Background())
	if p.LastWriteOK().IsZero() {
		t.Fatal("başarılı aktarım sonrası sıfır olmamalı")
	}
}

func TestPipeline_LastWriteOK_ReplayAllFiltered(t *testing.T) {
	sp := newSpool(t)
	if err := sp.Write([]model.Message{fgMsg("A", 1)}); err != nil {
		t.Fatal(err)
	}
	sink := &fakeSink{}
	p := NewPipeline(PipelineConfig{}, sink, sp, &Counters{})
	p.SetOptions(IngestOptions{StoreRaw: true, Rules: []settings.Rule{{Type: "traffic"}}})
	p.replayOne(context.Background())
	if sink.rows() != 0 || p.LastWriteOK().IsZero() {
		t.Fatalf("insert yok ama yazım başarılı sayılmalı: rows=%d", sink.rows())
	}
}

func TestHealthStuckSinceBoot(t *testing.T) {
	now := time.Now()
	err := checkHealth(t, Health{Updated: now, Started: now.Add(-61 * time.Second), SpoolBytes: 4096}, now)
	if err == nil || !strings.Contains(err.Error(), "spool") {
		t.Fatalf("spool hatası bekleniyordu: %v", err)
	}
}

func TestHealthRecentBootWithSpool(t *testing.T) {
	now := time.Now()
	if err := checkHealth(t, Health{Updated: now, Started: now.Add(-10 * time.Second), SpoolBytes: 4096}, now); err != nil {
		t.Fatalf("beklenen nil: %v", err)
	}
}

func TestHealthEmptySpoolOldBoot(t *testing.T) {
	now := time.Now()
	if err := checkHealth(t, Health{Updated: now, Started: now.Add(-time.Hour)}, now); err != nil {
		t.Fatalf("beklenen nil: %v", err)
	}
}

func TestPipeline_HeartbeatAdvancesWhenIdle(t *testing.T) {
	p := NewPipeline(PipelineConfig{HeartbeatInterval: 10 * time.Millisecond}, &fakeSink{}, newSpool(t), &Counters{})
	first := p.Heartbeat()
	if first.IsZero() {
		t.Fatal("kurulumda nabız ayarlanmalı")
	}
	in := make(chan model.Message)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- p.Run(ctx, in) }()
	waitFor(t, func() bool { return p.Heartbeat().After(first) })
	cancel()
	<-done
}
