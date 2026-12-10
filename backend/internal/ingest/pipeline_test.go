package ingest

import (
	"context"
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/store"
)

var _ Sink = (*store.Writer)(nil)

type fakeSink struct {
	mu       sync.Mutex
	failN    int
	calls    []int
	logs     []model.Log
	upserts  [][]model.Device
	upsertFn int
	failIf   func([]model.Log) bool
	attempts int
}

func (f *fakeSink) InsertLogs(_ context.Context, l []model.Log) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.attempts++
	if f.failIf != nil && f.failIf(l) {
		return errors.New("poison")
	}
	if f.failN > 0 {
		f.failN--
		return errors.New("down")
	}
	f.calls = append(f.calls, len(l))
	f.logs = append(f.logs, l...)
	return nil
}

func (f *fakeSink) UpsertDevices(_ context.Context, d []model.Device) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.upsertFn > 0 {
		f.upsertFn--
		return errors.New("down")
	}
	f.upserts = append(f.upserts, append([]model.Device(nil), d...))
	return nil
}

func (f *fakeSink) rows() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.logs)
}

func fgMsg(devid string, i int) model.Message {
	m := mkMsg(fmt.Sprintf(`<189>date=2024-05-01 time=10:00:00 devname="fw-%s" devid="%s" logid="0000000013" type="traffic" subtype="forward" level="notice" msg="n%d"`, devid, devid, i))
	m.Received = time.Now()
	return m
}

func startPipe(t *testing.T, cfg PipelineConfig, sink Sink, sp *Spool, c *Counters) (chan model.Message, context.CancelFunc, chan error) {
	t.Helper()
	in := make(chan model.Message, 100)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	p := NewPipeline(cfg, sink, sp, c)
	go func() { done <- p.Run(ctx, in) }()
	return in, cancel, done
}

func newSpool(t *testing.T) *Spool {
	sp, err := OpenSpool(t.TempDir(), 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	return sp
}

func waitFor(t *testing.T, cond func() bool) {
	t.Helper()
	for i := 0; i < 300; i++ {
		if cond() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatal("zaman aşımı")
}

func TestPipeline_FlushByRows(t *testing.T) {
	s := &fakeSink{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxRows: 3, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, newSpool(t), &Counters{})
	for i := 0; i < 7; i++ {
		in <- fgMsg("A", i)
	}
	waitFor(t, func() bool { return s.rows() == 6 })
	cancel()
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if fmt.Sprint(s.calls) != "[3 3 1]" {
		t.Fatalf("calls=%v", s.calls)
	}
}

func TestPipeline_FlushByTime(t *testing.T) {
	s := &fakeSink{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: 50 * time.Millisecond, ReplayInterval: time.Hour}, s, newSpool(t), &Counters{})
	defer func() { cancel(); <-done }()
	in <- fgMsg("A", 1)
	time.Sleep(150 * time.Millisecond)
	if s.rows() != 1 {
		t.Fatalf("rows=%d", s.rows())
	}
}

func TestPipeline_SinkDownThenUp(t *testing.T) {
	s := &fakeSink{failN: 3}
	sp := newSpool(t)
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxRows: 5, BatchMaxWait: 20 * time.Millisecond, ReplayInterval: 20 * time.Millisecond}, s, sp, c)
	const n = 20
	for i := 0; i < n; i++ {
		in <- fgMsg("A", i)
		time.Sleep(5 * time.Millisecond)
	}
	waitFor(t, func() bool { _, _, ok, _ := sp.Oldest(); return s.rows() == n && !ok })
	cancel()
	<-done
	if s.rows() != n || sp.Size() != 0 {
		t.Fatalf("rows=%d spool=%d", s.rows(), sp.Size())
	}
	st := c.Snapshot()
	if st.Written != n || st.Spooled == 0 || st.Dropped != 0 || st.SpoolReplayed != st.Spooled || st.Received != n {
		t.Fatalf("%+v", st)
	}
}

func TestPipeline_ShutdownFlush(t *testing.T) {
	s := &fakeSink{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, newSpool(t), &Counters{})
	in <- fgMsg("A", 1)
	in <- fgMsg("A", 2)
	time.Sleep(50 * time.Millisecond)
	cancel()
	<-done
	if s.rows() != 2 {
		t.Fatalf("rows=%d", s.rows())
	}
}

func TestPipeline_ChannelClosedFlushes(t *testing.T) {
	s := &fakeSink{}
	in, _, done := startPipe(t, PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, newSpool(t), &Counters{})
	in <- fgMsg("A", 1)
	close(in)
	<-done
	if s.rows() != 1 {
		t.Fatalf("rows=%d", s.rows())
	}
}

