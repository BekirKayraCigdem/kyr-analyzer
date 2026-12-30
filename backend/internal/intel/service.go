package intel

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/conffile"
)

const (
	refresh     = 24 * time.Hour // sağlayıcılar günde birden sık indirme istemez
	retry       = time.Hour      // başarısız denemeden sonra ve elle güncellemede en kısa aralık
	poll        = 10 * time.Minute
	getTimeout  = time.Minute
	maxBody     = 32 << 20
	maxCustom   = 20
	maxURLBytes = 1000
)

// Hatalar API katmanında duruma eşlenir.
var (
	ErrNotFound = errors.New("threat list not found")
	ErrFull     = errors.New("at most 20 custom lists can be added")
	ErrBusy     = errors.New("threat lists are already being updated")
)

// Invalid geçersiz kullanıcı girdisidir.
type Invalid string

func (e Invalid) Error() string { return string(e) }

// List indirilebilen bir kaynaktır. Home, arayüzde gösterilen sağlayıcı sayfasıdır.
type List struct {
	ID, Name, Kind, Home string
	URLs                 []string
	On                   bool // varsayılan
}

// Builtin hazır listelerdir: hepsi ücretsiz ve anahtarsız indirilir. abuse.ch'nin anahtar isteyen ve
// ticari kullanımı sınırlı listelerini (ThreatFox, URLhaus) yönetici özel liste olarak ekleyebilir.
var Builtin = []List{
	{ID: "feodo", Name: "Feodo Tracker", Kind: Botnet, Home: "https://feodotracker.abuse.ch/", On: true,
		URLs: []string{"https://feodotracker.abuse.ch/downloads/ipblocklist.txt"}},
	{ID: "drop", Name: "Spamhaus DROP", Kind: Criminal, Home: "https://www.spamhaus.org/blocklists/do-not-route-or-peer/", On: true,
		URLs: []string{"https://www.spamhaus.org/drop/drop_v4.json", "https://www.spamhaus.org/drop/drop_v6.json"}},
	{ID: "ipsum", Name: "IPsum", Kind: Attacker, Home: "https://github.com/stamparm/ipsum", On: true,
		URLs: []string{"https://raw.githubusercontent.com/stamparm/ipsum/master/levels/3.txt"}},
	{ID: "tor", Name: "Tor", Kind: Tor, Home: "https://check.torproject.org/",
		URLs: []string{"https://check.torproject.org/torbulkexitlist"}},
}

// CustomList yöneticinin eklediği listedir. URL erişim anahtarı içerebilir: API'den geri verilmez.
type CustomList struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	URL  string `json:"url"`
	Off  bool   `json:"off,omitempty"`
}

// Config kalıcı ayardır. On yalnız varsayılandan ayrılan hazır listeleri tutar.
type Config struct {
	Enabled bool            `json:"enabled"`
	On      map[string]bool `json:"on"`
	Custom  []CustomList    `json:"custom"`
}

// Defaults varsayılan ayardır.
func Defaults() Config { return Config{Enabled: true} }

// ListStatus arayüze verilen liste durumudur. Host yalnız indirme sunucusudur.
type ListStatus struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Kind    string `json:"kind"`
	Home    string `json:"home"`
	Host    string `json:"host"`
	Custom  bool   `json:"custom"`
	Enabled bool   `json:"enabled"`
	Entries int    `json:"entries"`
	Updated int64  `json:"updated"` // ms; 0: hiç inmedi
	Error   string `json:"error"`
}

// Status servisin durumudur.
type Status struct {
	Enabled bool         `json:"enabled"`
	Running bool         `json:"running"`
	Lists   []ListStatus `json:"lists"`
}

type listState struct {
	entries Entries
	updated time.Time
	tried   time.Time
	err     string
}

// Service listeleri indirir ve güncel eşleştirme kümesini tutar.
type Service struct {
	Cfg    *conffile.File[Config]
	Dir    string // indirilen listelerin son kopyaları
	Client *http.Client
	Now    func() time.Time
	Log    *slog.Logger

	run   sync.Mutex // aynı anda tek güncelleme
	build sync.Mutex // aynı anda tek küme kurulumu
	busy  atomic.Bool
	mu    sync.Mutex // state
	state map[string]*listState
	set   atomic.Pointer[Set]
	wake  chan struct{}
	once  sync.Once
}

func (s *Service) init() {
	s.once.Do(func() {
		s.state = map[string]*listState{}
		s.wake = make(chan struct{}, 1)
		if s.Client == nil {
			s.Client = &http.Client{Timeout: getTimeout, CheckRedirect: func(r *http.Request, via []*http.Request) error {
				if r.URL.Scheme != "https" || len(via) >= 5 {
					return errors.New("unsafe redirect")
				}
				return nil
			}}
		}
	})
}

