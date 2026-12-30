package ingest

import (
	"net/netip"
	"strings"
	"sync"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func testReg() *model.DeviceRegistry {
	ip := netip.MustParseAddr
	return &model.DeviceRegistry{
		Active:     map[string]struct{}{"A": {}, "ip:10.0.0.5": {}},
		Blocked:    map[string]struct{}{"B": {}},
		ActiveIPs:  map[netip.Addr]struct{}{ip("10.0.0.1"): {}},
		BlockedIPs: map[netip.Addr]struct{}{ip("10.0.0.9"): {}},
	}
}

func TestAccept_Table(t *testing.T) {
	ip := netip.MustParseAddr
	cases := []struct {
		name string
		mode string
		l    model.Log
		want bool
	}{
		{"auto/aktif", "auto", model.Log{DevID: "A"}, true},
		{"auto/bilinmeyen", "auto", model.Log{DevID: "Z"}, true},
		{"auto/engelli", "auto", model.Log{DevID: "B"}, false},
		{"registered/aktif", "registered", model.Log{DevID: "A"}, true},
		{"registered/bilinmeyen", "registered", model.Log{DevID: "Z"}, false},
		{"registered/engelli", "registered", model.Log{DevID: "B"}, false},
		{"devid yok, kayıtlı IP, registered", "registered", model.Log{SourceIP: ip("10.0.0.1")}, true},
		{"devid yok, kayıtlı IP v4-mapped", "registered", model.Log{SourceIP: ip("::ffff:10.0.0.1")}, true},
		{"devid yok, kayıtsız IP, registered", "registered", model.Log{SourceIP: ip("10.0.0.2")}, false},
		{"devid yok, kayıtsız IP, auto", "auto", model.Log{SourceIP: ip("10.0.0.2")}, true},
		{"devid yok, engelli IP, auto", "auto", model.Log{SourceIP: ip("10.0.0.9")}, false},
		{"devid yok, engelli IP, registered", "registered", model.Log{SourceIP: ip("10.0.0.9")}, false},
		{"IP ile kayıtlı, satırda seri no var", "registered", model.Log{DevID: "Z", SourceIP: ip("::ffff:10.0.0.5")}, true},
		{"IP ile kayıtlı ama seri no engelli", "registered", model.Log{DevID: "B", SourceIP: ip("10.0.0.5")}, false},
		{"başka cihazın IP'si seri no'yu kayıtlı yapmaz", "registered", model.Log{DevID: "Z", SourceIP: ip("10.0.0.1")}, false},
		{"engelli IP, seri no kayıtsız, auto", "auto", model.Log{DevID: "Z", SourceIP: ip("10.0.0.9")}, false},
		{"engelli IP, seri no kayıtlı", "registered", model.Log{DevID: "A", SourceIP: ip("10.0.0.9")}, true},
		{"kayıtlı devid, başka IP", "registered", model.Log{DevID: "A", SourceIP: ip("192.0.2.7")}, true},
	}
	reg := testReg()
	for _, c := range cases {
		if got := accept(c.mode, reg, &c.l); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestAccept_NilRegistryAcceptsAll(t *testing.T) {
	for _, m := range []string{"auto", "registered"} {
		if !accept(m, nil, &model.Log{DevID: "Z"}) {
			t.Errorf("%s: nil kayıt defteri her şeyi kabul etmeli", m)
		}
	}
}

func newAcceptPipe(t *testing.T, mode string) (*Pipeline, *fakeSink, *Counters, *Spool) {
	t.Helper()
	s := &fakeSink{}
	c := &Counters{}
	sp := newSpool(t)
	p := NewPipeline(PipelineConfig{BatchMaxRows: 1000, BatchMaxWait: time.Hour, ReplayInterval: time.Hour}, s, sp, c)
	p.SetAcceptMode(mode)
	p.SetRegistry(testReg())
	return p, s, c, sp
}

func TestPipeline_RejectedCountedAndUnknownRecorded(t *testing.T) {
	p, s, c, _ := newAcceptPipe(t, "registered")
	p.flush(t.Context(), []model.Message{fgMsg("A", 1), fgMsg("Z", 2), fgMsg("Z", 3), fgMsg("B", 4)})
	if s.rows() != 1 || s.logs[0].DevID != "A" {
		t.Fatalf("yalnız A yazılmalı: %+v", s.logs)
	}
	if got := c.Rejected.Load(); got != 3 {
		t.Fatalf("Rejected=%d want 3", got)
	}
	if got := c.Parsed.Load(); got != 4 {
		t.Fatalf("Parsed=%d: reddedilenler de sayılır", got)
	}
	u := p.DrainUnknown()
	if len(u) != 2 {
		t.Fatalf("unknown=%+v (Z ve B bekleniyor)", u)
	}
}

func TestPipeline_RejectedNotTracked(t *testing.T) {
	p, s, _, _ := newAcceptPipe(t, "registered")
	p.flush(t.Context(), []model.Message{fgMsg("Z", 1), fgMsg("A", 2)})
	p.upsertDevices(t.Context())
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, batch := range s.upserts {
		for _, d := range batch {
			if d.DevID == "Z" {
				t.Fatalf("reddedilen cihaz UpsertDevices'a ulaştı: %+v", d)
			}
		}
	}
	if _, ok := p.devices["Z"]; ok {
		t.Fatal("reddedilen cihaz kayıt defterine girdi")
	}
	if _, ok := p.devices["A"]; !ok {
		t.Fatal("kabul edilen cihaz izlenmeli")
	}
}

func TestPipeline_ReplayIgnoresAcceptance(t *testing.T) {
	p, s, c, sp := newAcceptPipe(t, "registered")
	if err := sp.Write([]model.Message{fgMsg("B", 1), fgMsg("Z", 2)}); err != nil {
		t.Fatal(err)
	}
	if !p.replayOne(t.Context()) {
		t.Fatal("replay başarılı olmalı")
	}
	if s.rows() != 2 {
		t.Fatalf("spool'daki satırlar kabule bakılmadan yazılmalı: rows=%d", s.rows())
	}
	if c.Rejected.Load() != 0 || len(p.DrainUnknown()) != 0 {
		t.Fatal("replay reddetme/bilinmeyen kaydı üretmemeli")
	}
}

func TestDrainUnknown_Aggregates(t *testing.T) {
	p, _, _, _ := newAcceptPipe(t, "registered")
	p.flush(t.Context(), []model.Message{fgMsg("Z", 1), fgMsg("Z", 2)})
	u := p.DrainUnknown()
	if len(u) != 1 {
		t.Fatalf("tek gönderici bekleniyor: %+v", u)
	}
	x := u[0]
	if x.Count != 2 || x.DevID != "Z" || x.DevName != "fw-Z" || x.SourceIP != netip.MustParseAddr("10.0.0.1") {
		t.Fatalf("x=%+v", x)
	}
	if x.FirstSeen.After(x.LastSeen) || x.FirstSeen.IsZero() {
		t.Fatalf("first=%v last=%v", x.FirstSeen, x.LastSeen)
	}
	if x.Sample == "" || len(x.Sample) > 200 {
		t.Fatalf("sample=%q", x.Sample)
	}
	if x.Day.Hour() != 0 {
		t.Fatalf("day gün başı olmalı: %v", x.Day)
	}
	if len(p.DrainUnknown()) != 0 {
		t.Fatal("drain sonrası boş olmalı")
	}
}

func TestAcceptRows_NoCopyWhenAllAccepted(t *testing.T) {
	p, _, c, _ := newAcceptPipe(t, "registered")
	msgs := []model.Message{fgMsg("A", 1), fgMsg("A", 2)}
	logs := p.parse(msgs)
	gm, gl := p.acceptRows(msgs, logs)
	if &gm[0] != &msgs[0] || &gl[0] != &logs[0] || len(gl) != 2 {
		t.Fatal("hiç red yokken girdi dilimleri kopyasız dönmeli")
	}
	if c.Rejected.Load() != 0 {
		t.Fatal("red sayılmamalı")
	}
	allocs := testing.AllocsPerRun(100, func() { p.acceptRows(msgs, logs) })
	if allocs != 0 {
		t.Fatalf("tüm-kabul yolu %v alloc yaptı", allocs)
	}
}

func TestAcceptRows_AlignmentAfterReject(t *testing.T) {
	p, _, _, _ := newAcceptPipe(t, "registered")
	msgs := []model.Message{fgMsg("A", 1), fgMsg("Z", 2), fgMsg("A", 3), fgMsg("B", 4), fgMsg("A", 5)}
	gm, gl := p.acceptRows(msgs, p.parse(msgs))
	if len(gm) != 3 || len(gl) != 3 {
		t.Fatalf("len m=%d l=%d", len(gm), len(gl))
	}
	for i := range gm {
		if string(gm[i].Data) != string(msgs[[]int{0, 2, 4}[i]].Data) || gl[i].DevID != "A" {
			t.Fatalf("hizasız: %d", i)
		}
	}
}

// Sink düşünce yalnız kabul edilen ham mesajlar spool'a gider.
func TestPipeline_SinkFailSpoolsOnlyAccepted(t *testing.T) {
	p, s, _, sp := newAcceptPipe(t, "registered")
	s.failN = 1
	p.flush(t.Context(), []model.Message{fgMsg("Z", 1), fgMsg("A", 2), fgMsg("B", 3), fgMsg("A", 4)})
	_, msgs, ok, err := sp.Oldest()
	if err != nil || !ok {
		t.Fatalf("spool: ok=%v err=%v", ok, err)
	}
	if len(msgs) != 2 {
		t.Fatalf("spool %d mesaj, 2 bekleniyordu", len(msgs))
	}
	for _, m := range msgs {
		if !strings.Contains(string(m.Data), `devid="A"`) {
			t.Fatalf("reddedilen mesaj spool'da: %s", m.Data)
		}
	}
}

func TestRestoreUnknown_MergesAndCaps(t *testing.T) {
	p, _, _, _ := newAcceptPipe(t, "registered")
	p.flush(t.Context(), []model.Message{fgMsg("Z", 1)})
	first := p.DrainUnknown()
	p.flush(t.Context(), []model.Message{fgMsg("Z", 2)}) // drain sırasında yeni veri
	p.RestoreUnknown(first)
	u := p.DrainUnknown()
	if len(u) != 1 || u[0].Count != 2 {
		t.Fatalf("geri katma toplamalı: %+v", u)
	}
	// üst sınır: geri katılan fazla anahtar düşer
	many := make([]model.UnknownSender, 0, maxUnknownKeys+5)
	for i := 0; i < maxUnknownKeys+5; i++ {
		many = append(many, model.UnknownSender{Day: u[0].Day, SourceIP: netip.AddrFrom4([4]byte{10, byte(i >> 16), byte(i >> 8), byte(i)}),
			DevID: "X", Count: 1, FirstSeen: u[0].FirstSeen, LastSeen: u[0].LastSeen})
	}
	p.RestoreUnknown(many)
	if got := len(p.DrainUnknown()); got != maxUnknownKeys {
		t.Fatalf("sınır: %d", got)
	}
	if p.unkOverflow != 0 {
		t.Fatal("drain taşma sayacını sıfırlamalı")
	}
}

func TestPipeline_AcceptConcurrent(t *testing.T) {
	p, _, _, _ := newAcceptPipe(t, "registered")
	stop := make(chan struct{})
	var wg sync.WaitGroup
	for _, f := range []func(){
		func() { p.SetRegistry(testReg()) },
		func() { p.SetAcceptMode("auto"); p.SetAcceptMode("registered") },
		func() { p.RestoreUnknown(p.DrainUnknown()) },
	} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					f()
				}
			}
		}()
	}
	for i := 0; i < 200; i++ {
		p.flush(t.Context(), []model.Message{fgMsg("A", i), fgMsg("Z", i), fgMsg("B", i)})
	}
	close(stop)
	wg.Wait()
}

