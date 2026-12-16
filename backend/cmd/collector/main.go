// Komut collector FortiGate syslog'unu alır, parse eder ve ClickHouse'a yazar.
package main

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	"kyr-analyzer/backend/internal/agent"
	"kyr-analyzer/backend/internal/config"
	"kyr-analyzer/backend/internal/ingest"
	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/retention"
	"kyr-analyzer/backend/internal/settings"
	"kyr-analyzer/backend/internal/store"
	"kyr-analyzer/backend/internal/syslog"
	"kyr-analyzer/backend/migrations"

	_ "time/tzdata"
)

const (
	connectTimeout  = 60 * time.Second
	connectInterval = 2 * time.Second
	retryLogEvery   = 30 * time.Second
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "healthcheck" {
		os.Exit(healthcheck())
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("collector başlatılamadı", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	sigCtx, stopSig := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stopSig()

	opts := store.Options{Addr: cfg.ClickHouseAddr, Database: cfg.ClickHouseDB, User: cfg.ClickHouseUser, Password: cfg.ClickHousePassword}
	conn, ready := connect(sigCtx, log, opts)
	defer conn.Close()
	writer := store.NewWriter(conn)

	// Şema ve cihaz tablosu: hazırsa şimdi, değilse arka planda tekrar denenir.
	devices := map[string]model.Device{}
	if ready {
		if devs, err := prepare(sigCtx, conn, writer); err != nil {
			log.Warn("migrate/cihaz yükleme başarısız, arka planda tekrarlanacak", "err", err)
			ready = false
		} else {
			devices = devs
		}
	}
	spool, err := ingest.OpenSpool(cfg.SpoolDir, cfg.SpoolMaxBytes)
	if err != nil {
		return err
	}
	counters := &ingest.Counters{}
	pipe := ingest.NewPipeline(ingest.PipelineConfig{
		BatchMaxRows: cfg.BatchMaxRows,
		BatchMaxWait: cfg.BatchMaxWait,
		DefaultLoc:   cfg.DefaultTZ,
		Devices:      devices,
	}, writer, spool, counters)

	if !ready {
		go retryPrepare(sigCtx, log, conn, writer, func(d map[string]model.Device) { pipe.SeedDevices(sigCtx, d) })
	}

	// Sağlık dosyası: dinleyiciler açılmadan önce bir kez, sonra periyodik yazılır.
	startedAt := time.Now()
	healthCtx, healthCancel := context.WithCancel(context.Background())
	defer healthCancel()
	healthDone := make(chan struct{})
	healthPath := filepath.Join(cfg.SpoolDir, healthFile)
	writeHealth := func() {
		h := ingest.Health{Updated: pipe.Heartbeat(), Started: startedAt, LastWriteOK: pipe.LastWriteOK(), SpoolBytes: spool.Size()}
		if err := ingest.WriteHealth(healthPath, h); err != nil {
			log.Warn("sağlık dosyası yazılamadı", "err", err)
		}
	}
	writeHealth()
	go func() {
		defer close(healthDone)
		healthLoop(healthCtx, healthInterval(), writeHealth)
	}()

	queue := make(chan model.Message, cfg.QueueSize)
	srv := syslog.New(syslog.Config{
		UDPAddr: cfg.UDPAddr, TCPAddr: cfg.TCPAddr, TCPReliableAddr: cfg.TCPReliableAddr,
		UDPReadBuffer: cfg.UDPReadBuffer,
	}, queue)
	// Dinleyici ömrü sinyalden bağımsızdır: kapanışı Close ile biz yönetiriz.
	if err := srv.Start(context.Background()); err != nil {
		return err
	}
	udp, tcp, rel := srv.Addrs()
	log.Info("collector dinliyor", "udp", str(udp), "tcp", str(tcp), "tcp_reliable", str(rel))

	pipeCtx, pipeCancel := context.WithCancel(context.Background())
	pipeDone := make(chan error, 1)
	go func() { pipeDone <- pipe.Run(pipeCtx, queue) }()

	// Ayar uygulama ve disk sınırı döngüleri kendi goroutine'lerinde çalışır;
	// ingest onları beklemez, hataları loglanır ve sonraki turda yeniden denenir.
	// İlk başarılı ayar turuna dek (CH açılışta erişilemezse CH gelene dek)
	// ingest varsayılanla çalışır: raw saklanır, filtre kuralları uygulanmaz.
	bgCtx, bgCancel := context.WithCancel(context.Background())
	bgDone := make(chan struct{}, 2)
	setStore := settings.NewStore(conn)
	chStore := retention.NewCHStore(conn)
	applier := settings.NewApplier(setStore, append(settings.DDLHooks(conn), ingestHooks(pipe)...),
		diskUsage(chStore, settings.DiskFreeFunc(conn), spool.Size), log)
	janitor := retention.NewJanitor(chStore, retention.SettingsCap(setStore), spool.Size, log)
	janitor.RawDays = retention.SettingsRawDays(setStore)
	archiver := retention.NewCHArchiver(conn)
	janitor.Archiver, janitor.Pinned = archiver, archiver.Pinned
	janitor.ArchiveOn = retention.SettingsArchive(setStore)
	janitor.ArchiveDays = retention.SettingsArchiveDays(setStore)
	// archive_days ile silinmiş işaretlenen arşivlerin dosyalarını host ajanı kaldırır.
	// KYR_AGENT_DIR yoksa (ajan bağlanmamış) bildirim atlanır; dosyalar bir sonraki prune işinde silinir.
	if dir := os.Getenv("KYR_AGENT_DIR"); dir != "" {
		ac := &agent.Client{Dir: dir, Now: time.Now}
		janitor.PruneNotify = func(context.Context) error {
			_, err := ac.Request("archive-prune", "janitor")
			return err
		}
	}
	go func() { defer func() { bgDone <- struct{}{} }(); applier.Run(bgCtx) }()
	regDone := make(chan struct{})
	go func() { defer close(regDone); registryLoop(bgCtx, log, writer, pipe) }()
	go func() { defer func() { bgDone <- struct{}{} }(); janitor.Run(bgCtx) }()

	statsCtx, statsCancel := context.WithCancel(context.Background())
	statsDone := make(chan struct{})
	go func() {
		defer close(statsDone)
		statsLoop(statsCtx, log, cfg, writer, counters, srv, pipe, janitor.ArchiveFailures)
	}()

	<-sigCtx.Done()
	log.Info("kapanış başladı")
	// Sıra: dinleyicileri kapat -> pipeline'ı iptal et (kanalı boşaltır, son flush) -> bekle.
	_ = srv.Close()
	bgCancel()
	pipeCancel()
	if err := <-pipeDone; err != nil {
		log.Error("pipeline hata ile çıktı", "err", err)
	}
	statsCancel()
	<-statsDone
	healthCancel()
	<-healthDone
	<-bgDone
	<-bgDone
	<-regDone
	log.Info("collector durdu")
	return nil
}

// diskUsage ilk disk sınırı için kyr kullanımını (aktif parçalar + spool,
// janitor ile aynı ölçü) ve boş diski verir.
func diskUsage(db retention.DB, free func(context.Context) (uint64, error), spool func() int64) settings.DiskUsageFunc {
	return func(ctx context.Context) (uint64, uint64, error) {
		used, err := db.UsedBytes(ctx)
		if err != nil {
			return 0, 0, err
		}
		f, err := free(ctx)
		if err != nil {
			return 0, 0, err
		}
		return used + uint64(max(spool(), 0)), f, nil
	}
}

// ingestHooks pipeline seçeneklerini değiştiren süreç içi kancalardır (DDL yok).
func ingestHooks(pipe *ingest.Pipeline) []settings.Hook {
	return []settings.Hook{
		{Key: "ingest.store_raw", Local: true, Apply: func(_ context.Context, v any) error {
			b, ok := v.(bool)
			if !ok {
				return fmt.Errorf("geçersiz değer: %v", v)
			}
			o := pipe.Options()
			o.StoreRaw = b
			pipe.SetOptions(o)
			return nil
		}},
		{Key: "filters.rules", Local: true, Apply: func(_ context.Context, v any) error {
			r, ok := v.([]settings.Rule)
			if !ok {
				return fmt.Errorf("geçersiz değer: %v", v)
			}
			o := pipe.Options()
			o.Rules = r
			pipe.SetOptions(o)
			return nil
		}},
		{Key: "devices.accept_mode", Local: true, Apply: func(_ context.Context, v any) error {
			m, ok := v.(string)
			if !ok || (m != ingest.AcceptAuto && m != ingest.AcceptRegistered) {
				return fmt.Errorf("geçersiz değer: %v", v)
			}
			pipe.SetAcceptMode(m)
			return nil
		}},
	}
}

// registryInterval kabul kayıt defterinin yenileme aralığıdır.
const registryInterval = 10 * time.Second

// registryLoop kayıt defterini hemen ve sonra her registryInterval'de yükler.
// Hatada önceki kayıt defteri korunur (ilk yüklemeden önce her şey kabul edilir).
func registryLoop(ctx context.Context, log *slog.Logger, w *store.Writer, pipe *ingest.Pipeline) {
	fails := 0
	load := func() {
		lctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		defer cancel()
		reg, err := w.LoadRegistry(lctx)
		if err != nil {
			if ctx.Err() == nil {
				fails++
				log.Warn("cihaz kayıt defteri yüklenemedi, önceki korunuyor", "err", err)
				// Kabul listesi modunda süregelen hata sessizce herkesi kabul etmek
				// demektir: 6 ardışık hatadan (~1 dk) sonra dakikada bir uyar.
				if mode := pipe.AcceptMode(); mode == ingest.AcceptRegistered && fails >= 6 && (fails-6)%6 == 0 {
					log.Error("kabul modu 'yalnız kayıtlı cihazlar' ama kayıt defteri yüklenemiyor; kayıt defteri eski/boş olduğundan istenmeyen göndericiler kabul ediliyor olabilir", "ardisik_hata", fails)
				}
			}
			return
		}
		fails = 0
		pipe.SetRegistry(reg)
	}
	load()
	t := time.NewTicker(registryInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			load()
		}
	}
}

// drainUnknown biriken kayıtsız gönderici özetlerini yazar; hata sayaçları
// etkilemez; başarısız özetler pipeline'a geri katılır ve yeniden denenir.
func drainUnknown(log *slog.Logger, w *store.Writer, pipe *ingest.Pipeline) {
	us := pipe.DrainUnknown()
	if len(us) == 0 {
		return
	}
	ictx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := w.InsertUnknownSenders(ictx, us); err != nil {
		pipe.RestoreUnknown(us)
		log.Warn("kayıtsız göndericiler yazılamadı, sonraki turda yeniden denenecek", "count", len(us), "err", err)
	}
}

func str(a net.Addr) string {
	if a == nil {
		return ""
	}
	return a.String()
}

// connect ClickHouse hazır olana dek 60 sn'ye kadar dener. Başarısız olursa
// tembel (ping'siz) bir bağlantı döner; sürücü sonradan kendi yeniden bağlanır.
func connect(ctx context.Context, log *slog.Logger, o store.Options) (driver.Conn, bool) {
	deadline := time.Now().Add(connectTimeout)
	for {
		conn, err := store.Open(ctx, o)
		if err == nil {
			return conn, true
		}
		log.Warn("clickhouse'a bağlanılamadı", "err", err)
		if time.Now().After(deadline) || ctx.Err() != nil {
			break
		}
		select {
		case <-ctx.Done():
		case <-time.After(connectInterval):
		}
	}
	log.Error("clickhouse hazır değil; dinleme başlıyor, veriler spool'a yazılacak")
	conn, err := clickhouse.Open(&clickhouse.Options{
		Addr:        []string{o.Addr},
		Auth:        clickhouse.Auth{Database: o.Database, Username: o.User, Password: o.Password},
		DialTimeout: 5 * time.Second,
	})
	if err != nil {
		// Open yalnızca geçersiz ayarda hata verir; ağ erişimi denemez.
		log.Error("clickhouse istemcisi oluşturulamadı", "err", err)
		os.Exit(1)
	}
	return conn, false
}

func prepare(ctx context.Context, conn driver.Conn, w *store.Writer) (map[string]model.Device, error) {
	if _, err := store.Migrate(ctx, conn, migrations.FS); err != nil {
		return nil, err
	}
	return w.LoadDevices(ctx)
}

// retryPrepare Migrate/LoadDevices başarılı olana dek tekrar dener; hatayı en
// fazla 30 sn'de bir loglar. Yüklenen cihazlar seed ile çalışan pipeline'a
// birleştirilir (first_seen korunur).
func retryPrepare(ctx context.Context, log *slog.Logger, conn driver.Conn, w *store.Writer, seed func(map[string]model.Device)) {
	var lastLog time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(connectInterval):
		}
		if err := conn.Ping(ctx); err == nil {
			if devs, err := prepare(ctx, conn, w); err == nil {
				seed(devs)
				log.Info("clickhouse hazır, migrate tamamlandı", "devices", len(devs))
				return
			} else if time.Since(lastLog) >= retryLogEvery {
				log.Warn("migrate/cihaz yükleme tekrar başarısız", "err", err)
				lastLog = time.Now()
			}
		} else if time.Since(lastLog) >= retryLogEvery {
			log.Warn("clickhouse hâlâ erişilemiyor", "err", err)
			lastLog = time.Now()
		}
	}
}

