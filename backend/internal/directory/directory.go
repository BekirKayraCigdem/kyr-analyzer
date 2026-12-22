// Package directory Active Directory (LDAP) ve kurum içi DNS'ten kimlik bilgisi toplar: kullanıcı adı ->
// ad, bölüm; yerel IP -> bilgisayar adı. Yalnız okur, dizinde değişiklik yapmaz.
package directory

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/netip"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"

	"github.com/go-ldap/ldap/v3"

	"kyr-analyzer/backend/internal/conffile"
	"kyr-analyzer/backend/internal/store"
)

// Config dizin bağlantısıdır. LDAP kapalıyken DNS adları tek başına kullanılabilir.
type Config struct {
	Enabled    bool     `json:"enabled"`
	Domain     string   `json:"domain"`
	Servers    []string `json:"servers"` // boşsa alan adının SRV kayıtlarından bulunur
	TLS        string   `json:"tls"`     // ldaps | starttls | none
	SkipVerify bool     `json:"skip_verify"`
	CA         string   `json:"ca"` // kurum içi CA sertifikası (PEM)
	BaseDN     string   `json:"base_dn"`
	User       string   `json:"user"`
	Password   string   `json:"password"`
	DNSEnabled bool     `json:"dns_enabled"`
	DNSServers []string `json:"dns_servers"` // boşsa sunucunun kendi DNS ayarı
	Hours      int      `json:"hours"`
}

// Defaults boş bağlantıdır.
func Defaults() Config {
	return Config{TLS: "ldaps", Hours: 6, Servers: []string{}, DNSServers: []string{}}
}

var (
	domainRE = regexp.MustCompile(`^([a-zA-Z0-9]([a-zA-Z0-9-]{0,61}[a-zA-Z0-9])?\.)+[a-zA-Z0-9-]{2,63}$`)
	hostRE   = regexp.MustCompile(`^[a-zA-Z0-9]([a-zA-Z0-9.-]{0,252})$`)
)

func hostPort(v string) (host, port string, ok bool) {
	host = v
	if h, p, err := net.SplitHostPort(v); err == nil {
		n, err := strconv.Atoi(p)
		if err != nil || n < 1 || n > 65535 {
			return "", "", false
		}
		host, port = h, p
	}
	_, err := netip.ParseAddr(host)
	return host, port, err == nil || hostRE.MatchString(host)
}