func upsertedIDs(s *fakeSink, from int) map[string]model.Device {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]model.Device{}
	for _, b := range s.upserts[from:] {
		for _, d := range b {
			out[d.DevID] = d
		}
	}
	return out
}

func fgMsgAt(devid string, i int, at time.Time) model.Message {
	m := fgMsg(devid, i)
	m.Received = at
	return m
}

// Panelden silinen cihaz: silme ile kayıt defteri yenilemesi arasındaki pencerede
// yenileme zamanı gelen satır cihazı kirli işaretler; mezar taşlı kayıt defteri
// geldikten sonraki UpsertDevices cihazı içermemeli ve bellekteki kayıt düşmeli.
func TestPipeline_DeletedDeviceNotReupserted(t *testing.T) {
	p, s, _, _ := newAcceptPipe(t, "registered")
	t0 := time.Now().Add(-10 * time.Minute)
	p.flush(t.Context(), []model.Message{fgMsgAt("A", 1, t0)})
	p.upsertDevices(t.Context())
	if _, ok := upsertedIDs(s, 0)["A"]; !ok {
		t.Fatal("A ilk görüldüğünde yazılmalı")
	}
	tomb := t0.Add(time.Minute) // panelden silme
	// Pencere: kayıt defteri henüz eski (A aktif); yenileme zamanı gelmiş satır A'yı kirletir.
	p.flush(t.Context(), []model.Message{fgMsgAt("A", 2, tomb.Add(deviceRefresh))})
	// Kayıt defteri yenilenir: A silinmiş (mezar taşı), aktif değil.
	reg := testReg()
	delete(reg.Active, "A")
	reg.Deleted = map[string]time.Time{"A": tomb}
	p.SetRegistry(reg)
	n := len(s.upserts)
	p.upsertDevices(t.Context())
	p.flush(t.Context(), []model.Message{fgMsgAt("A", 3, tomb.Add(3*deviceRefresh))}) // reddedilir
	p.upsertDevices(t.Context())
	if d, ok := upsertedIDs(s, n)["A"]; ok {
		t.Fatalf("silinen cihaz yeniden yazıldı: %+v", d)
	}
	if _, ok := p.devices["A"]; ok {
		t.Fatal("silinen cihaz bellekteki listeden düşmeli")
	}
}