// Set güncel kümedir; özellik kapalıyken ya da liste inmemişken boştur.
func (s *Service) Set() *Set { return s.set.Load() }

func (c Config) lists() []List {
	var out []List
	for _, l := range Builtin {
		if v, ok := c.On[l.ID]; ok {
			l.On = v
		}
		out = append(out, l)
	}
	for _, x := range c.Custom {
		out = append(out, List{ID: x.ID, Name: x.Name, Kind: Custom, URLs: []string{x.URL}, On: !x.Off})
	}
	return out
}

func (s *Service) path(id string) string { return filepath.Join(s.Dir, id+".txt") }

// Run diskteki son kopyaları yükler, sonra süresi dolan listeleri yeniler.
func (s *Service) Run(ctx context.Context) {
	s.init()
	if err := os.MkdirAll(s.Dir, 0o750); err != nil {
		s.Log.Warn("tehdit listesi dizini açılamadı", "err", err)
	}
	s.load()
	t := time.NewTicker(poll)
	defer t.Stop()
	for {
		s.update(ctx, false)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		case <-s.wake:
		}
	}
}

func (s *Service) load() {
	c, err := s.Cfg.Load()
	if err != nil {
		s.Log.Warn("tehdit listesi ayarı okunamadı", "err", err)
		return
	}
	s.mu.Lock()
	for _, l := range c.lists() {
		b, err := os.ReadFile(s.path(l.ID))
		if err != nil {
			continue
		}
		fi, err := os.Stat(s.path(l.ID))
		if err != nil {
			continue
		}
		if e, err := Parse(b); err == nil {
			s.state[l.ID] = &listState{entries: e, updated: fi.ModTime(), tried: fi.ModTime()}
		}
	}
	s.mu.Unlock()
	s.rebuild()
}

// rebuild kümeyi diskteki son ayarla kurar. Ayar kilit içinde okunur: yoksa süren bir yenileme, o sırada
// kapatılan özelliğin kümesini eski ayarla geri koyabilir.
func (s *Service) rebuild() {
	s.build.Lock()
	defer s.build.Unlock()
	c, err := s.Cfg.Load()
	if err != nil {
		s.Log.Warn("tehdit listesi ayarı okunamadı", "err", err)
		return
	}
	set := newSet()
	if c.Enabled {
		s.mu.Lock()
		for _, l := range c.lists() {
			if st := s.state[l.ID]; l.On && st != nil {
				set.add(l.Name, l.Kind, st.entries)
			}
		}
		s.mu.Unlock()
	}
	s.set.Store(set)
}

// update süresi dolan (force: en az bir saat önce denenmiş) açık listeleri indirir. Başarısız indirme
// eldeki kopyayı bozmaz.
func (s *Service) update(ctx context.Context, force bool) {
	s.run.Lock()
	defer s.run.Unlock()
	s.busy.Store(true)
	defer s.busy.Store(false)
	c, err := s.Cfg.Load()
	if err != nil {
		s.Log.Warn("tehdit listesi ayarı okunamadı", "err", err)
		return
	}
	if !c.Enabled {
		return
	}
	for _, l := range c.lists() {
		if !l.On || ctx.Err() != nil {
			continue
		}
		s.mu.Lock()
		st := s.state[l.ID]
		if st == nil {
			st = &listState{}
			s.state[l.ID] = st
		}
		now := s.Now()
		due := st.tried.IsZero() || now.Sub(st.tried) >= retry && (force || st.err != "" || now.Sub(st.updated) >= refresh)
		s.mu.Unlock()
		if !due {
			continue
		}
		body, e, err := s.fetch(ctx, l)
		if ctx.Err() != nil {
			return
		}
		if err == nil {
			err = s.save(l.ID, body)
		}
		s.mu.Lock()
		st.tried, st.err = now, ""
		if err != nil {
			st.err = err.Error()
			s.Log.Warn("tehdit listesi indirilemedi", "list", l.ID, "err", err)
		} else {
			st.entries, st.updated = e, now
			s.Log.Info("tehdit listesi güncellendi", "list", l.ID, "entries", e.Len())
		}
		s.mu.Unlock()
	}
	s.rebuild()
}

func (s *Service) fetch(ctx context.Context, l List) ([]byte, Entries, error) {
	var all []byte
	for _, u := range l.URLs {
		b, err := s.get(ctx, u)
		if err != nil {
			return nil, Entries{}, err
		}
		all = append(append(all, b...), '\n')
	}
	e, err := Parse(all)
	return all, e, err
}

