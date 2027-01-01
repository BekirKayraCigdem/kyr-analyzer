package settings

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/ClickHouse/clickhouse-go/v2/lib/driver"
)

// ApplyInterval collector'ın ayarları okuma aralığıdır.
const ApplyInterval = 10 * time.Second

const (
	hookTimeout  = 2 * time.Minute
	errLogEvery  = time.Minute
	diskCapRatio = 0.70
	gb           = 1_000_000_000
)

// HourTables retention.hour_days'in uygulandığı saatlik özet tablolarıdır
// (sabit liste; system.tables'tan okunmaz).
var HourTables = []string{"events_1h", "apps_1h", "countries_1h", "threats_1h", "ips_1h", "web_1h", "threat_users_1h", "logins_1h"}

// DayTables retention.hour_days'in uygulandığı günlük özet tablolarıdır; zaman
// kolonu day (Date) olduğundan TTL ifadesi day + INTERVAL N DAY olur.
var DayTables = []string{"ips_1d", "policies_1d", "config_changes", "exposed_1d", "uploads_1d", "outside_1d"}

// Hook bir ayar anahtarının uygulama kancasıdır. Apply idempotent olmalıdır.
// Local kancalar süreç içi durumu (ör. pipeline seçenekleri) değiştirir:
// _applied eşit olsa bile her süreçte en az bir kez çalışırlar.
type Hook struct {
	Key   string
	Local bool
	Apply func(ctx context.Context, v any) error
}

// Source Applier'ın ayar deposudur (*Store).
type Source interface {
	Load(ctx context.Context) (Values, error)
	Applied(ctx context.Context) (map[string]string, error)
	MarkApplied(ctx context.Context, key, value string) error
	Put(ctx context.Context, changes map[string]any) error
}

// Applier ayarları periyodik okur; istenen değeri uygulanandan farklı olan her
// anahtar için kancayı çalıştırır ve başarıda _applied.<anahtar> yazar.
// Kanca hatası loglanır, _applied yazılmaz ve sonraki turda yeniden denenir.
type Applier struct {
	src     Source
	hooks   []Hook
	usage   DiskUsageFunc
	log     *slog.Logger
	local   map[string]string    // bu süreçte uygulanan değerler (yalnız Run goroutine'i)
	lastErr time.Time            // son Load hatası logu
	hookErr map[string]time.Time // anahtar başına son kanca hatası logu
}

// DiskUsageFunc kyr'in kullandığı baytı (aktif parçalar + spool; janitor ile
// aynı ölçü) ve boş disk baytını döner.
type DiskUsageFunc func(ctx context.Context) (used, free uint64, err error)

// DefaultDiskCapGB ilk açılış disk sınırıdır: mevcut kullanım + boş diskin
// %70'i, GB'a aşağı yuvarlanır, en az 1. Mevcut veri dahil edildiği için
// yükseltilen kurulumda ilk janitor turu veri silmez.
func DefaultDiskCapGB(used, free uint64) int64 {
	b := float64(used) + float64(free)*diskCapRatio
	return max(int64(b/gb), 1)
}

// NewApplier bir Applier oluşturur. usage nil değilse ve retention.disk_cap_gb
// 0 (hesaplanmadı) ise DefaultDiskCapGB yazılır.
func NewApplier(src Source, hooks []Hook, usage DiskUsageFunc, log *slog.Logger) *Applier {
	if log == nil {
		log = slog.Default()
	}
	return &Applier{src: src, hooks: hooks, usage: usage, log: log,
		local: map[string]string{}, hookErr: map[string]time.Time{}}
}

