// Komut api, kyr-analyzer REST API sunucusudur (alt komutlar: healthcheck, hash-password, reset-password, reset-totp).
package main

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"sync/atomic"
	"syscall"
	"time"

	"kyr-analyzer/backend/internal/agent"
	"kyr-analyzer/backend/internal/alerts"
	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/api"
	"kyr-analyzer/backend/internal/audit"
	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/ban"
	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/config"
	"kyr-analyzer/backend/internal/directory"
	"kyr-analyzer/backend/internal/geoip"
	"kyr-analyzer/backend/internal/incident"
	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/report"
	"kyr-analyzer/backend/internal/retention"
	"kyr-analyzer/backend/internal/settings"
	"kyr-analyzer/backend/internal/store"
	"kyr-analyzer/backend/migrations"

	"github.com/ClickHouse/clickhouse-go/v2"
	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"

	_ "time/tzdata"
)

const (
	connectTimeout  = 60 * time.Second
	connectInterval = 2 * time.Second
	retryLogEvery   = 30 * time.Second
	healthURL       = "http://127.0.0.1:8080/api/health"
)

func main() {
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "healthcheck":
			os.Exit(healthcheck(healthURL))
		case "hash-password":
			if err := hashPassword(os.Stdin, os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "hash-password:", err)
				os.Exit(1)
			}
			return
		case "reset-password":
			if len(os.Args) != 3 {
				fmt.Fprintln(os.Stderr, "kullanım: api reset-password <kullanıcı>")
				os.Exit(1)
			}
			if err := resetPasswordCLI(os.Args[2], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "reset-password:", err)
				os.Exit(1)
			}
			return
		case "reset-totp":
			if len(os.Args) != 3 {
				fmt.Fprintln(os.Stderr, "kullanım: api reset-totp <kullanıcı>")
				os.Exit(1)
			}
			if err := resetTOTPCLI(os.Args[2], os.Stdout); err != nil {
				fmt.Fprintln(os.Stderr, "reset-totp:", err)
				os.Exit(1)
			}
			return
		}
	}
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	slog.SetDefault(log)
	if err := run(log); err != nil {
		log.Error("api başlatılamadı", "err", err)
		os.Exit(1)
	}
}