func udpPort(addr string) (int, bool) {
	_, p, err := net.SplitHostPort(addr)
	if err != nil {
		return 0, false
	}
	n, err := strconv.Atoi(p)
	return n, err == nil && n > 0
}

func statsLoop(ctx context.Context, log *slog.Logger, cfg config.Config, w *store.Writer, c *ingest.Counters, srv *syslog.Server, pipe *ingest.Pipeline, archiveFailures func() uint64) {
	host, _ := os.Hostname()
	port, havePort := udpPort(cfg.UDPAddr)
	if cfg.UDPAddr == "" {
		havePort = false
	}
	prev := c.Snapshot()
	var prevTrunc, prevDrops, prevSrvDropped, prevArchFail uint64
	pend := pendingStats{path: filepath.Join(cfg.SpoolDir, pendingStatsFile)}
	// Önceki süreç kapanışta yazamadığı sayaçları diske bıraktıysa birikime kat.
	if ok, err := pend.restore(); err != nil {
		log.Warn("bekleyen stats dosyası okunamadı, siliniyor", "err", err)
		_ = os.Remove(pend.path)
	} else if ok {
		log.Info("önceki süreçten bekleyen stats yüklendi", "file", pend.path)
	}
	emit := func(final bool) {
		d := c.Delta(prev)
		// prev, Delta'nın gördüğü değerlerle ilerletilir (araya giren artışlar kaybolmaz).
		prev.Received += d.Received
		prev.Parsed += d.Parsed
		prev.ParseErrors += d.ParseErrors
		prev.Written += d.Written
		prev.Spooled += d.Spooled
		prev.SpoolReplayed += d.SpoolReplayed
		prev.Dropped += d.Dropped
		prev.Filtered += d.Filtered
		prev.Rejected += d.Rejected
		tr := srv.Truncated()
		d.Truncated, prevTrunc = tr-prevTrunc, tr
		// Dinleyicinin kapanışta iletemediği mesajlar da dropped'a sayılır.
		sd := srv.Dropped()
		d.Dropped += sd - prevSrvDropped
		prevSrvDropped = sd
		af := archiveFailures()
		if af >= prevArchFail {
			d.ArchiveFailures = af - prevArchFail
		}
		prevArchFail = af
		if havePort {
			if dr, err := syslog.UDPDrops("/proc/net", port); err != nil {
				log.Warn("udp drop sayacı okunamadı", "err", err)
			} else {
				if dr >= prevDrops {
					d.UDPKernelDrops = dr - prevDrops
				}
				prevDrops = dr
			}
		}
		d.Host, d.Ts = host, time.Now().UTC()
		drainUnknown(log, w, pipe)
		// ctx iptal olmuş olabilir (son yazım): taze bağlam kullan.
		ictx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		// Yazım başarısızsa delta birikir; sonraki başarılı satır tüm pencereyi taşır.
		total := pend.add(d)
		if err := w.InsertStats(ictx, total); err != nil {
			if final {
				// Süreç bitiyor: birikim diske, sonraki açılışta yüklenir.
				if perr := pend.persist(); perr != nil {
					log.Error("stats yazılamadı ve diske kaydedilemedi, sayaçlar kayboldu", "err", err, "persist_err", perr)
				} else {
					log.Warn("stats yazılamadı, birikim diske kaydedildi", "err", err, "file", pend.path)
				}
				return
			}
			log.Warn("stats yazılamadı, delta biriktiriliyor", "err", err)
			return
		}
		if err := pend.flushed(); err != nil {
			log.Warn("bekleyen stats dosyası silinemedi", "err", err)
		}
	}
	t := time.NewTicker(cfg.StatsInterval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			emit(true) // kapanışta pipeline boşaldıktan sonra son delta
			return
		case <-t.C:
			emit(false)
		}
	}
}