// Run ctx iptal edilene dek hemen ve her ApplyInterval'de bir Tick çalıştırır.
func (a *Applier) Run(ctx context.Context) {
	t := time.NewTicker(ApplyInterval)
	defer t.Stop()
	for {
		if err := a.Tick(ctx); err != nil && ctx.Err() == nil && time.Since(a.lastErr) >= errLogEvery {
			a.log.Warn("ayarlar okunamadı, sonraki turda yeniden denenecek", "err", err)
			a.lastErr = time.Now()
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Tick bir uygulama turudur. Yalnız ayar okuma hatalarını döner; kanca
// hataları loglanır ve turu durdurmaz.
func (a *Applier) Tick(ctx context.Context) error {
	vals, err := a.src.Load(ctx)
	if err != nil {
		return err
	}
	if a.usage != nil {
		if c, _ := vals["retention.disk_cap_gb"].(int64); c == 0 {
			a.initDiskCap(ctx)
		}
	}
	applied, err := a.src.Applied(ctx)
	if err != nil {
		return err
	}
	for _, h := range a.hooks {
		v, ok := vals[h.Key]
		if !ok {
			continue
		}
		want := canonical(v)
		dbDone := applied[h.Key] == want
		if dbDone && (!h.Local || a.local[h.Key] == want) {
			continue
		}
		if err := runHook(ctx, h, v); err != nil {
			if time.Since(a.hookErr[h.Key]) >= errLogEvery {
				a.log.Error("ayar uygulanamadı, sonraki turda yeniden denenecek", "key", h.Key, "value", want, "err", err)
				a.hookErr[h.Key] = time.Now()
			}
			continue
		}
		delete(a.hookErr, h.Key)
		a.local[h.Key] = want
		if !dbDone {
			if err := a.src.MarkApplied(ctx, h.Key, want); err != nil {
				a.log.Warn("uygulanan değer yazılamadı", "key", h.Key, "err", err)
				continue
			}
			a.log.Info("ayar uygulandı", "key", h.Key, "value", want)
		}
	}
	return nil
}

func (a *Applier) initDiskCap(ctx context.Context) {
	used, free, err := a.usage(ctx)
	if err != nil {
		a.log.Warn("disk kullanımı okunamadı, disk sınırı sonraki turda hesaplanacak", "err", err)
		return
	}
	capGB := DefaultDiskCapGB(used, free)
	// Kullanıcı arada bir sınır yazdıysa üzerine yazma (pencereyi daraltır).
	if v, err := a.src.Load(ctx); err != nil {
		a.log.Warn("disk sınırı yazılmadan önce ayarlar okunamadı", "err", err)
		return
	} else if c, _ := v["retention.disk_cap_gb"].(int64); c != 0 {
		return
	}
	if err := a.src.Put(ctx, map[string]any{"retention.disk_cap_gb": capGB}); err != nil {
		a.log.Warn("disk sınırı yazılamadı", "err", err)
		return
	}
	a.log.Info("disk sınırı ilk kez hesaplandı (mevcut kullanım + boş diskin %70'i)", "gb", capGB, "used", used, "free", free)
}

// runHook kancayı zaman aşımıyla çalıştırır; panik hataya çevrilir.
func runHook(ctx context.Context, h Hook, v any) (err error) {
	defer func() {
		if r := recover(); r != nil {
			err = fmt.Errorf("kanca paniği: %v", r)
		}
	}()
	hctx, cancel := context.WithTimeout(ctx, hookTimeout)
	defer cancel()
	return h.Apply(hctx, v)
}

// canonical değeri _applied karşılaştırması için JSON metnine çevirir.
func canonical(v any) string {
	b, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(b)
}

// DiskFreeFunc ClickHouse varsayılan diskinin boş baytını okur.
func DiskFreeFunc(conn driver.Conn) func(ctx context.Context) (uint64, error) {
	return func(ctx context.Context) (uint64, error) {
		var free uint64
		err := conn.QueryRow(ctx, "SELECT free_space FROM system.disks WHERE name = 'default'").Scan(&free)
		return free, err
	}
}

func asDays(v any, minDays int64) (int64, error) {
	n, ok := v.(int64)
	if !ok || n < minDays {
		return 0, fmt.Errorf("geçersiz gün değeri: %v", v)
	}
	return n, nil
}

// DDLHooks ClickHouse şemasını değiştiren kancalardır (yalnız collector çalıştırır).
func DDLHooks(conn driver.Conn) []Hook {
	return []Hook{
		// Local: tablo TTL'i her süreçte yalnız RECOMPRESS olarak (yeniden) kurulur.
		// raw_days'i janitor uygular (silmeden önce arşivler); TTL DELETE arşivsiz silerdi.
		{Key: "retention.raw_days", Local: true, Apply: func(ctx context.Context, v any) error {
			if _, err := asDays(v, 0); err != nil {
				return err
			}
			return conn.Exec(ctx, "ALTER TABLE logs MODIFY TTL "+logsTTL()+" SETTINGS materialize_ttl_after_modify = 0")
		}},
		{Key: "retention.minute_days", Apply: func(ctx context.Context, v any) error {
			n, err := asDays(v, 1)
			if err != nil {
				return err
			}
			return conn.Exec(ctx, fmt.Sprintf("ALTER TABLE events_1m MODIFY TTL minute + INTERVAL %d DAY", n))
		}},
		// Local: _applied eşit olsa da süreç başına bir kez çalışır. Böylece
		// yükseltmeyle gelen (migration varsayılanı 730 günlük) yeni özet
		// tablolar da özelleştirilmiş değeri alır. Yalnız TTL'i farklı olan
		// tablolar değiştirilir (gereksiz MODIFY TTL mutasyonu yok).
		{Key: "retention.hour_days", Local: true, Apply: func(ctx context.Context, v any) error {
			n, err := asDays(v, 1)
			if err != nil {
				return err
			}
			cur, err := tableTTLDays(ctx, conn)
			if err != nil {
				return err
			}
			var errs []error
			alter := func(tb, col string) {
				if d, ok := cur[tb]; ok && d == col+":"+strconv.FormatInt(n, 10) {
					return
				}
				if err := conn.Exec(ctx, fmt.Sprintf("ALTER TABLE %s MODIFY TTL %s + INTERVAL %d DAY", tb, col, n)); err != nil {
					errs = append(errs, fmt.Errorf("%s: %w", tb, err))
				}
			}
			for _, tb := range HourTables {
				alter(tb, "hour")
			}
			for _, tb := range DayTables {
				alter(tb, "day")
			}
			return errors.Join(errs...)
		}},
		// Local: migration 0015 (ve gelecek migration'lar) kolon codec'lerini varsayılana sıfırlar;
		// _applied eşit olsa da süreç başına bir kez çalışır. applyCodec idempotenttir (zaten eşleşen
		// kolonlara dokunmaz), maliyeti süreç başlangıcında bir system.columns sorgusudur.
		{Key: "compression.level", Local: true, Apply: func(ctx context.Context, v any) error {
			level, ok := v.(string)
			if !ok || !zstdLevel.MatchString(level) {
				return fmt.Errorf("geçersiz sıkıştırma seviyesi: %v", v)
			}
			return applyCodec(ctx, conn, level)
		}},
	}
}

var ttlDays = regexp.MustCompile(`TTL (\w+) \+ toIntervalDay\((\d+)\)`)

// tableTTLDays veritabanındaki tabloların "kolon:gün" biçiminde tablo düzeyi
// TTL'ini döner (TTL'i olmayan veya biçimi farklı tablolar haritada yoktur).
func tableTTLDays(ctx context.Context, conn driver.Conn) (map[string]string, error) {
	rows, err := conn.Query(ctx, "SELECT name, engine_full FROM system.tables WHERE database = currentDatabase()")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var name, engine string
		if err := rows.Scan(&name, &engine); err != nil {
			return nil, err
		}
		if m := ttlDays.FindStringSubmatch(engine); m != nil {
			out[name] = m[1] + ":" + m[2]
		}
	}
	return out, rows.Err()
}

var zstdLevel = regexp.MustCompile(`^([1-9]|1[0-9]|2[0-2])$`) // ZSTD 1..22

// logsTTL logs tablo TTL ifadesidir: yalnız soğuk veri (coldDays günden eski) ZSTD(19)
// ile yeniden sıkıştırılır. DELETE maddesi bilinçli olarak yoktur: tablo TTL'i
// partition'ı arşivlemeden silerdi; retention.raw_days'i janitor uygular (önce
// arşivler, sonra düşürür). Eski sürümlerden kalan DELETE maddesi de bununla kalkar.
func logsTTL() string {
	return fmt.Sprintf("toDateTime(ts) + INTERVAL %d DAY RECOMPRESS CODEC(ZSTD(%d))", coldRecompressDays, coldRecompressLevel)
}

const (
	coldRecompressDays  = 2
	coldRecompressLevel = 19
	// textZstdMin metin kolonlarının (migration 0015: ZSTD(6)) en düşük ZSTD seviyesidir.
	textZstdMin = 6
)

// textCols uzun metin kolonlarıdır: compression.level ne olursa olsun ZSTD seviyesi en az textZstdMin.
var textCols = map[string]bool{"raw": true, "msg": true, "url": true, "extra": true}

// columnLevel kolon için uygulanacak ZSTD seviyesini döner.
func columnLevel(col, level string) string {
	if textCols[col] {
		if n, err := strconv.Atoi(level); err == nil && n < textZstdMin {
			return strconv.Itoa(textZstdMin)
		}
	}
	return level
}

// applyCodec logs'un ZSTD kullanan kolonlarında yalnız ZSTD seviyesini değiştirir;
// codec ön ekleri (ör. Delta) korunur, metin kolonları en az ZSTD(6) kalır; tablo TTL'ine dokunmaz. Zaten istenen seviyedeki ve ZSTD
// kullanmayan kolonlar atlanır. Tüm değişiklikler tek ALTER ile gider.
func applyCodec(ctx context.Context, conn driver.Conn, level string) error {
	rows, err := conn.Query(ctx, "SELECT name, compression_codec FROM system.columns WHERE database = currentDatabase() AND table = 'logs' ORDER BY position")
	if err != nil {
		return err
	}
	var clauses []string
	for rows.Next() {
		var name, codec string
		if err := rows.Scan(&name, &codec); err != nil {
			_ = rows.Close()
			return err
		}
		next, ok := replaceZstdLevel(codec, columnLevel(name, level))
		if !ok || "CODEC("+next+")" == codec {
			continue
		}
		clauses = append(clauses, fmt.Sprintf("MODIFY COLUMN `%s` CODEC(%s)", strings.ReplaceAll(name, "`", "``"), next))
	}
	err = rows.Err()
	_ = rows.Close()
	if err != nil || len(clauses) == 0 {
		return err
	}
	return conn.Exec(ctx, "ALTER TABLE logs "+strings.Join(clauses, ", "))
}

var zstdTok = regexp.MustCompile(`^ZSTD(\(\d+\))?$`)

// replaceZstdLevel "CODEC(DoubleDelta, ZSTD(3))" gibi bir codec metninde ZSTD
// seviyesini değiştirir ve parantez içini döner. ZSTD yoksa ok=false.
func replaceZstdLevel(codec, level string) (string, bool) {
	inner, ok := strings.CutPrefix(codec, "CODEC(")
	if !ok || !strings.HasSuffix(inner, ")") {
		return "", false
	}
	parts := strings.Split(strings.TrimSuffix(inner, ")"), ",")
	found := false
	for i, p := range parts {
		p = strings.TrimSpace(p)
		if zstdTok.MatchString(p) {
			p, found = "ZSTD("+level+")", true
		}
		parts[i] = p
	}
	if !found {
		return "", false
	}
	return strings.Join(parts, ", "), true
}