func run(log *slog.Logger) error {
	cfg, err := config.LoadAPI()
	if err != nil {
		return err
	}
	sigCtx, stopSig := signal.NotifyContext(context.Background(), syscall.SIGTERM, syscall.SIGINT)
	defer stopSig()

	conn, err := connect(sigCtx, log, store.Options{
		Addr: cfg.ClickHouseAddr, Database: cfg.ClickHouseDB, User: cfg.ClickHouseUser, Password: cfg.ClickHousePassword,
		Settings: serverSettings(cfg.QueryTimeout),
	})
	if err != nil {
		return err
	}
	defer conn.Close()

	// Yalnız ayar yazımı için ayrı, salt okunur olmayan ve sıkı sınırlı bağlantı.
	wconn, err := connect(sigCtx, log, store.Options{
		Addr: cfg.ClickHouseAddr, Database: cfg.ClickHouseDB, User: cfg.ClickHouseUser, Password: cfg.ClickHousePassword,
		Settings: writerSettings(),
	})
	if err != nil {
		return err
	}
	defer wconn.Close()

	// Arşiv geri yükleme (RESTORE) uzun sürebilir: wconn'un 5 sn / 64 MiB sınırları uygun değil.
	aconn, err := connect(sigCtx, log, store.Options{
		Addr: cfg.ClickHouseAddr, Database: cfg.ClickHouseDB, User: cfg.ClickHouseUser, Password: cfg.ClickHousePassword,
		Settings: archiveSettings(),
	})
	if err != nil {
		return err
	}
	defer aconn.Close()

	users := store.NewUserStore(wconn)
	a := auth.New(auth.Config{SessionTTL: cfg.SessionTTL, Secure: cfg.CookieSecure, Sessions: store.NewSessionStore(wconn)}, users, time.Now)

	// Migration'ları collector uygular; API, şema + ilk yönetici + kullanıcı önbelleği
	// hazır olana dek hazır sayılmaz.
	var ready atomic.Bool
	go waitMigrations(sigCtx, log, conn, func(ctx context.Context) error {
		return bootstrapUsers(ctx, log, a, cfg.AdminUser, cfg.AdminPasswordHash)
	}, &ready)
	// GeoIP sözlükleri en iyi çabayla kurulur: başarısızlık API'yi hazırlıksız bırakmaz,
	// yalnız sanal geo sütunlu sorgular 503 verir; başarana dek arka planda yeniden denenir.
	// Şifre içerdiğinden migration'da değil burada yaratılır (yazma yetkili bağlantı).
	// Updater ve elle yükleme, sözlükler kurulana dek içe aktarmaz (aksi halde SYSTEM RELOAD "bulunamadı" verir).
	var dictsReady atomic.Bool
	go ensureGeoLoop(sigCtx, log, ready.Load, geoRetryEvery, func(ctx context.Context) error {
		if err := store.NewReader(wconn).EnsureGeoDicts(ctx, cfg.ClickHouseDB, cfg.ClickHouseUser, cfg.ClickHousePassword); err != nil {
			return err
		}
		dictsReady.Store(true)
		// Önceki içe aktarmalardan kalan stage kopyalarını boşalt (disk yer kaplamasın).
		store.NewReader(wconn).TruncateGeoStages(ctx)
		// Sözlükleri arka planda ısıt: ilk IP kartı/Trafik görünümü yükleme bedelini ödemesin.
		go func() {
			if err := store.NewReader(wconn).WarmGeoDicts(sigCtx); err != nil {
				log.Warn("geo sözlükleri ısıtılamadı", "err", err)
			}
		}()
		return nil
	})
	go a.Run(sigCtx)

	// Yalnız API indirir; içe aktarma yazma yetkili bağlantıyla yapılır. Otomatik güncelleme ayarı canlı okunur.
	setStore := settings.NewStore(wconn)
	geoUpd := geoip.NewUpdater(cfg.GeoIPDir, store.NewReader(wconn), func(ctx context.Context) bool {
		v, err := setStore.Load(ctx)
		if err != nil {
			return false
		}
		b, ok := v["geoip.auto_update"].(bool)
		return ok && b
	}, time.Now, geoip.DefaultBaseURL, nil)
	defer geoUpd.Close()
	geoUpd.SetReadyFunc(dictsReady.Load)
	go geoUpd.Run(sigCtx) // sözlükler hazır olana dek kendisi bekler

	alertStore := &alerts.FileStore{Dir: cfg.AlertsDir}
	if err := alerts.CheckWritable(cfg.AlertsDir); err != nil {
		log.Warn("alerts dir not writable: run 'sudo chown 1000:1000 data/alerts' (saving alert settings will fail until fixed)", "dir", cfg.AlertsDir, "err", err)
	}
	reader := store.NewReader(conn)
	ev := alerts.NewEvaluator(reader, func() alerts.Config { return loadAlerts(log, alertStore) }, alertNotifiers, time.Now, log)

	anom := anomaly.NewEngine(reader, store.NewAnomalyStore(wconn), func(ctx context.Context) anomaly.Options {
		o := anomaly.Options{Enabled: true, Sensitivity: "medium"}
		v, err := setStore.Load(ctx)
		if err != nil {
			return o
		}
		if b, ok := v["anomaly.enabled"].(bool); ok {
			o.Enabled = b
		}
		if s, ok := v["anomaly.sensitivity"].(string); ok {
			o.Sensitivity = s
		}
		return o
	}, time.Now, log)
	incidents := &incident.Engine{Store: store.NewIncidentStore(wconn), SetAnomaly: anom.SetStatus, Now: time.Now}
	anom.After = incidents.Update
	feeds := &intel.Service{Cfg: &conffile.File[intel.Config]{Path: filepath.Join(cfg.AlertsDir, "intel.json"), Default: intel.Defaults},
		Dir: filepath.Join(cfg.GeoIPDir, "intel"), Now: time.Now, Log: log}
	go feeds.Run(sigCtx)
	anom.Intel = feeds.Set
	anom.TZ = cfg.ReportTZ
	secList := store.NewSecurityListStore(wconn)
	anom.Rules = secList.List

	dir := &directory.Service{Cfg: &conffile.File[directory.Config]{Path: filepath.Join(cfg.AlertsDir, "directory.json"), Default: directory.Defaults},
		Store: store.NewDirectoryStore(wconn), Local: reader.LocalSources, Names: reader.LogHosts, Now: time.Now, Log: log}
	go dir.Run(sigCtx, ready.Load)
	bans := &ban.Engine{Cfg: &conffile.File[ban.Config]{Path: filepath.Join(cfg.AlertsDir, "bans.json"), Default: ban.Defaults},
		Store: store.NewBanStore(wconn), Src: reader, Watch: secList.List, Extra: dir.Servers, Now: time.Now, Log: log,
		Incidents: func(ctx context.Context) ([]store.Incident, error) {
			return incidents.Store.Since(ctx, time.Now().Add(-7*24*time.Hour))
		}}
	bans.Intel = feeds.Set
	anom.Banned = bans.Banned
	go anom.Run(sigCtx, ready.Load)
	go bans.Run(sigCtx, ready.Load)

	loc, err := time.LoadLocation(cfg.ReportTZ)
	if err != nil {
		return fmt.Errorf("DEVICE_DEFAULT_TZ: %w", err)
	}
	marks := store.NewPolicyMarkStore(wconn)
	post := &posture.Service{Src: reader, Hist: store.NewPostureStore(wconn), Marks: marks.List, Loc: loc, Now: time.Now, Log: log}
	go post.Run(sigCtx, ready.Load)

	reports := &report.Service{Src: reader, Extra: report.Extra{Bans: bans.Store.List, User: dir.User, Host: dir.Host,
		Incidents: incidents.Store.Since, Posture: post, Scanning: func(ctx context.Context) bool { return anom.Status(ctx).Enabled }}, Path: filepath.Join(cfg.AlertsDir, "reports.json"), Loc: loc, Now: time.Now, Log: log,
		Mail: func(ctx context.Context, to []string, subject, text, name string, pdf []byte) error {
			c := loadAlerts(log, alertStore).Email
			if !c.Enabled || c.Host == "" {
				return report.ErrNoEmail
			}
			if len(to) > 0 {
				c.To = to
			}
			return alerts.SendFile(ctx, c, subject, text, name, pdf)
		}}
	ev.Incidents = &alerts.Incidents{List: incidents.Store.Since, Text: reports,
		File: &conffile.File[alerts.Notified]{Path: filepath.Join(cfg.AlertsDir, "notified.json"), Default: func() alerts.Notified { return alerts.Notified{} }}}
	go ev.Run(sigCtx, alertEvery, ready.Load)
	go reports.Run(sigCtx, ready.Load)

	auditLog := &audit.Log{Store: store.NewAuditStore(wconn, conn), Log: log}
	go auditLog.Run(sigCtx)
	handler := api.NewRouter(api.Options{
		Audit: auditLog, TZ: cfg.ReportTZ,
		Store: store.NewReader(conn), Settings: setStore, GeoIP: geoUpd, Auth: a, Users: users, Devices: store.NewDeviceAdmin(wconn),
		Prefs: store.NewPrefStore(wconn), Archives: retention.NewCHArchiver(aconn), Alerts: alertStore, AlertSender: alertSender, AlertFeed: ev.Feed, Anomalies: anom, Incidents: incidents, SecurityList: secList, PolicyMarks: marks, Posture: post, Bans: bans, Directory: dir, Reports: reports, Intel: feeds,
		Agent: &agent.Client{Dir: cfg.AgentDir, Now: time.Now}, Now: time.Now, Log: log,
		QueryTimeout: cfg.QueryTimeout, Ready: ready.Load,
	})
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errc := make(chan error, 1)
	go func() { errc <- srv.ListenAndServe() }()
	log.Info("api dinliyor", "addr", cfg.Addr)

	select {
	case err := <-errc:
		return err
	case <-sigCtx.Done():
	}
	log.Info("kapanış başladı")
	shCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	if err := srv.Shutdown(shCtx); err != nil {
		log.Error("kapanış tamamlanamadı", "err", err)
	}
	if err := auditLog.Flush(context.Background()); err != nil {
		log.Error("son işlem kayıtları yazılamadı", "err", err)
	}
	log.Info("api durdu")
	return nil
}

