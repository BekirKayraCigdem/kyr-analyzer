package geoip

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

// Set DB-IP veri kümesidir.
type Set string

const (
	SetCountry Set = "country"
	SetASN     Set = "asn"
	SetCity    Set = "city"
)

var allSets = []Set{SetCountry, SetASN, SetCity}

// DefaultBaseURL DB-IP Lite indirme kökü.
const DefaultBaseURL = "https://download.db-ip.com/free/"

const (
	maxFileSize     = 300 << 20
	defaultInterval = 6 * time.Hour
	stateFile       = "state.json"
	cityClosePeriod = time.Minute // eski MMDB, sürmekte olan aramalar bitsin diye gecikmeli kapatılır
)

var (
	// ErrBusy bir güncelleme veya yükleme zaten sürüyor.
	ErrBusy = errors.New("güncelleme zaten sürüyor")
	// ErrNotReady GeoIP sözlükleri henüz kurulmadı; içe aktarma verisi kaybolmasın diye reddedilir.
	ErrNotReady = errors.New("IP veritabanı hazır değil")
	// ErrBadName yüklenen dosya adı tanınmadı.
	ErrBadName  = errors.New("dosya adı tanınmadı")
	errNotFound = errors.New("bulunamadı")
)

// ValidationError dosyanın içeriği geçersizdir; mevcut veri korunmuştur.
type ValidationError struct{ Err error }

func (e *ValidationError) Error() string {
	if e.Err == nil {
		return "geçersiz dosya"
	}
	return e.Err.Error()
}
func (e *ValidationError) Unwrap() error { return e.Err }

func invalid(format string, a ...any) error { return &ValidationError{fmt.Errorf(format, a...)} }

var nameRe = regexp.MustCompile(`^dbip-(country|asn|city)-lite-(\d{4}-\d{2})\.(csv|csv\.gz|mmdb|mmdb\.gz)$`)

// Importer içe aktarma arayüzüdür; *store.Reader uygular.
type Importer interface {
	ImportCountry(ctx context.Context, rows func(emit func(CountryRow) error) error) (int, error)
	ImportASN(ctx context.Context, rows func(emit func(ASNRow) error) error) (int, error)
}

// SetStatus bir veri kümesinin yüklü durumudur.
type SetStatus struct {
	Version  string     `json:"version"`
	LoadedAt *time.Time `json:"loaded_at"`
	Rows     int        `json:"rows"`
	Size     int64      `json:"size"`
}

// Status güncelleyicinin dış görünümüdür.
type Status struct {
	Sets       map[Set]SetStatus `json:"sets"`
	LastCheck  *time.Time        `json:"last_check"`
	LastError  string            `json:"last_error"`
	Running    bool              `json:"running"`
	AutoUpdate bool              `json:"auto_update"`
}

// Updater DB-IP Lite verisini indirir, doğrular, içe aktarır ve durumunu tutar.
type Updater struct {
	// Interval Run'ın yoklama aralığıdır (varsayılan 6 saat).
	Interval time.Duration

	dir     string
	imp     Importer
	auto    func(context.Context) bool
	now     func() time.Time
	baseURL string
	client  *http.Client

	ready func() bool // nil: her zaman hazır

	runMu   sync.Mutex // tek uçuş: TryLock ile alınır
	running atomic.Bool
	mu      sync.Mutex // aşağıdaki alanlar
	sets    map[Set]SetStatus
	last    *time.Time
	err     string
	city    *CityDB
}

// NewUpdater dir altındaki durumu (state.json, city.mmdb) yükleyerek güncelleyici kurar.
func NewUpdater(dir string, imp Importer, auto func(context.Context) bool, now func() time.Time, baseURL string, client *http.Client) *Updater {
	if now == nil {
		now = time.Now
	}
	if baseURL == "" {
		baseURL = DefaultBaseURL
	}
	if !strings.HasSuffix(baseURL, "/") {
		baseURL += "/"
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Minute}
	}
	u := &Updater{Interval: defaultInterval, dir: dir, imp: imp, auto: auto, now: now, baseURL: baseURL, client: client,
		sets: map[Set]SetStatus{}}
	// Önceki çalışmadan kalan yarım indirme/açma dosyalarını süpür (kesilen güncellemeler GB'larca yetim bırakabilir).
	if err := os.RemoveAll(filepath.Join(dir, "tmp")); err != nil {
		slog.Warn("geoip tmp dizini temizlenemedi", "err", err)
	}
	_ = os.MkdirAll(filepath.Join(dir, "tmp"), 0o755)
	if b, err := os.ReadFile(filepath.Join(dir, stateFile)); err == nil {
		var st struct {
			Sets map[Set]SetStatus `json:"sets"`
		}
		if json.Unmarshal(b, &st) == nil && st.Sets != nil {
			u.sets = st.Sets
		}
	}
	if c, err := OpenCity(filepath.Join(dir, "city.mmdb")); err == nil {
		u.city = c
	} else if !errors.Is(err, os.ErrNotExist) {
		slog.Warn("geoip city.mmdb açılamadı", "err", err)
	}
	if u.city == nil {
		delete(u.sets, SetCity)
	}
	return u
}

