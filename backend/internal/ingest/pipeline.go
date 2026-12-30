package ingest

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"sync"
	"sync/atomic"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/parser"
	"kyr-analyzer/backend/internal/settings"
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
	// HeartbeatInterval boştaki pipeline'ın nabız aralığıdır; varsayılan 5s.
	HeartbeatInterval time.Duration
	DefaultLoc        *time.Location
	Devices           map[string]model.Device // başlangıç cihaz kayıtları
}

const (
	deviceRefresh  = 60 * time.Second
	insertTimeout  = 10 * time.Second
	maxReplayFails = 5
	finalTimeout   = 10 * time.Second
)

// IngestOptions çalışma anında değişebilen ingest kurallarıdır.
type IngestOptions struct {
	StoreRaw bool            // false ise yeni satırlarda raw boş yazılır
	Rules    []settings.Rule // eşleşen satırlar bilinçli olarak atılır (Filtered)
}

// Pipeline mesajları toplu parse edip sink'e yazar, hatada spool'a alır.
type Pipeline struct {
	cfg   PipelineConfig
	sink  Sink
	spool *Spool
	c     *Counters
	opts  atomic.Pointer[IngestOptions] // ayar döngüsü yazar, flush/replay okur

	// Kabul kararı: yalnız canlı flush'ta uygulanır (spool aktarımında asla).
	acceptMode  atomic.Value // string
	registry    atomic.Pointer[model.DeviceRegistry]
	unkMu       sync.Mutex
	unknown     map[unknownKey]*model.UnknownSender
	unkOverflow uint64

	devices map[string]model.Device
	dirty   map[string]struct{}
	seed    chan map[string]model.Device // kayıt defteri yalnız Run goroutine'ine aittir
	// prunedReg silinen cihazların bellekten düşürüldüğü son kabul kayıt defteridir (yalnız Run).
	prunedReg *model.DeviceRegistry

	// open devre kesicidir: canlı insert hatasında açılır, bir spool aktarımı
	// başarılı olunca kapanır. Açıkken canlı batch'ler doğrudan spool'a gider.
	open atomic.Bool
	// liveSuccess başarılı canlı insert (veya probe) sayısıdır, monoton artar.
	liveSuccess atomic.Uint64
	// lastWriteOK son başarılı logs yazımının unix-ms değeridir (0: yok).
	lastWriteOK atomic.Int64
	// beat Run döngüsünün son nabzının unix-ms değeridir.
	beat      atomic.Int64
	lastProbe time.Time // yalnız Run goroutine'i

	failPath  string // yalnız replay goroutine'i
	failN     int
	failStart uint64 // seri başladığında liveSuccess değeri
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
	if cfg.HeartbeatInterval <= 0 {
		cfg.HeartbeatInterval = 5 * time.Second
	}
	if cfg.DefaultLoc == nil {
		cfg.DefaultLoc = time.UTC
	}
	if c == nil {
		c = &Counters{}
	}
	p := &Pipeline{cfg: cfg, sink: sink, spool: spool, c: c,
		devices: make(map[string]model.Device, len(cfg.Devices)),
		dirty:   map[string]struct{}{},
		unknown: map[unknownKey]*model.UnknownSender{},
		seed:    make(chan map[string]model.Device, 4)}
	for k, v := range cfg.Devices {
		p.devices[k] = v
	}
	p.opts.Store(&IngestOptions{StoreRaw: true})
	p.acceptMode.Store(AcceptAuto)
	// İlk sağlık yazımı Run'dan önce olabilir: nabız kurulumda başlar.
	p.beat.Store(time.Now().UnixMilli())
	return p
}

// SetOptions ingest seçeneklerini atomik olarak değiştirir; eşzamanlı güvenlidir.
// Sonraki flush (ve spool aktarımı) yeni seçeneklerle çalışır.
func (p *Pipeline) SetOptions(o IngestOptions) {
	o.Rules = append([]settings.Rule(nil), o.Rules...)
	p.opts.Store(&o)
}

// Options güncel seçeneklerin kopyasını döner.
func (p *Pipeline) Options() IngestOptions {
	o := *p.opts.Load()
	o.Rules = append([]settings.Rule(nil), o.Rules...)
	return o
}

// ruleMatch kuralın dolu alanları satırla birebir eşitse true döner; boş alan
// her şeye uyar. Tümü boş kural (doğrulamadan kaçmışsa) hiçbir şeye uymaz.
func ruleMatch(r settings.Rule, l *model.Log) bool {
	if r.Type == "" && r.Subtype == "" && r.Action == "" {
		return false
	}
	return (r.Type == "" || r.Type == l.Type) &&
		(r.Subtype == "" || r.Subtype == l.Subtype) &&
		(r.Action == "" || r.Action == l.Action)
}

