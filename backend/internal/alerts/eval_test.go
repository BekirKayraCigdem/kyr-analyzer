package alerts

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net/netip"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

type fakeSrc struct {
	anomalies []store.Anomaly
	devs      []store.DeviceRow
	sys       store.SystemInfo
	threats   uint64
	unknown   []model.UnknownSender
	err       map[string]error

	count      uint64
	countOK    bool // CountLogs ok; sıfır değer false (zaman aşımı)
	countErr   error
	countCalls int
	lastFilter query.Filter
}

func (f *fakeSrc) CountLogs(_ context.Context, q query.Filter) (uint64, bool, error) {
	f.countCalls++
	f.lastFilter = q
	return f.count, f.countOK, f.countErr
}

func (f *fakeSrc) Devices(context.Context, time.Time) ([]store.DeviceRow, error) {
	return f.devs, f.err["devices"]
}
func (f *fakeSrc) System(context.Context, time.Time) (store.SystemInfo, error) {
	return f.sys, f.err["system"]
}
func (f *fakeSrc) OpenAnomalies(context.Context) ([]store.Anomaly, error) { return f.anomalies, nil }
func (f *fakeSrc) ThreatCount(context.Context, time.Time) (uint64, error) {
	return f.threats, f.err["threat"]
}
func (f *fakeSrc) UnknownSenders(context.Context) ([]model.UnknownSender, error) {
	return f.unknown, f.err["unknown"]
}

type fakeNotifier struct {
	msgs []string
	fail bool
}

func (n *fakeNotifier) Send(_ context.Context, text string) error {
	if n.fail {
		return errors.New("down")
	}
	n.msgs = append(n.msgs, text)
	return nil
}

type harness struct {
	src *fakeSrc
	cfg Config
	n   *fakeNotifier
	now time.Time
	ev  *Evaluator
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	h := &harness{src: &fakeSrc{sys: store.SystemInfo{CollectorAlive: true, DaysLeft: -1}}, cfg: Defaults(), n: &fakeNotifier{},
		now: time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)}
	h.ev = NewEvaluator(h.src, func() Config { return h.cfg }, func(Config) []Notifier { return []Notifier{h.n} },
		func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	return h
}

func (h *harness) tick() { h.ev.Tick(context.Background()) }

func (h *harness) enable(id string, th int) { h.cfg.Rules[id] = Rule{Enabled: true, Threshold: th} }

func (h *harness) only(id string) {
	for k, r := range h.cfg.Rules {
		r.Enabled = k == id
		h.cfg.Rules[k] = r
	}
}