// SetReadyFunc içe aktarmanın önkoşulunu (GeoIP sözlüklerinin kurulmuş olması) bağlar.
// Hazır değilken otomatik çalışma bekler; elle başlatma ve yükleme ErrNotReady döner.
// Başlatmadan (Run'dan) önce çağrılmalıdır.
func (u *Updater) SetReadyFunc(f func() bool) { u.ready = f }

func (u *Updater) isReady() bool { return u.ready == nil || u.ready() }

// readyPoll Run'ın sözlük hazır olmasını yoklama aralığıdır; testlerde düşürülebilir.
var readyPoll = time.Second

// Close açık şehir veritabanını kapatır.
func (u *Updater) Close() {
	u.mu.Lock()
	defer u.mu.Unlock()
	if u.city != nil {
		_ = u.city.Close()
		u.city = nil
	}
}

func (u *Updater) autoOn() bool {
	if u.auto == nil {
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	return u.auto(ctx)
}

// Status anlık durumu döner.
func (u *Updater) Status() Status {
	auto := u.autoOn()
	running := u.running.Load()
	u.mu.Lock()
	defer u.mu.Unlock()
	st := Status{Sets: map[Set]SetStatus{}, LastError: u.err, Running: running, AutoUpdate: auto}
	for _, s := range allSets {
		st.Sets[s] = u.sets[s]
	}
	if u.last != nil {
		t := *u.last
		st.LastCheck = &t
	}
	return st
}

// City yüklü şehir veritabanını döner; yoksa nil. Dönen değer Updater tarafından yönetilir, kapatılmamalıdır.
func (u *Updater) City() *CityDB {
	u.mu.Lock()
	defer u.mu.Unlock()
	return u.city
}

// Run açılışta veri eksikse, sonra Interval aralığıyla sürüm bu aydan eskiyse (ve otomatik güncelleme açıksa) günceller.
func (u *Updater) Run(ctx context.Context) {
	// Sözlükler kurulmadan içe aktarma denenmesin (ReloadDictionary "bulunamadı" verir, veri geri alınır).
	for !u.isReady() {
		select {
		case <-ctx.Done():
			return
		case <-time.After(readyPoll):
		}
	}
	for {
		u.tick(ctx)
		select {
		case <-ctx.Done():
			return
		case <-time.After(u.Interval):
		}
	}
}

func (u *Updater) tick(ctx context.Context) {
	if ctx.Err() != nil || !u.autoOn() || !u.stale() {
		return
	}
	if err := u.update(ctx, false); err != nil && !errors.Is(err, ErrBusy) {
		slog.Warn("geoip otomatik güncelleme başarısız", "err", err)
	}
}

func (u *Updater) stale() bool {
	cur := monthOf(u.now())
	u.mu.Lock()
	defer u.mu.Unlock()
	for _, s := range allSets {
		if v := u.sets[s].Version; v == "" || v < cur {
			return true
		}
	}
	return false
}

func monthOf(t time.Time) string { return t.UTC().Format("2006-01") }

func prevMonth(t time.Time) string {
	t = t.UTC()
	return time.Date(t.Year(), t.Month()-1, 1, 0, 0, 0, 0, time.UTC).Format("2006-01")
}

// UpdateNow tüm kümeleri (indirilebilen en yeni sürümle) hemen günceller. Çalışırken ErrBusy döner.
func (u *Updater) UpdateNow(ctx context.Context) error { return u.update(ctx, true) }

// Start güncellemeyi arka planda başlatır; çalışan varsa hemen ErrBusy döner. İş, ctx'in
// iptalinden bağımsızdır ve 30 dakika ile sınırlıdır.
func (u *Updater) Start(ctx context.Context) error {
	if !u.isReady() {
		return ErrNotReady
	}
	if !u.runMu.TryLock() {
		return ErrBusy
	}
	u.running.Store(true)
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), 30*time.Minute)
	go func() {
		defer cancel()
		defer func() { u.running.Store(false); u.runMu.Unlock() }()
		if err := u.updateLocked(bg, true); err != nil {
			slog.Warn("geoip güncellemesi başarısız", "err", err)
		}
	}()
	return nil
}