func TestPipeline_StartupReplaysExistingSpool(t *testing.T) {
	dir := t.TempDir()
	sp, err := OpenSpool(dir, 1<<30)
	if err != nil {
		t.Fatal(err)
	}
	for f := 0; f < 3; f++ {
		var ms []model.Message
		for i := 0; i < 4; i++ {
			ms = append(ms, fgMsg("A", f*10+i))
		}
		if err := sp.Write(ms); err != nil {
			t.Fatal(err)
		}
	}
	sp, err = OpenSpool(dir, 1<<30) // yeniden başlatmayı simüle et
	if err != nil {
		t.Fatal(err)
	}
	s := &fakeSink{}
	c := &Counters{}
	_, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: 10 * time.Millisecond}, s, sp, c)
	waitFor(t, func() bool { return s.rows() == 12 })
	cancel()
	<-done
	if c.Snapshot().SpoolReplayed != 12 || sp.Size() != 0 {
		t.Fatalf("%+v size=%d", c.Snapshot(), sp.Size())
	}
}

func TestPipeline_DeviceUpsert(t *testing.T) {
	s := &fakeSink{upsertFn: 1}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: 20 * time.Millisecond, ReplayInterval: time.Hour}, s, newSpool(t), &Counters{})
	in <- fgMsg("A", 1)
	in <- fgMsg("B", 2)
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.upserts) > 0 })
	cancel()
	<-done
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(s.upserts[0]) != 2 {
		t.Fatalf("upserts=%+v", s.upserts)
	}
}

func TestPipeline_UnparsedCounted(t *testing.T) {
	s := &fakeSink{}
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: 20 * time.Millisecond, ReplayInterval: time.Hour}, s, newSpool(t), c)
	in <- mkMsg("<189>garbage")
	waitFor(t, func() bool { return s.rows() == 1 })
	cancel()
	<-done
	if s.logs[0].Type != "unparsed" || c.Snapshot().ParseErrors != 1 {
		t.Fatalf("type=%q %+v", s.logs[0].Type, c.Snapshot())
	}
	prev := c.Snapshot()
	c.Received.Add(5)
	if d := c.Delta(prev); d.Received != 5 || d.ParseErrors != 0 {
		t.Fatalf("%+v", d)
	}
}

func TestPipeline_SpoolFullDrops(t *testing.T) {
	sp, _ := OpenSpool(t.TempDir(), 10)
	s := &fakeSink{failN: 1000}
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: 20 * time.Millisecond, ReplayInterval: time.Hour}, s, sp, c)
	in <- fgMsg("A", 1)
	waitFor(t, func() bool { return c.Snapshot().Dropped == 1 })
	cancel()
	<-done
}

func TestPipeline_ShutdownSinkFails_Spooled(t *testing.T) {
	s := &fakeSink{failN: 1000}
	sp := newSpool(t)
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	in <- fgMsg("A", 1)
	in <- fgMsg("A", 2)
	time.Sleep(30 * time.Millisecond)
	cancel()
	<-done
	if sp.Size() == 0 || c.Snapshot().Spooled != 2 || c.Snapshot().Dropped != 0 {
		t.Fatalf("%+v size=%d", c.Snapshot(), sp.Size())
	}
}

func TestPipeline_ShutdownDrainsChannel(t *testing.T) {
	s := &fakeSink{}
	c := &Counters{}
	in := make(chan model.Message, 100)
	for i := 0; i < 20; i++ {
		in <- fgMsg("A", i)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel() // Run başlamadan iptal: her şey drain ile yazılmalı
	p := NewPipeline(PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, newSpool(t), c)
	if err := p.Run(ctx, in); err != nil {
		t.Fatal(err)
	}
	if s.rows() != 20 || c.Snapshot().Received != 20 {
		t.Fatalf("rows=%d %+v", s.rows(), c.Snapshot())
	}
}

func TestPipeline_PoisonSpoolFileQuarantined(t *testing.T) {
	dir := t.TempDir()
	sp, _ := OpenSpool(dir, 1<<30)
	if err := sp.Write([]model.Message{mkMsg("<189>POISON1"), mkMsg("<189>POISON2")}); err != nil {
		t.Fatal(err)
	}
	if err := sp.Write([]model.Message{fgMsg("A", 1)}); err != nil {
		t.Fatal(err)
	}
	s := &fakeSink{failIf: func(l []model.Log) bool {
		for i := range l {
			if strings.Contains(l[i].Raw, "POISON") {
				return true
			}
		}
		return false
	}}
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: 10 * time.Millisecond, ReplayInterval: 5 * time.Millisecond}, s, sp, c)
	// Zehir ilk replay hatası canlı yazımdan ÖNCE görülmeli; aksi halde failStart
	// canlı başarıdan sonra yakalanır ve dosya hiç karantinaya alınmaz (yarış).
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.attempts >= 1 })
	in <- fgMsg("B", 0) // canlı yazım başarılı -> zehir tespiti açılır
	waitFor(t, func() bool { return c.Snapshot().Dropped == 2 && c.Snapshot().SpoolReplayed == 1 })
	cancel()
	<-done
	m, _ := filepath.Glob(filepath.Join(dir, "*.failed"))
	if len(m) != 1 || sp.Size() != 0 {
		t.Fatalf("failed=%v size=%d", m, sp.Size())
	}
}