// serverSettings yalnızca API bağlantısına uygulanan sunucu tarafı sınırlardır
// (collector etkilenmez): paylaşılan ClickHouse'u kontrolsüz bir sorgudan korur,
// istemci iptali kaybolsa bile sorgu sunucuda da biter ve bağlantı salt okunurdur.
func serverSettings(queryTimeout time.Duration) clickhouse.Settings {
	return clickhouse.Settings{
		"max_execution_time":                 int(queryTimeout/time.Second) + 2,
		"max_memory_usage":                   1 << 30,
		"max_bytes_before_external_group_by": 512 << 20,
		"readonly":                           2, // ayar değişikliğine izin verir, DDL/INSERT'ü engeller
	}
}

// writerSettings ayar yazıcı bağlantısının sınırlarıdır: readonly yok, kısa ve küçük.
func writerSettings() clickhouse.Settings {
	return clickhouse.Settings{
		"max_execution_time": 5,
		"max_memory_usage":   64 << 20,
	}
}

// archiveSettings arşiv geri yükleme bağlantısının sunucu ayarlarıdır: süre sınırı
// API'nin restore zaman aşımıyla (10 dk) uyumludur.
func archiveSettings() clickhouse.Settings {
	return clickhouse.Settings{"max_execution_time": 660}
}