func (u *Updater) update(ctx context.Context, force bool) error {
	if !u.isReady() {
		return ErrNotReady
	}
	if !u.runMu.TryLock() {
		return ErrBusy
	}
	u.running.Store(true)
	defer func() { u.running.Store(false); u.runMu.Unlock() }()
	return u.updateLocked(ctx, force)
}

func (u *Updater) updateLocked(ctx context.Context, force bool) error {
	var errs []error
	for _, s := range allSets {
		if err := u.fetchSet(ctx, s, force); err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s, err))
		}
	}
	err := errors.Join(errs...)
	now := u.now()
	u.mu.Lock()
	u.last = &now
	u.err = ""
	if err != nil {
		u.err = err.Error()
	}
	u.mu.Unlock()
	return err
}

func (u *Updater) tmpDir() (string, error) {
	d := filepath.Join(u.dir, "tmp")
	return d, os.MkdirAll(d, 0o755)
}

func (u *Updater) fetchSet(ctx context.Context, s Set, force bool) error {
	u.mu.Lock()
	cur := u.sets[s].Version
	u.mu.Unlock()
	ext := "csv.gz"
	if s == SetCity {
		ext = "mmdb.gz"
	}
	tmpd, err := u.tmpDir()
	if err != nil {
		return err
	}
	var lastErr error
	for _, ver := range []string{monthOf(u.now()), prevMonth(u.now())} {
		if !force && ver == cur {
			return nil // zaten güncel
		}
		f, err := os.CreateTemp(tmpd, string(s)+"-*")
		if err != nil {
			return err
		}
		path := f.Name()
		err = u.download(ctx, fmt.Sprintf("%sdbip-%s-lite-%s.%s", u.baseURL, s, ver, ext), f)
		_ = f.Close()
		if err == nil {
			err = u.install(ctx, s, ver, ext, path)
		}
		_ = os.Remove(path)
		if errors.Is(err, errNotFound) {
			lastErr = err
			continue
		}
		return err
	}
	return fmt.Errorf("sunucuda dosya bulunamadı: %w", lastErr)
}

func (u *Updater) download(ctx context.Context, url string, w io.Writer) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "kyr-analyzer")
	resp, err := u.client.Do(req)
	if err != nil {
		return fmt.Errorf("indirilemedi: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return errNotFound
	}
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("indirilemedi: HTTP %d", resp.StatusCode)
	}
	n, err := io.Copy(w, io.LimitReader(resp.Body, maxFileSize+1))
	if err != nil {
		return fmt.Errorf("indirme kesildi: %w", err)
	}
	if n > maxFileSize {
		return errors.New("dosya 300 MiB sınırını aşıyor")
	}
	return nil
}

// Upload elle yüklenen dosyayı doğrular ve uygular. Geçersiz adda ErrBadName,
// geçersiz içerikte *ValidationError, çalışan güncelleme varken ErrBusy döner.
func (u *Updater) Upload(ctx context.Context, name string, r io.Reader) error {
	m := nameRe.FindStringSubmatch(name)
	if m == nil {
		return ErrBadName
	}
	s, ver, ext := Set(m[1]), m[2], m[3]
	if (s == SetCity) != strings.HasPrefix(ext, "mmdb") {
		return fmt.Errorf("%w: %s kümesi için .%s kabul edilmez", ErrBadName, s, ext)
	}
	if s != SetCity && !u.isReady() {
		return ErrNotReady
	}
	if !u.runMu.TryLock() {
		return ErrBusy
	}
	u.running.Store(true)
	defer func() { u.running.Store(false); u.runMu.Unlock() }()

	tmpd, err := u.tmpDir()
	if err != nil {
		return err
	}
	f, err := os.CreateTemp(tmpd, string(s)+"-up-*")
	if err != nil {
		return err
	}
	path := f.Name()
	defer os.Remove(path)
	n, err := io.Copy(f, io.LimitReader(r, maxFileSize+1))
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return fmt.Errorf("dosya okunamadı: %w", err)
	}
	if n > maxFileSize {
		return invalid("dosya 300 MiB sınırını aşıyor")
	}
	return u.install(ctx, s, ver, ext, path)
}