func TestPipeline_CircuitOpen_SkipsInserts(t *testing.T) {
	s := &fakeSink{failN: 1 << 30}
	sp := newSpool(t)
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxRows: 1, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	for i := 0; i < 6; i++ {
		in <- fgMsg("A", i)
	}
	waitFor(t, func() bool { return c.Snapshot().Spooled == 6 })
	cancel()
	<-done
	s.mu.Lock()
	defer s.mu.Unlock()
	// ilk hata devreyi açar (+ en çok bir başlangıç replay denemesi); 6 batch için 6 deneme olmamalı
	if s.attempts < 1 || s.attempts > 2 {
		t.Fatalf("attempts=%d", s.attempts)
	}
	if len(s.upserts) != 0 {
		t.Fatalf("upsert denendi: %v", s.upserts)
	}
}

func TestPipeline_RecoveryDrainsWithoutTicks(t *testing.T) {
	sp := newSpool(t)
	for f := 0; f < 5; f++ {
		if err := sp.Write([]model.Message{fgMsg("A", f), fgMsg("A", f+100)}); err != nil {
			t.Fatal(err)
		}
	}
	s := &fakeSink{}
	c := &Counters{}
	_, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	waitFor(t, func() bool { return s.rows() == 10 })
	cancel()
	<-done
	if sp.Size() != 0 || c.Snapshot().SpoolReplayed != 10 {
		t.Fatalf("%+v size=%d", c.Snapshot(), sp.Size())
	}
}

func isPoison(l []model.Log) bool {
	for i := range l {
		if strings.Contains(l[i].Raw, "POISON") {
			return true
		}
	}
	return false
}

// (a) sink sağlam, tek canlı batch reddedilir -> devre probe ile kapanır.
func TestPipeline_PoisonLiveBatch_ProbeClosesCircuit(t *testing.T) {
	dir := t.TempDir()
	sp, _ := OpenSpool(dir, 1<<30)
	s := &fakeSink{failIf: isPoison}
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxRows: 1, BatchMaxWait: time.Hour, ReplayInterval: 30 * time.Millisecond}, s, sp, c)
	in <- mkMsg("<189>POISON")
	waitFor(t, func() bool { return c.Snapshot().Spooled == 1 })
	// devre açık; probe için canlı trafik sürdür
	deadline := time.Now().Add(3 * time.Second)
	for i := 0; c.Snapshot().Written == 0 && time.Now().Before(deadline); i++ {
		in <- fgMsg("A", i)
		time.Sleep(10 * time.Millisecond)
	}
	if c.Snapshot().Written == 0 {
		t.Fatal("probe devreyi kapatmadı")
	}
	// devre kapalı: sonraki canlı batch'ler doğrudan insert edilir
	spooledBefore := c.Snapshot().Spooled
	for i := 0; i < 5; i++ {
		in <- fgMsg("A", 1000+i)
	}
	waitFor(t, func() bool { return s.rows() >= 5 })
	if c.Snapshot().Spooled != spooledBefore {
		t.Fatalf("devre kapandıktan sonra spool'a yazıldı: %+v", c.Snapshot())
	}
	waitFor(t, func() bool { return c.Snapshot().Dropped == 1 })
	cancel()
	<-done
	if m, _ := filepath.Glob(filepath.Join(dir, "*.failed")); len(m) != 1 {
		t.Fatalf("failed=%v", m)
	}
}