// applyOptions kurala uyan satırları atar ve atılan sayısını döner (sayacı
// çağıran artırır), StoreRaw=false ise raw'ı boşaltır. msgs nil değilse logs ile hizalı tutulur (spool'a yalnız kalanlar
// gider). Ayrıştırılamayan satırların raw'ı tek içerikleri olduğundan korunur.
func (p *Pipeline) applyOptions(msgs []model.Message, logs []model.Log) ([]model.Message, []model.Log, uint64) {
	o := p.opts.Load()
	if o.StoreRaw && len(o.Rules) == 0 {
		return msgs, logs, 0
	}
	keptM := msgs[:0:0]
	keptL := logs[:0]
	var filtered uint64
	for i := range logs {
		l := &logs[i]
		drop := false
		for _, r := range o.Rules {
			if ruleMatch(r, l) {
				drop = true
				break
			}
		}
		if drop {
			filtered++
			continue
		}
		if !o.StoreRaw && l.Type != "unparsed" {
			l.Raw = ""
		}
		keptL = append(keptL, *l)
		if msgs != nil {
			keptM = append(keptM, msgs[i])
		}
	}
	if msgs == nil {
		keptM = nil
	}
	return keptM, keptL, filtered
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
		// kanalda kalanları boşalt
	drain:
		for {
			select {
			case m, ok := <-in:
				if !ok {
					break drain
				}
				p.c.Received.Add(1)
				batch = append(batch, m)
				if len(batch) >= p.cfg.BatchMaxRows {
					flush(fc)
				}
			default:
				break drain
			}
		}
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

	// Canlı flush'lar kapanış iptalinden bağımsızdır (yalnızca insertTimeout ile
	// sınırlı): sürmekte olan bir insert'i iptal etmek, sunucuya ulaşmış batch'in
	// spool'a alınıp yeniden yazılmasına (kopya) yol açar.
	lctx := context.WithoutCancel(ctx)
	hb := time.NewTicker(p.cfg.HeartbeatInterval)
	defer hb.Stop()
	for {
		p.beatNow()
		select {
		case <-hb.C:
		case <-ctx.Done():
			final()
			return nil
		case d := <-p.seed:
			p.mergeDevices(d)
		case m, ok := <-in:
			if !ok {
				final()
				return nil
			}
			p.c.Received.Add(1)
			batch = append(batch, m)
			if len(batch) >= p.cfg.BatchMaxRows {
				flush(lctx)
				p.upsertDevices(lctx)
				resetTimer()
			}
		case <-timer.C:
			flush(lctx)
			p.upsertDevices(lctx)
			timer.Reset(p.cfg.BatchMaxWait)
		}
	}
}

// flush batch'i parse edip yazar; hata olursa (veya devre açıksa) ham mesajları spool'a alır.
func (p *Pipeline) flush(ctx context.Context, msgs []model.Message) {
	logs := p.parse(msgs)
	p.count(logs)
	msgs, logs = p.acceptRows(msgs, logs)
	p.trackDevices(logs)
	// Canlı yolda filtrelenenler hemen sayılır; spool'a yazılmadıkları için
	// tekrar sayılmazlar.
	msgs, logs, filtered := p.applyOptions(msgs, logs)
	p.c.Filtered.Add(filtered)
	if len(logs) == 0 {
		return
	}
	if p.open.Load() {
		// yarı açık: ReplayInterval'de en çok bir canlı batch probe olarak denenir
		if time.Since(p.lastProbe) >= p.cfg.ReplayInterval {
			p.lastProbe = time.Now()
			if p.insert(ctx, logs) == nil {
				p.open.Store(false)
				p.liveSuccess.Add(1)
				return
			}
		}
	} else {
		err := p.insert(ctx, logs)
		if err == nil {
			p.liveSuccess.Add(1)
			return
		}
		slog.Error("InsertLogs başarısız, devre açıldı; mesajlar spool'a yazılıyor", "rows", len(msgs), "err", err)
		p.lastProbe = time.Now()
		p.open.Store(true)
	}
	werr := p.spool.Write(msgs)
	if werr == nil {
		p.c.Spooled.Add(uint64(len(msgs)))
		return
	}
	// spool yazılamadı: son çare doğrudan insert dene
	if err := p.insert(ctx, logs); err == nil {
		p.open.Store(false)
		p.liveSuccess.Add(1)
		return
	}
	if errors.Is(werr, ErrSpoolFull) {
		slog.Error("spool dolu, mesajlar düşürüldü", "count", len(msgs))
	} else {
		slog.Error("spool yazılamadı, mesajlar düşürüldü", "count", len(msgs), "err", werr)
	}
	p.c.Dropped.Add(uint64(len(msgs)))
}