// install doğrulanmış/doğrulanacak src dosyasını uygular; hata halinde mevcut veri değişmez.
func (u *Updater) install(ctx context.Context, s Set, ver, ext, src string) error {
	if s == SetCity {
		return u.installCity(s, ver, ext, src)
	}
	// Ön doğrulama: içe aktarmadan önce dosya baştan sona okunabilmeli.
	n, err := scanSet(s, src)
	if err != nil {
		return &ValidationError{err}
	}
	if n == 0 {
		return invalid("dosyada geçerli satır yok")
	}
	var imported int
	switch s {
	case SetCountry:
		imported, err = u.imp.ImportCountry(ctx, func(emit func(CountryRow) error) error {
			return readFile(src, func(r io.Reader) error { _, err := ReadCountryCSV(r, emit); return err })
		})
	case SetASN:
		imported, err = u.imp.ImportASN(ctx, func(emit func(ASNRow) error) error {
			return readFile(src, func(r io.Reader) error { _, err := ReadASNCSV(r, emit); return err })
		})
	}
	if err != nil {
		return fmt.Errorf("içe aktarma başarısız: %w", err)
	}
	// Ham CSV içe aktarıldıktan sonra kullanılmaz (tablolar ClickHouse'ta); diskte tutulmaz.
	fi, err := os.Stat(src)
	if err != nil {
		return err
	}
	_ = os.Remove(src)
	for _, e := range []string{"csv", "csv.gz"} {
		_ = os.Remove(filepath.Join(u.dir, string(s)+"."+e))
	}
	return u.record(s, SetStatus{Version: ver, Rows: imported, Size: fi.Size()})
}

func (u *Updater) installCity(s Set, ver, ext, src string) error {
	mm := src + ".mmdb"
	defer os.Remove(mm)
	if err := materializeMMDB(src, mm); err != nil {
		return &ValidationError{err}
	}
	c, err := OpenCity(mm)
	if err != nil {
		return invalid("MMDB açılamadı: %v", err)
	}
	final := filepath.Join(u.dir, "city.mmdb")
	if err := os.Rename(mm, final); err != nil { // mmap açık kalır, rename güvenlidir
		_ = c.Close()
		return err
	}
	fi, err := os.Stat(final)
	if err != nil {
		_ = c.Close()
		return err
	}
	u.mu.Lock()
	old := u.city
	u.city = c
	u.mu.Unlock()
	if old != nil {
		time.AfterFunc(cityClosePeriod, func() { _ = old.Close() })
	}
	return u.record(s, SetStatus{Version: ver, Size: fi.Size()})
}

// materializeMMDB src'yi (gzip olabilir) dst'ye düz MMDB olarak yazar.
func materializeMMDB(src, dst string) error {
	return readFile(src, func(r io.Reader) error {
		br := newPeek(r)
		var in io.Reader = br
		if br.isGzip() {
			zr, err := gzip.NewReader(br)
			if err != nil {
				return fmt.Errorf("gzip açılamadı: %w", err)
			}
			defer zr.Close()
			in = zr
		}
		out, err := os.Create(dst)
		if err != nil {
			return err
		}
		n, err := io.Copy(out, io.LimitReader(in, maxFileSize+1))
		if cerr := out.Close(); err == nil {
			err = cerr
		}
		if err != nil {
			return fmt.Errorf("dosya açılamadı: %w", err)
		}
		if n > maxFileSize {
			return errors.New("açılmış dosya 300 MiB sınırını aşıyor")
		}
		if n == 0 {
			return errors.New("dosya boş")
		}
		return nil
	})
}

func readFile(path string, fn func(io.Reader) error) error {
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer f.Close()
	return fn(f)
}

// scanSet country/asn dosyasını boş emit ile baştan sona okur ve satır sayısını döner.
func scanSet(s Set, path string) (n int, err error) {
	err = readFile(path, func(r io.Reader) error {
		var e error
		if s == SetCountry {
			n, e = ReadCountryCSV(r, func(CountryRow) error { return nil })
		} else {
			n, e = ReadASNCSV(r, func(ASNRow) error { return nil })
		}
		return e
	})
	return n, err
}

// record kümenin durumunu günceller ve state.json'a atomik yazar.
func (u *Updater) record(s Set, st SetStatus) error {
	now := u.now()
	st.LoadedAt = &now
	u.mu.Lock()
	u.sets[s] = st
	b, err := json.Marshal(struct {
		Sets map[Set]SetStatus `json:"sets"`
	}{u.sets})
	u.mu.Unlock()
	if err != nil {
		return err
	}
	tmp := filepath.Join(u.dir, stateFile+".tmp")
	if err := os.WriteFile(tmp, b, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(u.dir, stateFile))
}

// peek gzip sihirli baytlarına bakmak için sarmalayıcıdır.
type peek struct {
	io.Reader
	head []byte
}

func newPeek(r io.Reader) *peek {
	b := make([]byte, 2)
	n, _ := io.ReadFull(r, b)
	b = b[:n]
	return &peek{Reader: io.MultiReader(strings.NewReader(string(b)), r), head: b}
}

func (p *peek) isGzip() bool { return len(p.head) == 2 && p.head[0] == 0x1f && p.head[1] == 0x8b }