func trimAll(l []string) []string {
	out := []string{}
	for _, v := range l {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}

// Normalize ayarı doğrular ve boş alan adından türeyen değerleri doldurur.
func (c *Config) Normalize() error {
	c.Domain, c.User, c.BaseDN, c.CA = strings.ToLower(strings.TrimSpace(c.Domain)), strings.TrimSpace(c.User), strings.TrimSpace(c.BaseDN), strings.TrimSpace(c.CA)
	c.Servers, c.DNSServers = trimAll(c.Servers), trimAll(c.DNSServers)
	if c.Domain != "" && !domainRE.MatchString(c.Domain) {
		return errors.New("domain is not valid (example: corp.local)")
	}
	if len(c.Servers) > 5 || len(c.DNSServers) > 5 {
		return errors.New("at most 5 servers are allowed")
	}
	for _, s := range c.Servers {
		if _, _, ok := hostPort(s); !ok {
			return errors.New("server must be a host name or IP address")
		}
	}
	for _, s := range c.DNSServers {
		if _, err := netip.ParseAddr(s); err != nil {
			return errors.New("DNS server must be an IP address")
		}
	}
	if c.TLS != "ldaps" && c.TLS != "starttls" && c.TLS != "none" {
		return errors.New("tls must be ldaps, starttls or none")
	}
	if c.Hours < 1 || c.Hours > 168 {
		return errors.New("sync interval must be 1-168 hours")
	}
	if c.CA != "" && !x509.NewCertPool().AppendCertsFromPEM([]byte(c.CA)) {
		return errors.New("CA certificate is not valid PEM")
	}
	if c.BaseDN != "" {
		if _, err := ldap.ParseDN(c.BaseDN); err != nil {
			return errors.New("base DN is not valid")
		}
	}
	if c.Enabled {
		if c.Domain == "" && (len(c.Servers) == 0 || c.BaseDN == "") {
			return errors.New("enter a domain, or a server and base DN")
		}
		// Boş parola ile bağlanmak LDAP'ta "anonim" sayılır ve başarılı görünür.
		if c.User == "" || c.Password == "" {
			return errors.New("directory user and password are required")
		}
	}
	return nil
}

func (c Config) baseDN() string {
	if c.BaseDN != "" {
		return c.BaseDN
	}
	return "DC=" + strings.Join(strings.Split(c.Domain, "."), ",DC=")
}

func (c Config) bindName() string {
	if c.Domain == "" || strings.ContainsAny(c.User, `@\=`) {
		return c.User
	}
	return c.User + "@" + c.Domain
}

const (
	dialTimeout = 5 * time.Second
	ldapTimeout = 30 * time.Second
	dnsTimeout  = 3 * time.Second
	syncTimeout = 5 * time.Minute
	dnsWorkers  = 16
	maxHosts    = 5000
)

func (c Config) resolver() *net.Resolver {
	if len(c.DNSServers) == 0 {
		return net.DefaultResolver
	}
	var mu sync.Mutex
	n := 0
	return &net.Resolver{PreferGo: true, Dial: func(ctx context.Context, network, _ string) (net.Conn, error) {
		mu.Lock()
		s := c.DNSServers[n%len(c.DNSServers)] // yanıt vermeyen sunucuda yeniden deneme sıradakine gider
		n++
		mu.Unlock()
		d := net.Dialer{Timeout: dnsTimeout}
		return d.DialContext(ctx, network, net.JoinHostPort(s, "53"))
	}}
}

// controllers bağlanılacak sunucuları verir: elle girilenler, yoksa DNS'teki etki alanı denetleyicileri.
func (c Config) controllers(ctx context.Context) ([]string, error) {
	if len(c.Servers) > 0 {
		return c.Servers, nil
	}
	ctx, cancel := context.WithTimeout(ctx, 2*dialTimeout)
	defer cancel()
	_, recs, err := c.resolver().LookupSRV(ctx, "ldap", "tcp", "dc._msdcs."+c.Domain)
	if err != nil || len(recs) == 0 {
		return nil, fmt.Errorf("no domain controller found in DNS for %s", c.Domain)
	}
	var out []string
	for _, r := range recs[:min(len(recs), 5)] {
		out = append(out, strings.TrimSuffix(r.Target, "."))
	}
	return out, nil
}

func (c Config) dial(server string) (*ldap.Conn, error) {
	host, port, _ := hostPort(server)
	tc := &tls.Config{ServerName: host, InsecureSkipVerify: c.SkipVerify, MinVersion: tls.VersionTLS12} //nolint:gosec // yöneticinin açık seçimi, arayüzde uyarılır
	if c.CA != "" {
		tc.RootCAs = x509.NewCertPool()
		tc.RootCAs.AppendCertsFromPEM([]byte(c.CA))
	}
	scheme, def := "ldap", "389"
	if c.TLS == "ldaps" {
		scheme, def = "ldaps", "636"
	}
	if port == "" {
		port = def
	}
	conn, err := ldap.DialURL(scheme+"://"+net.JoinHostPort(host, port), ldap.DialWithTLSConfig(tc), ldap.DialWithDialer(&net.Dialer{Timeout: dialTimeout, Resolver: c.resolver()}))
	if err != nil {
		return nil, err
	}
	conn.SetTimeout(ldapTimeout)
	if c.TLS == "starttls" {
		if err := conn.StartTLS(tc); err != nil {
			_ = conn.Close()
			return nil, err
		}
	}
	return conn, nil
}

// connect çalışan ilk sunucuya bağlanır ve oturum açar.
func (c Config) connect(ctx context.Context) (*ldap.Conn, string, error) {
	servers, err := c.controllers(ctx)
	if err != nil {
		return nil, "", err
	}
	var errs []error
	for _, s := range servers {
		if ctx.Err() != nil {
			return nil, "", ctx.Err()
		}
		conn, err := c.dial(s)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: %w", s, err))
			continue
		}
		if err := conn.Bind(c.bindName(), c.Password); err != nil {
			_ = conn.Close()
			// Yanlış parolayı bütün sunucularda denemek hesabı kilitleyebilir.
			return nil, s, fmt.Errorf("%s: sign-in refused: %w", s, err)
		}
		return conn, s, nil
	}
	return nil, "", errors.Join(errs...)
}

