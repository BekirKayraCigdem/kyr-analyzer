package ingest

import (
	"context"
	"errors"
	"log/slog"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/parser"
)

// Sink log ve cihaz kayıtlarının yazıldığı hedeftir (store.Writer).
type Sink interface {
	InsertLogs(ctx context.Context, logs []model.Log) error
	UpsertDevices(ctx context.Context, d []model.Device) error
}

// PipelineConfig pipeline ayarlarıdır; sıfır değerler varsayılanı alır.
type PipelineConfig struct {
	BatchMaxRows   int           // varsayılan 10000
	BatchMaxWait   time.Duration // varsayılan 1s
	ReplayInterval time.Duration // varsayılan 5s
	DefaultLoc     *time.Location
	Devices        map[string]model.Device // başlangıç cihaz kayıtları
}

const (
	deviceRefresh = 60 * time.Second
	insertTimeout = 30 * time.Second
	finalTimeout  = 10 * time.Second
)

// Pipeline mesajları toplu parse edip sink'e yazar, hatada spool'a alır.
type Pipeline struct {
	cfg   PipelineConfig
	sink  Sink
	spool *Spool
	c     *Counters

	devices map[string]model.Device
	dirty   map[string]struct{}
}

// NewPipeline pipeline oluşturur.
func NewPipeline(cfg PipelineConfig, sink Sink, spool *Spool, c *Counters) *Pipeline {
	if cfg.BatchMaxRows <= 0 {
		cfg.BatchMaxRows = 10000
	}
	if cfg.BatchMaxWait <= 0 {
		cfg.BatchMaxWait = time.Second
	}
	if cfg.ReplayInterval <= 0 {
		cfg.ReplayInterval = 5 * time.Second
	}
	if cfg.DefaultLoc == nil {
		cfg.DefaultLoc = time.UTC
	}
	if c == nil {
		c = &Counters{}
	}
	p := &Pipeline{cfg: cfg, sink: sink, spool: spool, c: c,
		devices: make(map[string]model.Device, len(cfg.Devices)),
		dirty:   map[string]struct{}{}}
	for k, v := range cfg.Devices {
		p.devices[k] = v
	}
	return p
}

// Run ctx iptal edilene veya in kapanana dek çalışır; çıkışta son batch'i flush eder.
func (p *Pipeline) Run(ctx context.Context, in <-chan model.Message) error {
	var wg sync.WaitGroup
	rctx, rcancel := context.WithCancel(ctx)
	wg.Add(1)
	go func() {
		defer wg.Done()
		p.replayLoop(rctx)
	}()
	defer func() {
		rcancel()
		wg.Wait()
	}()

	batch := make([]model.Message, 0, p.cfg.BatchMaxRows)
	timer := time.NewTimer(p.cfg.BatchMaxWait)
	defer timer.Stop()

	flush := func(c context.Context) {
		if len(batch) == 0 {
			return
		}
		p.flush(c, batch)
		batch = batch[:0]
	}
	final := func() {
		fc, cancel := context.WithTimeout(context.Background(), finalTimeout)
		defer cancel()
		flush(fc)
		p.upsertDevices(fc)
	}
	resetTimer := func() {
		if !timer.Stop() {
			select {
			case <-timer.C:
			default:
			}
		}
		timer.Reset(p.cfg.BatchMaxWait)
	}

	for {
		select {
		case <-ctx.Done():
			final()
			return nil
		case m, ok := <-in:
			if !ok {
				final()
				return nil
			}
			p.c.Received.Add(1)
			batch = append(batch, m)
			if len(batch) >= p.cfg.BatchMaxRows {
				flush(ctx)
				p.upsertDevices(ctx)
				resetTimer()
			}
		case <-timer.C:
			flush(ctx)
			p.upsertDevices(ctx)
			timer.Reset(p.cfg.BatchMaxWait)
		}
	}
}