// healthTarget TCP dinleyicisinin yerel dial adresini türetir; TCP kapalıysa
// güvenilir TCP adresine düşer. İkisi de yoksa ok=false.
func healthTarget(tcpAddr, relAddr string) (string, bool) {
	for _, a := range []string{tcpAddr, relAddr} {
		if a == "" {
			continue
		}
		_, p, err := net.SplitHostPort(a)
		if err != nil || p == "" {
			continue
		}
		return net.JoinHostPort("127.0.0.1", p), true
	}
	return "", false
}

const healthFile = "health.json"

// healthInterval KYR_HEALTH_INTERVAL'i okur (varsayılan 10s); geçersizse varsayılan.
func healthInterval() time.Duration {
	if d, err := time.ParseDuration(envOr("KYR_HEALTH_INTERVAL", "10s")); err == nil && d > 0 {
		return d
	}
	return 10 * time.Second
}

// healthLoop her aralıkta write çağırır; ctx iptalinde döner.
func healthLoop(ctx context.Context, every time.Duration, write func()) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			write()
		}
	}
}

func envOr(k, def string) string {
	if v, ok := os.LookupEnv(k); ok {
		return v
	}
	return def
}

// healthcheck dinleyiciye TCP bağlanır; 0 = sağlıklı. (distroless'ta shell yok.)
func healthcheck() int {
	if addr, ok := healthTarget(envOr("KYR_TCP_ADDR", ":5514"), envOr("KYR_TCP_RELIABLE_ADDR", ":5601")); ok {
		c, err := net.DialTimeout("tcp", addr, 2*time.Second)
		if err != nil {
			os.Stderr.WriteString("healthcheck: " + err.Error() + "\n")
			return 1
		}
		_ = c.Close()
	}
	// config.Load ile aynı değişken ve varsayılan.
	if err := ingest.CheckHealth(filepath.Join(envOr("KYR_SPOOL_DIR", "/data/spool"), healthFile), time.Now()); err != nil {
		os.Stderr.WriteString("healthcheck: " + err.Error() + "\n")
		return 1
	}
	return 0
}