// (b) sink kapalı, canlı trafik yok -> yedek dosyalar ayrılmaz.
func TestPipeline_SinkDownNoLiveTraffic_NoQuarantine(t *testing.T) {
	dir := t.TempDir()
	sp, _ := OpenSpool(dir, 1<<30)
	for f := 0; f < 2; f++ {
		if err := sp.Write([]model.Message{fgMsg("A", f)}); err != nil {
			t.Fatal(err)
		}
	}
	s := &fakeSink{failN: 1 << 30}
	c := &Counters{}
	_, cancel, done := startPipe(t, PipelineConfig{BatchMaxWait: time.Hour, ReplayInterval: 5 * time.Millisecond}, s, sp, c)
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return s.attempts > 12 })
	cancel()
	<-done
	m, _ := filepath.Glob(filepath.Join(dir, "*.failed"))
	if len(m) != 0 || c.Snapshot().Dropped != 0 || sp.Size() == 0 {
		t.Fatalf("failed=%v %+v", m, c.Snapshot())
	}
}

func TestPipeline_MergeDevices(t *testing.T) {
	t0 := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	t1 := t0.Add(time.Hour)
	t2 := t0.Add(2 * time.Hour)
	p := NewPipeline(PipelineConfig{Devices: map[string]model.Device{
		"A": {DevID: "A", DevName: "new", FirstSeen: t1, LastSeen: t1},
		"B": {DevID: "B", FirstSeen: t0, LastSeen: t2},
	}}, &fakeSink{}, newSpool(t), &Counters{})
	p.mergeDevices(map[string]model.Device{
		"A": {DevID: "A", DevName: "old", FirstSeen: t0, LastSeen: t0},
		"B": {DevID: "B", DevName: "bn", FirstSeen: t1, LastSeen: t1},
		"C": {DevID: "C", FirstSeen: t0, LastSeen: t0},
	})
	a := p.devices["A"]
	if !a.FirstSeen.Equal(t0) || !a.LastSeen.Equal(t1) || a.DevName != "new" {
		t.Errorf("A=%+v", a)
	}
	b := p.devices["B"]
	if !b.FirstSeen.Equal(t0) || !b.LastSeen.Equal(t2) || b.DevName != "bn" {
		t.Errorf("B=%+v", b)
	}
	if _, ok := p.devices["C"]; !ok {
		t.Error("C eklenmedi")
	}
	if _, ok := p.dirty["A"]; !ok {
		t.Error("A dirty degil")
	}
}

func TestPipeline_SeedDevicesWhileRunning(t *testing.T) {
	s := &fakeSink{upsertFn: 1}
	t0 := time.Date(2020, 1, 1, 0, 0, 0, 0, time.UTC)
	in := make(chan model.Message, 100)
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	p := NewPipeline(PipelineConfig{BatchMaxWait: 20 * time.Millisecond, ReplayInterval: time.Hour}, s, newSpool(t), &Counters{})
	go func() { done <- p.Run(ctx, in) }()
	in <- fgMsg("A", 1)
	waitFor(t, func() bool { s.mu.Lock(); defer s.mu.Unlock(); return len(s.upserts) > 0 })
	p.SeedDevices(ctx, map[string]model.Device{"A": {DevID: "A", FirstSeen: t0, LastSeen: t0}})
	waitFor(t, func() bool {
		s.mu.Lock()
		defer s.mu.Unlock()
		for _, u := range s.upserts {
			for _, d := range u {
				if d.DevID == "A" && d.FirstSeen.Equal(t0) {
					return true
				}
			}
		}
		return false
	})
	cancel()
	<-done
}

// ctxSink InsertLogs'ta release kapanana ya da ctx bitene dek bekler.
type ctxSink struct {
	fakeSink
	started chan struct{}
	release chan struct{}
	once    sync.Once
}

func (s *ctxSink) InsertLogs(ctx context.Context, l []model.Log) error {
	s.once.Do(func() { close(s.started) })
	select {
	case <-s.release:
	case <-ctx.Done():
		return ctx.Err()
	}
	return s.fakeSink.InsertLogs(ctx, l)
}

// Kapanış, sürmekte olan canlı insert'i iptal etmemeli: iptal edilen ama sunucuya
// ulaşmış bir batch spool'a alınıp yeniden yazılır ve kopya üretir.
func TestPipeline_ShutdownDoesNotCancelInFlightInsert(t *testing.T) {
	s := &ctxSink{started: make(chan struct{}), release: make(chan struct{})}
	sp := newSpool(t)
	c := &Counters{}
	in, cancel, done := startPipe(t, PipelineConfig{BatchMaxRows: 2, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	in <- fgMsg("A", 1)
	in <- fgMsg("A", 2)
	<-s.started
	cancel()
	time.Sleep(50 * time.Millisecond)
	close(s.release)
	<-done
	st := c.Snapshot()
	if s.rows() != 2 || st.Spooled != 0 || sp.Size() != 0 {
		t.Fatalf("rows=%d spooled=%d spool=%d", s.rows(), st.Spooled, sp.Size())
	}
}