type computer struct{ Name, OS string }

const uacDisabled = 2

func (c Config) read(conn *ldap.Conn) (users []store.DirUser, pcs []computer, err error) {
	search := func(filter string, attrs ...string) ([]*ldap.Entry, error) {
		res, err := conn.SearchWithPaging(ldap.NewSearchRequest(c.baseDN(), ldap.ScopeWholeSubtree, ldap.NeverDerefAliases, 0, int(ldapTimeout/time.Second), false, filter, attrs, nil), 500)
		if err != nil {
			return nil, err
		}
		return res.Entries, nil
	}
	list, err := search("(&(objectCategory=person)(objectClass=user)(sAMAccountName=*))", "sAMAccountName", "displayName", "mail", "department", "title", "userAccountControl")
	if err != nil {
		return nil, nil, fmt.Errorf("user search: %w", err)
	}
	for _, e := range list {
		uac, _ := strconv.Atoi(e.GetAttributeValue("userAccountControl"))
		users = append(users, store.DirUser{Account: strings.ToLower(e.GetAttributeValue("sAMAccountName")), Name: e.GetAttributeValue("displayName"), Mail: e.GetAttributeValue("mail"),
			Department: e.GetAttributeValue("department"), Title: e.GetAttributeValue("title"), Disabled: uac&uacDisabled != 0})
	}
	if list, err = search("(&(objectCategory=computer)(dNSHostName=*))", "dNSHostName", "operatingSystem", "userAccountControl"); err != nil {
		return nil, nil, fmt.Errorf("computer search: %w", err)
	}
	for _, e := range list {
		if uac, _ := strconv.Atoi(e.GetAttributeValue("userAccountControl")); uac&uacDisabled == 0 {
			pcs = append(pcs, computer{e.GetAttributeValue("dNSHostName"), e.GetAttributeValue("operatingSystem")})
		}
	}
	return users, pcs, nil
}

// each işi sınırlı sayıda eşzamanlı çalıştırır.
func each[T any](ctx context.Context, list []T, fn func(context.Context, T)) {
	ch := make(chan T)
	var wg sync.WaitGroup
	for range dnsWorkers {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for v := range ch {
				c, cancel := context.WithTimeout(ctx, dnsTimeout)
				fn(c, v)
				cancel()
			}
		}()
	}
	for _, v := range list {
		if ctx.Err() != nil {
			break
		}
		ch <- v
	}
	close(ch)
	wg.Wait()
}

func (c Config) short(name string) string {
	name = strings.ToLower(strings.TrimSuffix(name, "."))
	if c.Domain != "" {
		name = strings.TrimSuffix(name, "."+c.Domain)
	}
	return name
}

// Step bağlantı denemesinin bir adımıdır.
type Step struct {
	Name   string `json:"name"` // find | login | read | dns
	OK     bool   `json:"ok"`
	Detail string `json:"detail"`
}