// connect ClickHouse hazır olana dek 60 sn'ye kadar 2 sn aralıkla dener.
func connect(ctx context.Context, log *slog.Logger, o store.Options) (driver.Conn, error) {
	deadline := time.Now().Add(connectTimeout)
	for {
		conn, err := store.Open(ctx, o)
		if err == nil {
			return conn, nil
		}
		log.Warn("clickhouse'a bağlanılamadı", "err", err)
		if time.Now().After(deadline) || ctx.Err() != nil {
			return nil, fmt.Errorf("clickhouse hazır değil: %w", err)
		}
		select {
		case <-ctx.Done():
		case <-time.After(connectInterval):
		}
	}
}

// bootstrapUsers kullanıcı tablosu boşsa .env'deki yöneticiyi oluşturur ve kullanıcı önbelleğini doldurur.
func bootstrapUsers(ctx context.Context, log *slog.Logger, a *auth.Auth, user, hash string) error {
	created, err := a.EnsureBootstrap(ctx, user, hash)
	if err != nil {
		return fmt.Errorf("ilk yönetici: %w", err)
	}
	if created {
		log.Info("ilk yönetici oluşturuldu", "user", auth.NormalizeName(user))
	}
	if err := a.RefreshUsers(ctx); err != nil {
		return fmt.Errorf("kullanıcılar yüklenemedi: %w", err)
	}
	if err := a.Restore(ctx); err != nil {
		return fmt.Errorf("oturumlar yüklenemedi: %w", err)
	}
	return nil
}

// geoRetryEvery GeoIP sözlük kurulumunun yeniden deneme aralığıdır.
const geoRetryEvery = 60 * time.Second