// get tek dosyayı indirir. Hata metni adresi içermez: özel listelerin adresinde anahtar olabilir.
func (s *Service) get(ctx context.Context, u string) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, errors.New("invalid address")
	}
	req.Header.Set("User-Agent", "kyr-analyzer")
	res, err := s.Client.Do(req)
	if err != nil {
		var ue *url.Error
		if errors.As(err, &ue) {
			err = ue.Err
		}
		return nil, fmt.Errorf("download failed: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("download failed: HTTP %d", res.StatusCode)
	}
	b, err := io.ReadAll(io.LimitReader(res.Body, maxBody+1))
	if err != nil {
		return nil, errors.New("download failed: connection dropped")
	}
	if len(b) > maxBody {
		return nil, errors.New("list is too large")
	}
	return b, nil
}

func (s *Service) save(id string, b []byte) error {
	tmp := s.path(id) + ".tmp"
	if err := os.WriteFile(tmp, b, 0o640); err != nil {
		return errors.New("list could not be saved")
	}
	if err := os.Rename(tmp, s.path(id)); err != nil {
		return errors.New("list could not be saved")
	}
	return nil
}

// Status ayarı ve listelerin son durumunu verir.
func (s *Service) Status() (Status, error) {
	s.init()
	c, err := s.Cfg.Load()
	if err != nil {
		return Status{}, err
	}
	out := Status{Enabled: c.Enabled, Running: s.busy.Load(), Lists: []ListStatus{}}
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, l := range c.lists() {
		x := ListStatus{ID: l.ID, Name: l.Name, Kind: l.Kind, Home: l.Home, Custom: l.Kind == Custom, Enabled: l.On}
		if u, err := url.Parse(l.URLs[0]); err == nil {
			x.Host = u.Hostname()
		}
		if st := s.state[l.ID]; st != nil {
			x.Entries, x.Error = st.entries.Len(), st.err
			if !st.updated.IsZero() {
				x.Updated = st.updated.UnixMilli()
			}
		}
		out.Lists = append(out.Lists, x)
	}
	return out, nil
}

func (s *Service) changed() {
	s.rebuild()
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

// Configure özelliği ve listeleri açar ya da kapatır; verilmeyen listeler değişmez.
func (s *Service) Configure(enabled bool, on map[string]bool) error {
	s.init()
	_, err := s.Cfg.Update(func(c *Config) error {
		c.Enabled = enabled
		for id, v := range on {
			if i := slices.IndexFunc(c.Custom, func(x CustomList) bool { return x.ID == id }); i >= 0 {
				c.Custom[i].Off = !v
				continue
			}
			i := slices.IndexFunc(Builtin, func(x List) bool { return x.ID == id })
			if i < 0 {
				return ErrNotFound
			}
			if c.On == nil {
				c.On = map[string]bool{}
			}
			if delete(c.On, id); Builtin[i].On != v {
				c.On[id] = v
			}
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.changed()
	return nil
}

// Add özel liste ekler.
func (s *Service) Add(name, rawURL string) error {
	s.init()
	name, rawURL = strings.TrimSpace(name), strings.TrimSpace(rawURL)
	if n := utf8.RuneCountInString(name); n == 0 || n > 60 {
		return Invalid("list name must be 1-60 characters")
	}
	u, err := url.Parse(rawURL)
	if err != nil || u.Scheme != "https" || u.Hostname() == "" || u.User != nil || len(rawURL) > maxURLBytes {
		return Invalid("list address must be a valid https:// URL")
	}
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	_, err = s.Cfg.Update(func(c *Config) error {
		if len(c.Custom) >= maxCustom {
			return ErrFull
		}
		for _, l := range c.lists() {
			if strings.EqualFold(l.Name, name) || slices.Contains(l.URLs, rawURL) {
				return Invalid("this list is already added")
			}
		}
		c.Custom = append(c.Custom, CustomList{ID: "c" + hex.EncodeToString(b), Name: name, URL: rawURL})
		return nil
	})
	if err != nil {
		return err
	}
	s.changed()
	return nil
}

// Remove özel listeyi ve kopyasını siler.
func (s *Service) Remove(id string) error {
	s.init()
	_, err := s.Cfg.Update(func(c *Config) error {
		n := len(c.Custom)
		c.Custom = slices.DeleteFunc(c.Custom, func(x CustomList) bool { return x.ID == id })
		if len(c.Custom) == n {
			return ErrNotFound
		}
		return nil
	})
	if err != nil {
		return err
	}
	s.mu.Lock()
	delete(s.state, id)
	s.mu.Unlock()
	_ = os.Remove(s.path(id))
	s.changed()
	return nil
}

// Refresh listeleri arka planda yeniler; son bir saatte denenenler atlanır.
func (s *Service) Refresh(ctx context.Context) error {
	s.init()
	if s.busy.Load() {
		return ErrBusy
	}
	go s.update(context.WithoutCancel(ctx), true)
	return nil
}