// auto modunda silinen cihaz log göndermeye devam ederse yeniden kaydolur (§7.1),
// ama mezar taşından sonraki yeni bir first_seen ile.
func TestPipeline_DeletedDeviceReregistersInAuto(t *testing.T) {
	p, s, _, _ := newAcceptPipe(t, "auto")
	t0 := time.Now().Add(-10 * time.Minute)
	p.flush(t.Context(), []model.Message{fgMsgAt("A", 1, t0)})
	p.upsertDevices(t.Context())
	tomb := t0.Add(time.Minute)
	reg := testReg()
	delete(reg.Active, "A")
	reg.Deleted = map[string]time.Time{"A": tomb}
	p.SetRegistry(reg)
	n := len(s.upserts)
	at := tomb.Add(10 * time.Second) // yenileme süresi dolmadan bile yeni kayıt sayılır
	p.flush(t.Context(), []model.Message{fgMsgAt("A", 2, at)})
	p.upsertDevices(t.Context())
	d, ok := upsertedIDs(s, n)["A"]
	if !ok {
		t.Fatal("auto modunda cihaz yeniden kaydolmalı")
	}
	if !d.FirstSeen.After(tomb) {
		t.Fatalf("yeni kayıt first_seen mezar taşından sonra olmalı: %v <= %v", d.FirstSeen, tomb)
	}
}