// flush batch'i parse edip yazar; hata olursa ham mesajları spool'a alır.
func (p *Pipeline) flush(ctx context.Context, msgs []model.Message) {
	logs := p.parse(msgs)
	p.count(logs)
	p.trackDevices(logs)
	ictx, cancel := context.WithTimeout(ctx, insertTimeout)
	err := p.sink.InsertLogs(ictx, logs)
	cancel()
	if err == nil {
		p.c.Written.Add(uint64(len(logs)))
		return
	}
	slog.Error("InsertLogs başarısız, spool'a yazılıyor", "rows", len(msgs), "err", err)
	if werr := p.spool.Write(msgs); werr != nil {
		if errors.Is(werr, ErrSpoolFull) {
			slog.Error("spool dolu, mesajlar düşürüldü", "count", len(msgs))
		} else {
			slog.Error("spool yazılamadı, mesajlar düşürüldü", "count", len(msgs), "err", werr)
		}
		p.c.Dropped.Add(uint64(len(msgs)))
		return
	}
	p.c.Spooled.Add(uint64(len(msgs)))
}

func (p *Pipeline) parse(msgs []model.Message) []model.Log {
	logs := make([]model.Log, len(msgs))
	for i, m := range msgs {
		logs[i] = parser.Parse(m, p.cfg.DefaultLoc)
	}
	return logs
}

func (p *Pipeline) count(logs []model.Log) {
	for i := range logs {
		if logs[i].Type == "unparsed" {
			p.c.ParseErrors.Add(1)
		} else {
			p.c.Parsed.Add(1)
		}
	}
}

func (p *Pipeline) trackDevices(logs []model.Log) {
	for i := range logs {
		l := &logs[i]
		if l.DevID == "" {
			continue
		}
		seen := l.ReceivedAt
		if seen.IsZero() {
			seen = l.Ts
		}
		d, ok := p.devices[l.DevID]
		if !ok {
			p.devices[l.DevID] = model.Device{DevID: l.DevID, DevName: l.DevName,
				Transport: l.Transport, SourceIP: l.SourceIP, FirstSeen: seen, LastSeen: seen}
			p.dirty[l.DevID] = struct{}{}
			continue
		}
		if seen.Sub(d.LastSeen) >= deviceRefresh || (l.DevName != "" && l.DevName != d.DevName) {
			if l.DevName != "" {
				d.DevName = l.DevName
			}
			d.Transport, d.SourceIP = l.Transport, l.SourceIP
			if seen.After(d.LastSeen) {
				d.LastSeen = seen
			}
			p.devices[l.DevID] = d
			p.dirty[l.DevID] = struct{}{}
		}
	}
}

func (p *Pipeline) upsertDevices(ctx context.Context) {
	if len(p.dirty) == 0 {
		return
	}
	devs := make([]model.Device, 0, len(p.dirty))
	for id := range p.dirty {
		devs = append(devs, p.devices[id])
	}
	uctx, cancel := context.WithTimeout(ctx, insertTimeout)
	defer cancel()
	if err := p.sink.UpsertDevices(uctx, devs); err != nil {
		slog.Error("UpsertDevices başarısız, sonraki flush'ta yeniden denenecek", "err", err)
		return
	}
	clear(p.dirty)
}

// replayLoop her ReplayInterval'de (ve başlangıçta) en eski spool dosyasını oynatır.
func (p *Pipeline) replayLoop(ctx context.Context) {
	t := time.NewTicker(p.cfg.ReplayInterval)
	defer t.Stop()
	for {
		p.replayOne(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (p *Pipeline) replayOne(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}
	path, msgs, ok, err := p.spool.Oldest()
	if err != nil {
		slog.Error("spool okunamadı", "err", err)
		return
	}
	if !ok {
		return
	}
	logs := p.parse(msgs)
	ictx, cancel := context.WithTimeout(ctx, insertTimeout)
	err = p.sink.InsertLogs(ictx, logs)
	cancel()
	if err != nil {
		slog.Warn("spool aktarımı başarısız, sonraki turda denenecek", "file", path, "err", err)
		return
	}
	p.c.Written.Add(uint64(len(logs)))
	p.c.SpoolReplayed.Add(uint64(len(msgs)))
	if err := p.spool.Remove(path); err != nil {
		slog.Error("spool dosyası silinemedi", "file", path, "err", err)
	}
}
