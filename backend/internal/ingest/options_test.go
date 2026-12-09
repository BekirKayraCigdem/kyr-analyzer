package ingest

import (
	"context"
	"fmt"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/settings"
)

func TestRuleMatch(t *testing.T) {
	l := model.Log{Type: "traffic", Subtype: "forward", Action: "accept"}
	cases := []struct {
		r    settings.Rule
		want bool
	}{
		{settings.Rule{Type: "traffic"}, true},
		{settings.Rule{Type: "traffic", Subtype: "forward"}, true},
		{settings.Rule{Type: "traffic", Subtype: "forward", Action: "accept"}, true},
		{settings.Rule{Action: "accept"}, true},
		{settings.Rule{Subtype: "forward", Action: "deny"}, false},
		{settings.Rule{Type: "utm"}, false},
		{settings.Rule{Type: "Traffic"}, false}, // birebir eşitlik
		{settings.Rule{}, false},                // tümü boş kural hiçbir şeye uymaz (kayıpsızlık)
	}
	for _, c := range cases {
		if got := ruleMatch(c.r, &l); got != c.want {
			t.Errorf("%+v: %v, want %v", c.r, got, c.want)
		}
	}
}

func fgMsgT(devid, typ, subtype, action string, i int) model.Message {
	m := mkMsg(fmt.Sprintf(`<189>date=2024-05-01 time=10:00:00 devname="fw-%s" devid="%s" logid="0000000013" type="%s" subtype="%s" level="notice" action="%s" msg="n%d"`, devid, devid, typ, subtype, action, i))
	m.Received = time.Now()
	return m
}