func (p *Pipeline) insert(ctx context.Context, logs []model.Log) error {
	ictx, cancel := context.WithTimeout(ctx, insertTimeout)
	defer cancel()
	if err := p.sink.InsertLogs(ictx, logs); err != nil {
		return err
	}
	p.c.Written.Add(uint64(len(logs)))
	p.lastWriteOK.Store(time.Now().UnixMilli())
	return nil
}

// Heartbeat Run döngüsünün son canlılık zamanıdır; döngü takılırsa ilerlemez.
func (p *Pipeline) Heartbeat() time.Time { return time.UnixMilli(p.beat.Load()) }

func (p *Pipeline) beatNow() { p.beat.Store(time.Now().UnixMilli()) }

// LastWriteOK son başarılı logs yazımının zamanıdır (hiç yoksa sıfır).
// Canlı insert, probe ve spool aktarımı insert()'ten geçtiği için hepsini kapsar.
func (p *Pipeline) LastWriteOK() time.Time {
	v := p.lastWriteOK.Load()
	if v == 0 {
		return time.Time{}
	}
	return time.UnixMilli(v)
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

// SeedDevices çalışan pipeline'ın cihaz kayıt defterine (ör. geç yüklenen
// ClickHouse kayıtları) güvenle ekleme yapar: kayıt Run döngüsüne iletilir.
// Aynı devid için daha eski FirstSeen ve daha yeni LastSeen korunur.
func (p *Pipeline) SeedDevices(ctx context.Context, d map[string]model.Device) {
	if len(d) == 0 {
		return
	}
	select {
	case p.seed <- d:
	case <-ctx.Done():
	}
}

func (p *Pipeline) mergeDevices(in map[string]model.Device) {
	for id, d := range in {
		cur, ok := p.devices[id]
		if !ok {
			p.devices[id] = d
			continue
		}
		if !d.FirstSeen.IsZero() && (cur.FirstSeen.IsZero() || d.FirstSeen.Before(cur.FirstSeen)) {
			cur.FirstSeen = d.FirstSeen
		}
		if d.LastSeen.After(cur.LastSeen) {
			cur.LastSeen = d.LastSeen
		}
		if cur.DevName == "" {
			cur.DevName = d.DevName
		}
		p.devices[id] = cur
		p.dirty[id] = struct{}{} // düzeltilmiş first_seen yeniden yazılsın
	}
}

// pruneDeleted kabul kayıt defteri değiştiyse panelden silinmiş (mezar taşlı) cihazların
// silmeden önceki bellek kayıtlarını düşürür; aksi halde bu kayıtlar yenileme veya ad
// değişikliğiyle devices'a yeniden yazılır ve silinen cihaz geri gelir.
func (p *Pipeline) pruneDeleted() {
	reg := p.registry.Load()
	if reg == p.prunedReg {
		return
	}
	p.prunedReg = reg
	if reg == nil || len(reg.Deleted) == 0 {
		return
	}
	for id, d := range p.devices {
		if reg.Tombstoned(id, d.FirstSeen) {
			delete(p.devices, id)
			delete(p.dirty, id)
		}
	}
}

func (p *Pipeline) trackDevices(logs []model.Log) {
	p.pruneDeleted()
	reg := p.registry.Load()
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
		if ok && reg.Tombstoned(l.DevID, d.FirstSeen) {
			ok = false // silinmiş kaydın yerine yeni kayıt (auto modunda yeniden kaydolma)
		}
		if !ok {
			p.devices[l.DevID] = model.Device{DevID: l.DevID, DevName: l.DevName, Vendor: l.Vendor,
				Transport: l.Transport, SourceIP: l.SourceIP, FirstSeen: seen, LastSeen: seen}
			p.dirty[l.DevID] = struct{}{}
			continue
		}
		if seen.Sub(d.LastSeen) >= deviceRefresh || (l.DevName != "" && l.DevName != d.DevName) || (l.Vendor != "" && l.Vendor != d.Vendor) {
			if l.DevName != "" {
				d.DevName = l.DevName
			}
			d.Transport, d.SourceIP = l.Transport, l.SourceIP
			if l.Vendor != "" {
				d.Vendor = l.Vendor
			}
			if seen.After(d.LastSeen) {
				d.LastSeen = seen
			}
			p.devices[l.DevID] = d
			p.dirty[l.DevID] = struct{}{}
		}
	}
}