// Test ayarı kaydetmeden dener ve adım adım sonucu verir.
func Test(ctx context.Context, c Config) []Step {
	ctx, cancel := context.WithTimeout(ctx, 40*time.Second)
	defer cancel()
	var out []Step
	add := func(name string, err error, detail string) bool {
		if err != nil {
			detail = err.Error()
		}
		out = append(out, Step{name, err == nil, detail})
		return err == nil
	}
	if c.Enabled {
		servers, err := c.controllers(ctx)
		if add("find", err, strings.Join(servers, ", ")) {
			conn, s, err := c.connect(ctx)
			if add("login", err, s) {
				users, pcs, err := c.read(conn)
				add("read", err, fmt.Sprintf("%d / %d", len(users), len(pcs)))
				_ = conn.Close()
			}
		}
	}
	if c.DNSEnabled {
		name := c.Domain
		if name == "" {
			name = "localhost"
		}
		dctx, dcancel := context.WithTimeout(ctx, 2*dnsTimeout)
		defer dcancel()
		ips, err := c.resolver().LookupHost(dctx, name)
		add("dns", err, strings.Join(ips[:min(len(ips), 4)], ", "))
	}
	return out
}

// Store dizin deposudur; *store.DirectoryStore uygular.
type Store interface {
	Users(ctx context.Context) ([]store.DirUser, time.Time, error)
	PutUsers(ctx context.Context, list []store.DirUser, at time.Time) error
	Hosts(ctx context.Context) ([]store.DirHost, error)
	PutHosts(ctx context.Context, list []store.DirHost, at time.Time) error
}

// Status eşitleme durumudur.
type Status struct {
	Running      bool
	LastTry      time.Time
	LastSync     time.Time
	Err          string
	Users, Hosts int
}

// Service dizini düzenli eşitler ve adları bellekten verir. nil Service güvenle kullanılabilir (ad bulunmaz).
type Service struct {
	Cfg   *conffile.File[Config]
	Store Store
	// Local ters DNS'i sorulacak yerel adresleri verir.
	Local func(ctx context.Context, from time.Time, limit int) ([]string, error)
	// Names loglarda geçen cihaz adlarını verir (nil ise kullanılmaz); AD ya da DNS adı olan adreste yok sayılır.
	Names func(ctx context.Context, from, to time.Time) ([]store.DirHost, error)
	Now   func() time.Time
	Log   *slog.Logger

	syncMu sync.Mutex
	mu     sync.RWMutex
	users  map[string]store.DirUser
	hosts  map[string]store.DirHost
	st     Status

	namesAt time.Time            // loglardan ad toplamanın kaldığı an (yalnız Run)
	written map[string]time.Time // log adının son yazıldığı an (yalnız Run)
}

// ErrBusy eşitleme sürerken yenisinin istenmesidir.
var ErrBusy = errors.New("directory sync is already running")

// Account günlükteki kullanıcı adını dizin hesabına çevirir: "DOMAIN\\Ali", "ali@corp.local" -> "ali".
func Account(user string) string {
	if i := strings.LastIndexAny(user, `\/`); i >= 0 {
		user = user[i+1:]
	}
	user, _, _ = strings.Cut(user, "@")
	return strings.ToLower(user)
}