func TestPipeline_SetOptions_FilterAndRaw(t *testing.T) {
	s := &fakeSink{}
	c := &Counters{}
	p := NewPipeline(PipelineConfig{BatchMaxRows: 1000, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, newSpool(t), c)
	if o := p.Options(); !o.StoreRaw || len(o.Rules) != 0 {
		t.Fatalf("varsayılan seçenekler: %+v", o)
	}

	p.flush(t.Context(), []model.Message{fgMsgT("A", "traffic", "forward", "accept", 1)})
	if s.rows() != 1 || s.logs[0].Raw == "" {
		t.Fatalf("varsayılanda raw saklanmalı: %+v", s.logs)
	}

	p.SetOptions(IngestOptions{StoreRaw: false, Rules: []settings.Rule{{Type: "traffic", Action: "accept"}}})
	p.flush(t.Context(), []model.Message{
		fgMsgT("A", "traffic", "forward", "accept", 2), // filtrelenir
		fgMsgT("A", "traffic", "forward", "deny", 3),
		fgMsgT("A", "utm", "ips", "accept", 4),
		fgMsgT("A", "traffic", "local", "accept", 5), // filtrelenir
		mkMsg("<189>garbage"),
	})
	if got := c.Filtered.Load(); got != 2 {
		t.Fatalf("Filtered = %d, want 2", got)
	}
	if got := c.Snapshot().Filtered; got != 2 {
		t.Fatalf("Snapshot.Filtered = %d", got)
	}
	if d := c.Delta(model.Stats{Filtered: 1}); d.Filtered != 1 {
		t.Fatalf("Delta.Filtered = %d", d.Filtered)
	}
	if s.rows() != 4 || c.Written.Load() != 4 {
		t.Fatalf("rows=%d written=%d", s.rows(), c.Written.Load())
	}
	for _, l := range s.logs[1:] {
		if l.Type == "traffic" && l.Action == "accept" {
			t.Fatalf("filtrelenmesi gereken satır yazıldı: %+v", l)
		}
		if l.Type == "unparsed" {
			if l.Raw != "<189>garbage" {
				t.Fatalf("ayrıştırılamayan satırın ham mesajı korunmalı: %q", l.Raw)
			}
			continue
		}
		if l.Raw != "" {
			t.Fatalf("StoreRaw=false iken raw boş olmalı: %q", l.Raw)
		}
	}

	// Tekrar açılınca raw geri gelir, kurallar kalkar.
	p.SetOptions(IngestOptions{StoreRaw: true})
	p.flush(t.Context(), []model.Message{fgMsgT("A", "traffic", "forward", "accept", 6)})
	last := s.logs[len(s.logs)-1]
	if last.Raw == "" || c.Filtered.Load() != 2 {
		t.Fatalf("raw=%q filtered=%d", last.Raw, c.Filtered.Load())
	}
}

// Filtrelenen satırlar spool'a da gitmez; spool'dan aktarımda güncel seçenekler uygulanır.
func TestPipeline_FilteredNotSpooled(t *testing.T) {
	s := &fakeSink{failN: 1}
	c := &Counters{}
	sp := newSpool(t)
	p := NewPipeline(PipelineConfig{BatchMaxRows: 1000, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	p.SetOptions(IngestOptions{StoreRaw: true, Rules: []settings.Rule{{Subtype: "local"}}})
	p.flush(t.Context(), []model.Message{
		fgMsgT("A", "traffic", "local", "accept", 1),
		fgMsgT("A", "traffic", "forward", "accept", 2),
		fgMsgT("A", "traffic", "forward", "deny", 3),
	})
	if c.Spooled.Load() != 2 || c.Filtered.Load() != 1 {
		t.Fatalf("spooled=%d filtered=%d", c.Spooled.Load(), c.Filtered.Load())
	}
	p.SetOptions(IngestOptions{StoreRaw: false, Rules: []settings.Rule{{Action: "deny"}}})
	if !p.replayOne(t.Context()) {
		t.Fatal("aktarım başarısız")
	}
	if s.rows() != 1 || s.logs[0].Action != "accept" || s.logs[0].Raw != "" {
		t.Fatalf("aktarılan: %+v", s.logs)
	}
	if c.Filtered.Load() != 2 || c.SpoolReplayed.Load() != 2 {
		t.Fatalf("filtered=%d replayed=%d", c.Filtered.Load(), c.SpoolReplayed.Load())
	}
}

// SetOptions ingest çalışırken eşzamanlı çağrılabilir (-race).
func TestPipeline_SetOptionsConcurrent(t *testing.T) {
	s := &fakeSink{}
	c := &Counters{}
	p := NewPipeline(PipelineConfig{BatchMaxRows: 5, BatchMaxWait: 5 * time.Millisecond, ReplayInterval: time.Hour}, s, newSpool(t), c)
	in := make(chan model.Message, 100)
	done := make(chan error, 1)
	ctx, cancel := context.WithCancel(context.Background())
	go func() { done <- p.Run(ctx, in) }()
	stop := make(chan struct{})
	go func() {
		for i := 0; ; i++ {
			select {
			case <-stop:
				return
			default:
			}
			p.SetOptions(IngestOptions{StoreRaw: i%2 == 0, Rules: []settings.Rule{{Type: "x"}}})
		}
	}()
	for i := 0; i < 50; i++ {
		in <- fgMsgT("A", "traffic", "forward", "accept", i)
	}
	waitFor(t, func() bool { return s.rows() == 50 })
	close(stop)
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
}

// Başarısız spool tekrarları filtrelenen satırları yeniden saymaz: iki hata,
// sonra başarı -> N satır bir kez sayılır.
func TestPipeline_ReplayFilteredCountedOnce(t *testing.T) {
	s := &fakeSink{failN: 1}
	c := &Counters{}
	p := NewPipeline(PipelineConfig{BatchMaxRows: 1000, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, newSpool(t), c)
	p.flush(t.Context(), []model.Message{
		fgMsgT("A", "traffic", "forward", "deny", 1),
		fgMsgT("A", "traffic", "forward", "deny", 2),
		fgMsgT("A", "traffic", "forward", "accept", 3),
	})
	if c.Spooled.Load() != 3 || c.Filtered.Load() != 0 {
		t.Fatalf("spooled=%d filtered=%d", c.Spooled.Load(), c.Filtered.Load())
	}
	p.SetOptions(IngestOptions{StoreRaw: true, Rules: []settings.Rule{{Action: "deny"}}})
	s.mu.Lock()
	s.failN = 2
	s.mu.Unlock()
	for i := 0; i < 2; i++ {
		if p.replayOne(t.Context()) {
			t.Fatal("başarısız olmalıydı")
		}
	}
	if c.Filtered.Load() != 0 {
		t.Fatalf("başarısız tekrarlar saydı: %d", c.Filtered.Load())
	}
	if !p.replayOne(t.Context()) {
		t.Fatal("aktarım başarısız")
	}
	if c.Filtered.Load() != 2 || s.rows() != 1 || c.SpoolReplayed.Load() != 3 {
		t.Fatalf("filtered=%d rows=%d replayed=%d", c.Filtered.Load(), s.rows(), c.SpoolReplayed.Load())
	}
}

// Tüm satırları filtrelenen spool dosyası insert denemeden silinir; devre kesici kapanmaz.
func TestPipeline_ReplayAllFilteredKeepsBreaker(t *testing.T) {
	s := &fakeSink{failN: 1}
	c := &Counters{}
	sp := newSpool(t)
	p := NewPipeline(PipelineConfig{BatchMaxRows: 1000, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	p.flush(t.Context(), []model.Message{fgMsgT("A", "traffic", "forward", "deny", 1)})
	if !p.open.Load() {
		t.Fatal("devre açık olmalı")
	}
	p.SetOptions(IngestOptions{StoreRaw: true, Rules: []settings.Rule{{Action: "deny"}}})
	attempts := s.attempts
	if !p.replayOne(t.Context()) {
		t.Fatal("dosya işlenmeli")
	}
	if s.attempts != attempts {
		t.Fatal("boş insert denendi")
	}
	if !p.open.Load() {
		t.Fatal("gerçek insert olmadan devre kapandı")
	}
	if c.Filtered.Load() != 1 || c.SpoolReplayed.Load() != 1 || sp.Size() != 0 {
		t.Fatalf("filtered=%d replayed=%d size=%d", c.Filtered.Load(), c.SpoolReplayed.Load(), sp.Size())
	}
}