// ensureGeoLoop API hazır olunca (1 sn yoklamayla) ensure'u hemen dener, hata sonrası interval bekleyip başarana dek yeniden dener;
// hatalar yalnız uyarı olarak loglanır.
func ensureGeoLoop(ctx context.Context, log *slog.Logger, ready func() bool, interval time.Duration, ensure func(context.Context) error) {
	for {
		wait := geoReadyPoll // hazır değilken sık yokla, ilk deneme gecikmesin
		if ready() {
			err := ensure(ctx)
			if err == nil {
				log.Info("geoip sözlükleri hazır")
				return
			}
			log.Warn("geoip sözlükleri kurulamadı, yeniden denenecek", "err", err, "retry", interval.String())
			wait = interval
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// geoReadyPoll API hazır olana dek ensureGeoLoop'un yoklama aralığıdır.
const geoReadyPoll = time.Second

// waitMigrations bekleyen migration kalmayana dek 2 sn aralıkla kontrol eder,
// ardından onReady'yi (ilk yönetici + kullanıcı önbelleği) çalıştırır ve başarılıysa
// ready'yi açar; beklerken en fazla 30 sn'de bir loglar.
func waitMigrations(ctx context.Context, log *slog.Logger, conn driver.Conn, onReady func(context.Context) error, ready *atomic.Bool) {
	var lastLog time.Time
	for {
		pending, err := store.PendingMigrations(ctx, conn, migrations.FS)
		if err == nil && len(pending) == 0 {
			err = onReady(ctx)
		}
		if err == nil && len(pending) == 0 {
			ready.Store(true)
			log.Info("şema hazır, api hizmete açıldı")
			return
		}
		if time.Since(lastLog) >= retryLogEvery {
			if err != nil {
				log.Warn("hazırlık tamamlanamadı (migration durumu veya kullanıcılar)", "err", err)
			} else {
				log.Info("collector'ın migration'ları uygulaması bekleniyor", "pending", len(pending))
			}
			lastLog = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(connectInterval):
		}
	}
}

// resetPasswordCLI kullanıcının parolasını sıfırlar ve yeni parolayı yazar.
func resetPasswordCLI(username string, out io.Writer) error {
	cfg, err := config.LoadAPI()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	conn, err := connect(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), store.Options{
		Addr: cfg.ClickHouseAddr, Database: cfg.ClickHouseDB, User: cfg.ClickHouseUser, Password: cfg.ClickHousePassword,
		Settings: writerSettings(),
	})
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := resetPassword(ctx, store.NewUserStore(conn), username, time.Now, out); err != nil {
		return err
	}
	return auditCLI(ctx, conn, "user.reset_password", username)
}

// resetTOTPCLI kullanıcının 2FA'sını temizler (sırrı, etkinliği ve kurtarma kodlarını).
func resetTOTPCLI(username string, out io.Writer) error {
	cfg, err := config.LoadAPI()
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(context.Background(), connectTimeout)
	defer cancel()
	conn, err := connect(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), store.Options{
		Addr: cfg.ClickHouseAddr, Database: cfg.ClickHouseDB, User: cfg.ClickHouseUser, Password: cfg.ClickHousePassword,
		Settings: writerSettings(),
	})
	if err != nil {
		return err
	}
	defer conn.Close()
	if err := resetTOTP(ctx, store.NewUserStore(conn), username, time.Now, out); err != nil {
		return err
	}
	return auditCLI(ctx, conn, "user.reset_totp", username)
}

// auditCLI sunucu konsolundan yapılan işlemi kaydeder (kişi ve adres boş). İşlem bitmiştir; kayıt hatası yalnız bildirilir.
func auditCLI(ctx context.Context, conn driver.Conn, action, username string) error {
	err := store.NewAuditStore(conn, conn).Put(ctx, store.AuditEntry{At: time.Now().UTC(), ID: audit.NewID(), Action: action, Target: auth.NormalizeName(username), Result: audit.OK})
	if err != nil {
		fmt.Fprintln(os.Stderr, "uyarı: işlem kaydı yazılamadı:", err)
	}
	return nil
}

// resetTOTP 2FA alanlarını temizler ve password_changed_at'i şimdiye alır (açık oturumlar düşer).
func resetTOTP(ctx context.Context, us auth.UserStore, username string, now func() time.Time, out io.Writer) error {
	name := auth.NormalizeName(username)
	list, err := us.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range list {
		if u.Username != name {
			continue
		}
		u.TOTPSecret, u.TOTPEnabled, u.TOTPRecovery = "", false, nil
		u.PasswordChangedAt = now()
		if err := us.PutUser(ctx, u); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "2FA sıfırlandı: %s\n", name)
		return err
	}
	return fmt.Errorf("kullanıcı bulunamadı: %s", name)
}