// User hesabın dizin kaydını verir.
func (s *Service) User(name string) (store.DirUser, bool) {
	if s == nil {
		return store.DirUser{}, false
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	u, ok := s.users[Account(name)]
	return u, ok
}

// Host yerel adresin bilgisayar adıdır (bilinmiyorsa boş).
func (s *Service) Host(ip string) string {
	if s == nil {
		return ""
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.hosts[ip].Name
}

// HostNames bilinen bütün cihaz adlarıdır (adres -> ad).
func (s *Service) HostNames() map[string]string {
	out := map[string]string{}
	if s == nil {
		return out
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ip, h := range s.hosts {
		out[ip] = h.Name
	}
	return out
}

const (
	namesEvery   = 5 * time.Minute
	namesFirst   = 6 * time.Hour  // açılışta geriye bakılan süre; daha eskisi tabloda kayıtlıdır
	namesOverlap = time.Minute    // geç ulaşan loglar kaçmasın
	namesRefresh = 24 * time.Hour // değişmeyen ad bu aralıkla yeniden yazılır, 30 günlük süresi dolmaz
)

// collect loglardaki cihaz adlarını ekler. Cihaz adını kendi bildirir: AD ve DNS adının yerine geçmez.
func (s *Service) collect(ctx context.Context) error {
	now := s.Now().UTC()
	if s.Names == nil || now.Sub(s.namesAt) < namesEvery || !s.syncMu.TryLock() {
		return nil
	}
	defer s.syncMu.Unlock()
	from := s.namesAt.Add(-namesOverlap)
	if now.Sub(from) > namesFirst {
		from = now.Add(-namesFirst)
	}
	list, err := s.Names(ctx, from, now)
	if err != nil {
		s.namesAt = now.Add(-namesEvery) // geniş aralık zaman aşımına uğradıysa yinelenmez
		return err
	}
	if s.written == nil {
		s.written = map[string]time.Time{}
	}
	var put []store.DirHost
	s.mu.RLock()
	for _, h := range list {
		h.Name = clean(h.Name)
		old, ok := s.hosts[h.IP]
		if h.Name == "" || ok && old.Source != "log" || old.Name == h.Name && now.Sub(s.written[h.IP]) < namesRefresh {
			continue
		}
		put = append(put, h)
	}
	s.mu.RUnlock()
	if err := s.Store.PutHosts(ctx, put, now); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.hosts == nil {
		s.hosts = map[string]store.DirHost{}
	}
	for _, h := range put {
		s.hosts[h.IP], s.written[h.IP] = h, now
	}
	s.namesAt = now
	return nil
}

// randomID bazı telefonların gizlilik için cihaz adı yerine bildirdiği rastgele kimliktir.
var randomID = regexp.MustCompile(`(?i)^[0-9a-f]{8}(-[0-9a-f]{4}){3}-[0-9a-f]{12}$`)

// clean adın görünmeyen karakterlerini atar; rastgele kimlik ad sayılmaz.
func clean(name string) string {
	name = strings.TrimSpace(strings.Map(func(r rune) rune {
		if !unicode.IsPrint(r) {
			return -1
		}
		return r
	}, name))
	if randomID.MatchString(name) {
		return ""
	}
	return name
}

// Servers ayardaki AD ve DNS sunucularının adresleridir (engellenmemeleri için).
func (s *Service) Servers() []string {
	c, err := s.Cfg.Load()
	if err != nil {
		return nil
	}
	out := slices.Clone(c.DNSServers)
	for _, v := range c.Servers {
		h, _, _ := hostPort(v)
		out = append(out, h)
	}
	s.mu.RLock()
	defer s.mu.RUnlock()
	for ip, h := range s.hosts {
		// Logdaki işletim sistemi cihazın bildirdiğidir; engelden kaçmak için kullanılamaz.
		if h.Source != "log" && strings.Contains(strings.ToLower(h.OS), "server") {
			out = append(out, ip) // sunucuların (DC dahil) engellenmesi kurumu durdurur
		}
	}
	return out
}

// Status son durumu verir.
func (s *Service) Status() Status {
	s.mu.RLock()
	defer s.mu.RUnlock()
	st := s.st
	st.Users, st.Hosts = len(s.users), len(s.hosts)
	return st
}

func (s *Service) load(ctx context.Context) error {
	users, at, err := s.Store.Users(ctx)
	if err != nil {
		return err
	}
	hosts, err := s.Store.Hosts(ctx)
	if err != nil {
		return err
	}
	u, h := make(map[string]store.DirUser, len(users)), make(map[string]store.DirHost, len(hosts))
	for _, x := range users {
		u[x.Account] = x
	}
	for _, x := range hosts {
		if x.Source != "log" || clean(x.Name) != "" {
			h[x.IP] = x
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	s.users, s.hosts = u, h
	if at.UnixMilli() > 0 && at.After(s.st.LastSync) {
		s.st.LastSync = at
	}
	return nil
}

// Run hazır olunca kayıtlı adları yükler ve zamanı gelince eşitler.
func (s *Service) Run(ctx context.Context, ready func() bool) {
	loaded := false
	for {
		wait := 2 * time.Second
		if ready() {
			wait = time.Minute
			if !loaded {
				if err := s.load(ctx); err != nil {
					s.Log.Warn("dizin kayıtları okunamadı", "err", err)
				} else {
					loaded = true
				}
			}
			if loaded {
				if err := s.collect(ctx); err != nil {
					s.Log.Warn("cihaz adları loglardan okunamadı", "err", err)
				}
			}
			if c, err := s.Cfg.Load(); err == nil && loaded && (c.Enabled || c.DNSEnabled) {
				st := s.Status()
				due := time.Duration(c.Hours) * time.Hour
				if st.Err != "" {
					due = min(due, 30*time.Minute)
				}
				if s.Now().Sub(st.LastTry) >= due {
					if err := s.Sync(ctx); err != nil && !errors.Is(err, ErrBusy) {
						s.Log.Warn("dizin eşitlenemedi", "err", err)
					}
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
	}
}

// Sync dizini okur, bilgisayar adlarını çözer ve sonucu kaydeder.
func (s *Service) Sync(ctx context.Context) (err error) {
	if !s.syncMu.TryLock() {
		return ErrBusy
	}
	defer s.syncMu.Unlock()
	now := s.Now().UTC()
	s.mu.Lock()
	s.st.Running, s.st.LastTry = true, now
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		s.st.Running, s.st.Err = false, ""
		if err != nil {
			s.st.Err = err.Error()
		} else {
			s.st.LastSync = now
		}
	}()
	ctx, cancel := context.WithTimeout(ctx, syncTimeout)
	defer cancel()
	c, err := s.Cfg.Load()
	if err != nil {
		return err
	}
	var pcs []computer
	if c.Enabled {
		conn, _, err := c.connect(ctx)
		if err != nil {
			return err
		}
		users, list, err := c.read(conn)
		_ = conn.Close()
		if err != nil {
			return err
		}
		if len(users) == 0 {
			return errors.New("directory returned no users; check the base DN and permissions")
		}
		if err := s.Store.PutUsers(ctx, users, now); err != nil {
			return err
		}
		pcs = list
	}
	hosts, err := s.resolve(ctx, c, pcs)
	if err != nil {
		return err
	}
	if err := s.Store.PutHosts(ctx, hosts, now); err != nil {
		return err
	}
	return s.load(ctx)
}

// resolve AD bilgisayarlarını adrese, adı bilinmeyen etkin yerel adresleri ters DNS ile ada çevirir.
func (s *Service) resolve(ctx context.Context, c Config, pcs []computer) ([]store.DirHost, error) {
	res := c.resolver()
	var mu sync.Mutex
	found := map[string]store.DirHost{}
	each(ctx, pcs[:min(len(pcs), maxHosts)], func(ctx context.Context, p computer) {
		ips, err := res.LookupNetIP(ctx, "ip", p.Name)
		if err != nil {
			return
		}
		mu.Lock()
		defer mu.Unlock()
		for _, ip := range ips {
			if ip = ip.Unmap(); ip.IsPrivate() {
				found[ip.String()] = store.DirHost{IP: ip.String(), Name: c.short(p.Name), OS: p.OS, Source: "ad"}
			}
		}
	})
	if c.DNSEnabled && s.Local != nil {
		ips, err := s.Local(ctx, s.Now().Add(-24*time.Hour), maxHosts)
		if err != nil {
			return nil, err
		}
		ips = slices.DeleteFunc(ips, func(ip string) bool { return found[ip].Name != "" })
		each(ctx, ips, func(ctx context.Context, ip string) {
			names, err := res.LookupAddr(ctx, ip)
			if err != nil || len(names) == 0 {
				return
			}
			mu.Lock()
			defer mu.Unlock()
			found[ip] = store.DirHost{IP: ip, Name: c.short(names[0]), Source: "dns"}
		})
	}
	out := make([]store.DirHost, 0, len(found))
	for _, h := range found {
		out = append(out, h)
	}
	return out, ctx.Err()
}