func (p *Pipeline) upsertDevices(ctx context.Context) {
	p.pruneDeleted()
	if len(p.dirty) == 0 || p.open.Load() {
		return
	}
	reg := p.registry.Load()
	devs := make([]model.Device, 0, len(p.dirty))
	for id := range p.dirty {
		d := p.devices[id]
		if reg.Tombstoned(id, d.FirstSeen) {
			delete(p.devices, id)
			delete(p.dirty, id)
			continue
		}
		devs = append(devs, d)
	}
	if len(devs) == 0 {
		return
	}
	uctx, cancel := context.WithTimeout(ctx, insertTimeout)
	defer cancel()
	if err := p.sink.UpsertDevices(uctx, devs); err != nil {
		slog.Error("UpsertDevices başarısız, sonraki flush'ta yeniden denenecek", "err", err)
		return
	}
	clear(p.dirty)
}

// replayLoop başlangıçta ve her ReplayInterval'de spool'u boşaltmaya çalışır;
// başarı sürdükçe tick beklemeden sıradaki dosyaya geçer.
func (p *Pipeline) replayLoop(ctx context.Context) {
	t := time.NewTicker(p.cfg.ReplayInterval)
	defer t.Stop()
	for {
		for p.replayOne(ctx) {
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// replayOne en eski dosyayı oynatır; sıradakine geçmek için true döner.
func (p *Pipeline) replayOne(ctx context.Context) bool {
	if ctx.Err() != nil {
		return false
	}
	path, msgs, ok, err := p.spool.Oldest()
	if err != nil {
		slog.Error("spool okunamadı", "err", err)
		return false
	}
	if !ok {
		return false
	}
	// Başlamış aktarım kapanışta iptal edilmez (kopya önleme), insertTimeout ile sınırlı.
	// Aktarımda filtrelenenler yalnız dosya başarıyla işlenince sayılır;
	// başarısız tekrarlar aynı satırları yeniden saymaz.
	_, logs, filtered := p.applyOptions(nil, p.parse(msgs))
	if len(logs) == 0 {
		// Hepsi filtrelendi: insert yok, devre kesici gerçek bir insert olmadan kapanmaz.
		if err := p.spool.Remove(path); err != nil {
			slog.Error("spool dosyası silinemedi", "file", path, "err", err)
			return false
		}
		p.failPath, p.failN = "", 0
		// Dosya bilinçli olarak boşaltıldı: spool ilerliyor, yazım sağlıklı sayılır.
		p.lastWriteOK.Store(time.Now().UnixMilli())
		p.c.Filtered.Add(filtered)
		p.c.SpoolReplayed.Add(uint64(len(msgs)))
		return true
	}
	if err := p.insert(context.WithoutCancel(ctx), logs); err != nil {
		slog.Warn("spool aktarımı başarısız, sonraki turda denenecek", "file", path, "err", err)
		// aynı dosya art arda başarısız ve bu seri boyunca canlı bir insert
		// başarılı olduysa sink sağlam, dosya zehirlidir: ayır, Dropped'a ekle.
		// Canlı trafik yoksa hiçbir şey ayrılmaz (yalnızca yeniden denenir).
		if path != p.failPath {
			p.failPath, p.failN, p.failStart = path, 0, p.liveSuccess.Load()
		}
		p.failN++
		if p.failN >= maxReplayFails && p.liveSuccess.Load() > p.failStart {
			if qerr := p.spool.Quarantine(path); qerr != nil {
				slog.Error("zehirli spool dosyası ayrılamadı", "file", path, "err", qerr)
			} else {
				slog.Error("zehirli spool dosyası .failed olarak ayrıldı", "file", path, "messages", len(msgs))
				p.c.Dropped.Add(uint64(len(msgs)))
				p.failPath, p.failN = "", 0
				return true
			}
		}
		return false
	}
	p.failPath, p.failN = "", 0
	p.open.Store(false)
	p.c.Filtered.Add(filtered)
	p.c.SpoolReplayed.Add(uint64(len(msgs)))
	if err := p.spool.Remove(path); err != nil {
		slog.Error("spool dosyası silinemedi", "file", path, "err", err)
		return false
	}
	return true
}

type unknownKey struct {
	day   time.Time
	ip    netip.Addr
	devid string
}

const (
	unknownSampleLen = 200
	maxUnknownKeys   = 10000
)

// SetAcceptMode kabul modunu ("auto" | "registered") atomik değiştirir.
func (p *Pipeline) SetAcceptMode(mode string) { p.acceptMode.Store(mode) }

// AcceptMode güncel kabul modunu döner.
func (p *Pipeline) AcceptMode() string { m, _ := p.acceptMode.Load().(string); return m }

// SetRegistry kabul kararında kullanılan kayıt defterini atomik değiştirir.
func (p *Pipeline) SetRegistry(r *model.DeviceRegistry) { p.registry.Store(r) }

// acceptRows reddedilen satırları ayıklar (Rejected sayar, bilinmeyen gönderici
// olarak kaydeder); msgs logs ile hizalı tutulur. Yalnız canlı flush çağırır.
// Hiçbir satır reddedilmezse girdi dilimleri aynen (kopyasız) döner; kopya ilk
// reddedilen satırda oluşturulur.
func (p *Pipeline) acceptRows(msgs []model.Message, logs []model.Log) ([]model.Message, []model.Log) {
	reg := p.registry.Load()
	if reg == nil {
		return msgs, logs
	}
	mode, _ := p.acceptMode.Load().(string)
	var keptM []model.Message
	var keptL []model.Log
	var rejected uint64
	for i := range logs {
		l := &logs[i]
		if accept(mode, reg, l) {
			if rejected > 0 {
				keptM = append(keptM, msgs[i])
				keptL = append(keptL, *l)
			}
			continue
		}
		if rejected == 0 {
			keptM = make([]model.Message, i, len(logs))
			keptL = make([]model.Log, i, len(logs))
			copy(keptM, msgs[:i])
			copy(keptL, logs[:i])
		}
		rejected++
		p.recordUnknown(l)
	}
	if rejected == 0 {
		return msgs, logs
	}
	p.c.Rejected.Add(rejected)
	return keptM, keptL
}

func (p *Pipeline) recordUnknown(l *model.Log) {
	seen := l.ReceivedAt
	if seen.IsZero() {
		seen = l.Ts
	}
	seen = seen.UTC()
	sample := l.Raw
	if len(sample) > unknownSampleLen {
		sample = sample[:unknownSampleLen]
	}
	p.mergeUnknown(model.UnknownSender{Day: seen.Truncate(24 * time.Hour), SourceIP: l.SourceIP.Unmap(),
		DevID: l.DevID, DevName: l.DevName, Count: 1, FirstSeen: seen, LastSeen: seen, Sample: sample})
}

// mergeUnknown özeti (day, ip, devid) anahtarına katar; üst sınır aşılırsa
// yeni anahtar düşer ve taşma sayılır.
func (p *Pipeline) mergeUnknown(n model.UnknownSender) {
	k := unknownKey{day: n.Day, ip: n.SourceIP, devid: n.DevID}
	p.unkMu.Lock()
	defer p.unkMu.Unlock()
	u, ok := p.unknown[k]
	if !ok {
		if len(p.unknown) >= maxUnknownKeys {
			p.unkOverflow++ // sahte kaynaklı sel belleği şişirmesin; sayaç Rejected'da zaten var
			return
		}
		c := n
		p.unknown[k] = &c
		return
	}
	u.Count += n.Count
	if n.DevName != "" {
		u.DevName = n.DevName
	}
	if n.FirstSeen.Before(u.FirstSeen) {
		u.FirstSeen = n.FirstSeen
	}
	if n.LastSeen.After(u.LastSeen) {
		u.LastSeen = n.LastSeen
	}
}

// RestoreUnknown yazılamayan özetleri geri katar; sonraki DrainUnknown yeniden dener.
func (p *Pipeline) RestoreUnknown(us []model.UnknownSender) {
	for _, u := range us {
		p.mergeUnknown(u)
	}
}

// DrainUnknown biriken kayıtsız gönderici özetlerini verir ve sıfırlar.
// Üst sınır nedeniyle düşen gönderici olduysa drain başına bir kez uyarır.
func (p *Pipeline) DrainUnknown() []model.UnknownSender {
	p.unkMu.Lock()
	defer p.unkMu.Unlock()
	if p.unkOverflow > 0 {
		slog.Warn("kayıtsız gönderici üst sınırı aşıldı, bazı göndericiler listelenmedi", "dusen", p.unkOverflow, "sinir", maxUnknownKeys)
		p.unkOverflow = 0
	}
	if len(p.unknown) == 0 {
		return nil
	}
	out := make([]model.UnknownSender, 0, len(p.unknown))
	for _, u := range p.unknown {
		out = append(out, *u)
	}
	clear(p.unknown)
	return out
}