// resetPassword yeni parola üretir, password_changed_at'i şimdiye alır (açık oturumlar düşer).
func resetPassword(ctx context.Context, us auth.UserStore, username string, now func() time.Time, out io.Writer) error {
	name := auth.NormalizeName(username)
	list, err := us.ListUsers(ctx)
	if err != nil {
		return err
	}
	for _, u := range list {
		if u.Username != name {
			continue
		}
		pw := auth.GeneratePassword()
		if u.PasswordHash, err = auth.HashPassword(pw); err != nil {
			return err
		}
		u.PasswordChangedAt = now()
		if err := us.PutUser(ctx, u); err != nil {
			return err
		}
		_, err = fmt.Fprintf(out, "yeni parola: %s\n", pw)
		return err
	}
	return fmt.Errorf("kullanıcı bulunamadı: %s", name)
}

// hashPassword stdin'den bir satır parola okur, bcrypt hash'ini yazar.
func hashPassword(in io.Reader, out io.Writer) error {
	line, err := bufio.NewReader(in).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	pw := strings.TrimRight(line, "\r\n")
	if pw == "" {
		return errors.New("parola boş olamaz")
	}
	h, err := auth.HashPassword(pw)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(out, h)
	return err
}

// healthcheck url'e GET atar; 200 ise 0 döner. (distroless'ta shell/wget yok.)
func healthcheck(url string) int {
	c := &http.Client{Timeout: 2 * time.Second}
	resp, err := c.Get(url)
	if err != nil {
		fmt.Fprintln(os.Stderr, "healthcheck:", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintln(os.Stderr, "healthcheck: durum", resp.StatusCode)
		return 1
	}
	return 0
}

// alertEvery uyarı değerlendirici tik aralığıdır.
const alertEvery = 60 * time.Second

const telegramBaseURL = "https://api.telegram.org"

// loadAlerts yapılandırmayı okur; bozuk dosyada uyarı loglar ve varsayılanlara döner.
func loadAlerts(log *slog.Logger, s *alerts.FileStore) alerts.Config {
	c, err := s.Load()
	if err != nil {
		log.Warn("uyarı ayarı okunamadı, varsayılanlar kullanılıyor", "err", err)
	}
	return c
}

// alertNotifiers etkin ve yapılandırılmış kanallardan bildirici listesi kurar.
func alertNotifiers(c alerts.Config) []alerts.Notifier {
	var out []alerts.Notifier
	if t := c.Telegram; t.Enabled && t.BotToken != "" && t.ChatID != "" {
		out = append(out, alerts.NewTelegram(telegramBaseURL, t.BotToken, t.ChatID, nil))
	}
	if e := c.Email; e.Enabled && e.Host != "" {
		out = append(out, alerts.NewEmail(e))
	}
	return out
}

// alertSender test mesajı için tek kanalın bildiricisini kurar (etkin olması gerekmez).
func alertSender(c alerts.Config, channel string) (alerts.Notifier, error) {
	switch channel {
	case "telegram":
		if c.Telegram.BotToken == "" || c.Telegram.ChatID == "" {
			return nil, errors.New("telegram is not configured")
		}
		return alerts.NewTelegram(telegramBaseURL, c.Telegram.BotToken, c.Telegram.ChatID, nil), nil
	case "email":
		if c.Email.Host == "" {
			return nil, errors.New("email is not configured")
		}
		return alerts.NewEmail(c.Email), nil
	}
	return nil, errors.New("unknown channel")
}