func TestEval_FiringCooldownResendResolved(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	h.tick()
	if len(h.n.msgs) != 1 || h.n.msgs[0] != "🔴 FIRING · Collector is down\nNo collector heartbeat recorded." {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	h.now = h.now.Add(59 * time.Minute)
	h.tick()
	if len(h.n.msgs) != 1 {
		t.Fatalf("cooldown içinde yeniden gönderildi: %q", h.n.msgs)
	}
	h.now = h.now.Add(1 * time.Minute)
	h.tick()
	if len(h.n.msgs) != 2 || !strings.HasPrefix(h.n.msgs[1], "🔴 FIRING") {
		t.Fatalf("60 dk sonra yeniden gönderilmeli: %q", h.n.msgs)
	}
	h.src.sys.CollectorAlive = true
	h.tick()
	if len(h.n.msgs) != 3 || h.n.msgs[2] != "🟢 RESOLVED · Collector is down" {
		t.Fatalf("resolved: %q", h.n.msgs)
	}
	h.tick()
	h.now = h.now.Add(2 * time.Hour)
	h.tick()
	if len(h.n.msgs) != 3 {
		t.Fatalf("resolved bir kez: %q", h.n.msgs)
	}
}

func TestEval_DeviceSilentPerDevice(t *testing.T) {
	h := newHarness(t)
	h.only(RuleDeviceSilent)
	h.src.devs = []store.DeviceRow{
		{Devid: "A", Devname: "FG100", LastSeen: h.now.Add(-12 * time.Minute), Status: "active"},
		{Devid: "B", Devname: "FG200", LastSeen: h.now.Add(-9 * time.Minute), Status: "active"},
		{Devid: "C", Devname: "FG300", LastSeen: h.now.Add(-5 * time.Hour), Status: "blocked"},
		{Devid: "D", Devname: "FG400"},                            // hiç görülmemiş
		{Devid: "E", Devname: "FG500", LastSeen: time.Unix(0, 0)}, // hiç görülmemiş (ClickHouse boş zamanı)
	}
	h.tick()
	if len(h.n.msgs) != 1 || !strings.HasPrefix(h.n.msgs[0], "🔴 FIRING · Device FG100 silent for 12 min\n") {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	// B de susar: yalnız B için yeni mesaj; A cooldown'da.
	h.now = h.now.Add(2 * time.Minute)
	h.src.devs[1].LastSeen = h.now.Add(-11 * time.Minute)
	h.tick()
	if len(h.n.msgs) != 2 || !strings.Contains(h.n.msgs[1], "Device FG200 silent for 11 min") {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	// A geri gelir: yalnız A resolved (ilk başlıkla).
	h.src.devs[0].LastSeen = h.now
	h.tick()
	if len(h.n.msgs) != 3 || h.n.msgs[2] != "🟢 RESOLVED · Device FG100 silent for 12 min" {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
}

func TestEval_DiskThreatAndDisabled(t *testing.T) {
	h := newHarness(t)
	h.src.sys.DaysLeft = 5.23
	h.src.devs = nil
	h.tick()
	if len(h.n.msgs) != 1 || !strings.HasPrefix(h.n.msgs[0], "🔴 FIRING · Disk full in ~5.2 days\n") {
		t.Fatalf("disk: %q", h.n.msgs)
	}
	h.src.threats = 340 // threat_spike varsayılan kapalı
	h.tick()
	if len(h.n.msgs) != 1 {
		t.Fatalf("kapalı kural gönderdi: %q", h.n.msgs)
	}
	h.enable(RuleThreatSpike, 100)
	h.tick()
	if len(h.n.msgs) != 2 || !strings.HasPrefix(h.n.msgs[1], "🔴 FIRING · Attack spike: 340 in 5 min\n") {
		t.Fatalf("threat: %q", h.n.msgs)
	}
	h.src.threats = 100 // eşit: ateşlenmez -> resolved
	h.tick()
	if len(h.n.msgs) != 3 || h.n.msgs[2] != "🟢 RESOLVED · Attack spike: 340 in 5 min" {
		t.Fatalf("threat resolved: %q", h.n.msgs)
	}
	h.src.sys.DaysLeft = -1 // tahmin yok: resolved
	h.tick()
	if len(h.n.msgs) != 4 || !strings.HasPrefix(h.n.msgs[3], "🟢 RESOLVED · Disk full") {
		t.Fatalf("disk resolved: %q", h.n.msgs)
	}
}

func TestEval_UnknownSenderOnlyNew(t *testing.T) {
	h := newHarness(t)
	h.only(RuleUnknownSender)
	us := func(ip string) model.UnknownSender {
		return model.UnknownSender{SourceIP: netip.MustParseAddr(ip), Count: 7, FirstSeen: h.now, LastSeen: h.now}
	}
	h.src.unknown = []model.UnknownSender{us("10.0.0.1")}
	h.tick() // taban çizgisi: mevcutlar bildirilmez
	if len(h.n.msgs) != 0 {
		t.Fatalf("taban çizgisi: %q", h.n.msgs)
	}
	h.src.unknown = []model.UnknownSender{us("10.0.0.1"), us("10.0.0.9")}
	h.tick()
	if len(h.n.msgs) != 1 || !strings.HasPrefix(h.n.msgs[0], "🔴 FIRING · New unknown sender 10.0.0.9\n") {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	h.tick()
	h.now = h.now.Add(3 * time.Hour)
	h.tick()
	if len(h.n.msgs) != 1 {
		t.Fatalf("aynı IP tekrar: %q", h.n.msgs)
	}
	h.src.unknown = nil // kaybolması resolved göndermez
	h.tick()
	if len(h.n.msgs) != 1 {
		t.Fatalf("resolved gönderildi: %q", h.n.msgs)
	}
}

func TestEval_NotifierFailureIsolated(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	bad, good := &fakeNotifier{fail: true}, &fakeNotifier{}
	h.ev = NewEvaluator(h.src, func() Config { return h.cfg }, func(Config) []Notifier { return []Notifier{bad, good} },
		func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.tick()
	if len(good.msgs) != 1 {
		t.Fatalf("sağlam kanal almadı: %q", good.msgs)
	}
	h.tick() // bir kanal başarılı: durum işlendi, cooldown'da
	if len(good.msgs) != 1 {
		t.Fatalf("yeniden gönderildi: %q", good.msgs)
	}
}

func TestEval_AllNotifiersFailRetries(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	h.n.fail = true
	h.tick()
	h.n.fail = false
	h.tick()
	if len(h.n.msgs) != 1 {
		t.Fatalf("hepsi başarısızken sonraki tick yeniden denemeli: %q", h.n.msgs)
	}
}

func TestEval_QueryErrorSkipsOnlyThatRule(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.enable(RuleDeviceSilent, 10)
	h.src.sys.CollectorAlive = false
	h.src.err = map[string]error{"devices": errors.New("ch down")}
	h.tick()
	if len(h.n.msgs) != 1 || !strings.Contains(h.n.msgs[0], "Collector is down") {
		t.Fatalf("msgs = %q", h.n.msgs)
	}
	// Hatalı sorgu durumu bozmaz: collector hata verirse resolved gönderilmez.
	h.src.err = map[string]error{"system": errors.New("ch down")}
	h.src.sys.CollectorAlive = true
	h.tick()
	if len(h.n.msgs) != 1 {
		t.Fatalf("hata anında resolved: %q", h.n.msgs)
	}
}

func TestEval_RunSkipsWhenNotReady(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() { h.ev.Run(ctx, 5*time.Millisecond, func() bool { return false }); close(done) }()
	time.Sleep(60 * time.Millisecond)
	cancel()
	<-done
	if len(h.n.msgs) != 0 {
		t.Fatalf("hazır değilken değerlendirdi: %q", h.n.msgs)
	}
}

func TestEval_OscillationSuppressedWithinCooldownAfterResolved(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	h.tick() // FIRING
	h.now = h.now.Add(time.Minute)
	h.src.sys.CollectorAlive = true
	h.tick() // RESOLVED
	h.now = h.now.Add(time.Minute)
	h.src.sys.CollectorAlive = false
	h.tick() // flap: cooldown after RESOLVED -> no new FIRING
	if len(h.n.msgs) != 2 {
		t.Fatalf("flap içinde yeni FIRING gönderilmemeli: %q", h.n.msgs)
	}
	h.now = h.now.Add(58 * time.Minute) // resolved'dan 59 dk
	h.tick()
	if len(h.n.msgs) != 2 {
		t.Fatalf("cooldown dolmadan gönderildi: %q", h.n.msgs)
	}
	h.now = h.now.Add(2 * time.Minute) // resolved'dan 61 dk
	h.tick()
	if len(h.n.msgs) != 3 || !strings.HasPrefix(h.n.msgs[2], "🔴 FIRING") {
		t.Fatalf("cooldown sonrası FIRING beklenir: %q", h.n.msgs)
	}
}

type countSrc struct {
	*fakeSrc
	sysCalls int
}

func (c *countSrc) System(ctx context.Context, now time.Time) (store.SystemInfo, error) {
	c.sysCalls++
	return c.fakeSrc.System(ctx, now)
}

func TestEval_SystemQueriedOncePerTick(t *testing.T) {
	h := newHarness(t)
	cs := &countSrc{fakeSrc: h.src}
	h.ev.src = cs
	h.enable(RuleCollectorDown, 0)
	h.enable(RuleDiskLow, 7)
	h.tick()
	h.tick()
	if cs.sysCalls != 2 {
		t.Fatalf("System tick başına bir kez çağrılmalı, çağrı=%d", cs.sysCalls)
	}
}

func TestEval_FeedFiringThenResolved(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	h.tick()
	t0 := h.now
	f := h.ev.Feed()
	if len(f.Active) != 1 || f.Active[0].Key != RuleCollectorDown || f.Active[0].State != "firing" || !f.Active[0].At.Equal(t0) {
		t.Fatalf("active = %+v", f.Active)
	}
	h.now = h.now.Add(10 * time.Minute)
	h.tick() // cooldown içinde: olay yok
	if f = h.ev.Feed(); len(f.Events) != 1 {
		t.Fatalf("bastırılan tekrar kaydedildi: %+v", f.Events)
	}
	h.src.sys.CollectorAlive = true
	h.tick()
	f = h.ev.Feed()
	if len(f.Active) != 0 || len(f.Events) != 2 || f.Events[0].State != "resolved" || f.Events[1].State != "firing" {
		t.Fatalf("feed = %+v", f)
	}
	if f.Events[0].Title != "Collector is down" || f.Events[0].Rule != RuleCollectorDown {
		t.Fatalf("resolved = %+v", f.Events[0])
	}
}

func TestEval_FeedCap(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	for i := 0; i < 70; i++ {
		h.src.sys.CollectorAlive = false
		h.tick()
		h.src.sys.CollectorAlive = true
		h.tick()
		h.now = h.now.Add(2 * time.Hour)
	}
	if n := len(h.ev.Feed().Events); n != 100 {
		t.Fatalf("events = %d, want 100", n)
	}
}

func TestEval_FeedNoNotifiersRecordsOnce(t *testing.T) {
	h := newHarness(t)
	h.ev = NewEvaluator(h.src, func() Config { return h.cfg }, func(Config) []Notifier { return nil },
		func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.only(RuleDeviceSilent)
	h.src.devs = []store.DeviceRow{{Devid: "A", Devname: "FG100", LastSeen: h.now.Add(-12 * time.Minute), Status: "active"}}
	for i := 0; i < 3; i++ {
		h.tick()
		h.now = h.now.Add(time.Minute)
		h.src.devs[0].LastSeen = h.now.Add(-12 * time.Minute)
	}
	f := h.ev.Feed()
	if len(f.Active) != 1 || len(f.Events) != 1 || f.Events[0].State != "firing" || f.Active[0].Key != "device_silent:A" {
		t.Fatalf("feed = %+v", f)
	}
}

func TestEval_FeedAllNotifiersFailRecordsOnceRetriesSend(t *testing.T) {
	h := newHarness(t)
	cnt := &countNotifier{}
	h.ev = NewEvaluator(h.src, func() Config { return h.cfg }, func(Config) []Notifier { return []Notifier{cnt} },
		func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	for i := 0; i < 3; i++ {
		h.tick()
		h.now = h.now.Add(time.Minute)
	}
	f := h.ev.Feed()
	if cnt.n != 3 || len(f.Events) != 1 || len(f.Active) != 1 {
		t.Fatalf("sends=%d feed=%+v", cnt.n, f)
	}
}

type countNotifier struct{ n int }

func (c *countNotifier) Send(context.Context, string) error { c.n++; return errors.New("down") }

func TestEval_FeedActiveAfterFlapWithinCooldown(t *testing.T) {
	h := newHarness(t)
	h.only(RuleCollectorDown)
	h.src.sys.CollectorAlive = false
	h.tick() // FIRING
	h.now = h.now.Add(time.Minute)
	h.src.sys.CollectorAlive = true
	h.tick() // RESOLVED
	h.now = h.now.Add(9 * time.Minute)
	h.src.sys.CollectorAlive = false
	h.tick() // bildirim cooldown'da, ama akış güncel durumu göstermeli
	h.tick()
	f := h.ev.Feed()
	if len(f.Active) != 1 || len(f.Events) != 3 || f.Events[0].State != "firing" || f.Events[1].State != "resolved" || f.Events[2].State != "firing" {
		t.Fatalf("feed = %+v", f)
	}
	if len(h.n.msgs) != 2 {
		t.Fatalf("cooldown içinde bildirim gitmemeli: %q", h.n.msgs)
	}
}

func TestEval_UnknownSenderFeedWithoutNotifiers(t *testing.T) {
	h := newHarness(t)
	h.ev = NewEvaluator(h.src, func() Config { return h.cfg }, func(Config) []Notifier { return nil },
		func() time.Time { return h.now }, slog.New(slog.NewTextHandler(io.Discard, nil)))
	h.only(RuleUnknownSender)
	us := func(ip string) model.UnknownSender {
		return model.UnknownSender{SourceIP: netip.MustParseAddr(ip), Count: 7, FirstSeen: h.now, LastSeen: h.now}
	}
	h.src.unknown = []model.UnknownSender{us("10.0.0.1")}
	h.tick()
	h.src.unknown = []model.UnknownSender{us("10.0.0.1"), us("10.0.0.9")}
	h.tick()
	h.tick()
	f := h.ev.Feed()
	if len(f.Events) != 1 || f.Events[0].Key != RuleUnknownSender+":10.0.0.9" {
		t.Fatalf("feed = %+v", f)
	}
}

func TestAnomalyRule(t *testing.T) {
	now := time.Date(2026, 12, 22, 7, 0, 0, 0, time.UTC)
	src := &fakeSrc{anomalies: []store.Anomaly{{ID: "a1", Kind: "port_scan", Devid: "FG1", Entity: "1.2.3.4", Severity: "high", FirstSeen: now}}}
	cfg := Config{Rules: map[string]Rule{RuleAnomaly: {Enabled: true}}}
	e := NewEvaluator(src, func() Config { return cfg }, func(Config) []Notifier { return nil }, func() time.Time { return now }, nil)
	e.Tick(context.Background())
	f := e.Feed()
	if len(f.Active) != 1 || f.Active[0].Key != "anomaly:port_scan:1.2.3.4" || f.Active[0].Rule != RuleAnomaly || f.Active[0].Title != "Anomaly port_scan: 1.2.3.4" {
		t.Fatalf("akış: %+v", f)
	}
	src.anomalies = nil
	e.Tick(context.Background())
	if f := e.Feed(); len(f.Active) != 0 || f.Events[0].State != "resolved" {
		t.Errorf("çözülme: %+v", f)
	}
}
