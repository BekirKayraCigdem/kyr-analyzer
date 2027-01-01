// Package alerts uyarı kurallarını, bildirim kanallarını ve değerlendiriciyi içerir.
package alerts

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"kyr-analyzer/backend/internal/query"
)

// Arama kuralı sınırları.
const (
	MaxSearchRules   = 20
	MaxSearchName    = 80
	MaxSearchQuery   = 2000
	MaxSearchWindow  = 1440
	MaxSearchThresh  = 1_000_000
	searchRuleIDSize = 12
)

// SearchRule kayıtlı bir aramadan türeyen uyarı kuralıdır: son WindowMin dakikada
// Query ile eşleşen log sayısı >= Threshold ise tetiklenir. Query zaman aralığı taşımaz.
type SearchRule struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Query     string `json:"query"`
	WindowMin int    `json:"window_min"`
	Threshold int    `json:"threshold"`
	Enabled   bool   `json:"enabled"`
}

// searchStripKeys kayıtlı arama sorgusundan çıkarılan anahtarlardır.
var searchStripKeys = []string{"from", "to", "range", "limit", "cursor", "columns", "ps"}

// NormalizeSearchQuery zaman/sayfalama anahtarlarını çıkarır, sorguyu query.Parse ile
// doğrular ve kanonik (kodlanmış, anahtar sıralı) biçimi döndürür.
func NormalizeSearchQuery(raw string) (string, error) {
	if utf8.RuneCountInString(raw) > MaxSearchQuery {
		return "", fmt.Errorf("query must be at most %d characters", MaxSearchQuery)
	}
	v, err := url.ParseQuery(strings.TrimPrefix(strings.TrimSpace(raw), "?"))
	if err != nil {
		return "", errors.New("query is not a valid query string")
	}
	for _, k := range searchStripKeys {
		v.Del(k)
	}
	if _, err := query.Parse(v, time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC)); err != nil {
		// query paketi iletileri Türkçe; bu uçlar için İngilizce sabit ileti.
		return "", errors.New("invalid query: a filter, search text or type value is not valid")
	}
	out := v.Encode()
	if utf8.RuneCountInString(out) > MaxSearchQuery {
		return "", fmt.Errorf("query must be at most %d characters", MaxSearchQuery)
	}
	return out, nil
}

// NewSearchRuleID 12 küçük onaltılık karakterlik rastgele kimlik üretir.
func NewSearchRuleID() (string, error) {
	b := make([]byte, searchRuleIDSize/2)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}

// ValidateSearchRule tek bir arama kuralının sınırlarını denetler (sorguyu ayrıştırmaz).
func ValidateSearchRule(r SearchRule) error {
	if r.ID == "" {
		return errors.New("search rule id is required")
	}
	if n := utf8.RuneCountInString(strings.TrimSpace(r.Name)); n < 1 || n > MaxSearchName {
		return fmt.Errorf("search rule name must be 1-%d characters", MaxSearchName)
	}
	if utf8.RuneCountInString(r.Query) > MaxSearchQuery {
		return fmt.Errorf("search rule query must be at most %d characters", MaxSearchQuery)
	}
	if r.WindowMin < 1 || r.WindowMin > MaxSearchWindow {
		return fmt.Errorf("search rule window must be 1-%d minutes", MaxSearchWindow)
	}
	if r.Threshold < 1 || r.Threshold > MaxSearchThresh {
		return fmt.Errorf("search rule threshold must be 1-%d", MaxSearchThresh)
	}
	return nil
}

// Kural kimlikleri.
const (
	RuleDeviceSilent  = "device_silent"
	RuleCollectorDown = "collector_down"
	RuleDiskLow       = "disk_low"
	RuleThreatSpike   = "threat_spike"
	RuleUnknownSender = "unknown_sender"
	RuleAnomaly       = "anomaly"
	RuleIncident      = "incident" // eşik en düşük önemdir: 1 düşük … 4 kritik
)

// Rule tek bir uyarı kuralının ayarıdır.
type Rule struct {
	Enabled   bool `json:"enabled"`
	Threshold int  `json:"threshold"`
}

// Telegram kanalı ayarıdır.
type Telegram struct {
	Enabled  bool   `json:"enabled"`
	BotToken string `json:"bot_token"`
	ChatID   string `json:"chat_id"`
}

// Email kanalı ayarıdır. TLS: starttls | tls | none.
type Email struct {
	Enabled  bool     `json:"enabled"`
	Host     string   `json:"host"`
	Port     int      `json:"port"`
	Username string   `json:"username"`
	Password string   `json:"password"`
	From     string   `json:"from"`
	To       []string `json:"to"`
	TLS      string   `json:"tls"`
}

// Config tüm uyarı yapılandırmasıdır.
type Config struct {
	Rules    map[string]Rule `json:"rules"`
	Telegram Telegram        `json:"telegram"`
	Email    Email           `json:"email"`
	// SearchRules yalnız özel uç noktalarla düzenlenir; PUT /api/alerts onlara dokunmaz.
	SearchRules []SearchRule `json:"search_rules"`
	// Lang mesajların dilidir: tr | en (boş: en).
	Lang string `json:"lang"`
	// PanelURL olay mesajlarına konan bağlantının başıdır (boş: bağlantı yok).
	PanelURL string `json:"panel_url"`
}

// bound eşik sınırlarıdır; eşiksiz kurallar burada yoktur.
var bounds = map[string][2]int{
	RuleDeviceSilent: {1, 1440},
	RuleDiskLow:      {1, 365},
	RuleThreatSpike:  {1, 1_000_000},
	RuleIncident:     {1, 4},
}

// ruleIDs kuralların sabit sırasıdır.
var ruleIDs = []string{RuleDeviceSilent, RuleCollectorDown, RuleDiskLow, RuleThreatSpike, RuleUnknownSender, RuleAnomaly, RuleIncident}

// Defaults varsayılan yapılandırmayı verir.
func Defaults() Config {
	return Config{
		Rules: map[string]Rule{
			RuleDeviceSilent:  {Enabled: true, Threshold: 10},
			RuleCollectorDown: {Enabled: true},
			RuleDiskLow:       {Enabled: true, Threshold: 7},
			RuleThreatSpike:   {Enabled: false, Threshold: 100},
			RuleUnknownSender: {Enabled: false},
			RuleAnomaly:       {Enabled: true},
			RuleIncident:      {Enabled: true, Threshold: 3},
		},
		Lang:  "en",
		Email: Email{Port: 587, TLS: "starttls"},
	}
}

// Validate yapılandırmayı doğrular; mesajlar İngilizcedir.
func (c Config) Validate() error {
	for id := range c.Rules {
		if !isRule(id) {
			return fmt.Errorf("unknown rule %q", id)
		}
	}
	for id, b := range bounds {
		r, ok := c.Rules[id]
		if !ok {
			continue
		}
		if r.Threshold < b[0] || r.Threshold > b[1] {
			return fmt.Errorf("%s threshold must be %d-%d", id, b[0], b[1])
		}
	}
	if c.Lang != "" && c.Lang != "tr" && c.Lang != "en" {
		return errors.New("lang must be tr or en")
	}
	if c.PanelURL != "" {
		u, err := url.Parse(c.PanelURL)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || u.RawQuery != "" || u.Fragment != "" ||
			len(c.PanelURL) > 200 || strings.ContainsAny(c.PanelURL, " \r\n\t") {
			return errors.New("panel address must be like http://10.0.0.5")
		}
	}
	if len(c.SearchRules) > MaxSearchRules {
		return fmt.Errorf("at most %d search rules are allowed", MaxSearchRules)
	}
	seen := map[string]bool{}
	for _, r := range c.SearchRules {
		if err := ValidateSearchRule(r); err != nil {
			return err
		}
		if seen[r.ID] {
			return fmt.Errorf("duplicate search rule id %q", r.ID)
		}
		seen[r.ID] = true
	}
	if t := c.Telegram; t.Enabled {
		if strings.TrimSpace(t.BotToken) == "" {
			return errors.New("telegram bot token is required")
		}
		if strings.TrimSpace(t.ChatID) == "" {
			return errors.New("telegram chat id is required")
		}
	}
	if e := c.Email; e.Enabled {
		if strings.TrimSpace(e.Host) == "" {
			return errors.New("email host is required")
		}
		if e.Port < 1 || e.Port > 65535 {
			return errors.New("email port must be 1-65535")
		}
		if e.TLS != "starttls" && e.TLS != "tls" && e.TLS != "none" {
			return errors.New("email tls must be starttls, tls or none")
		}
		if strings.TrimSpace(e.From) == "" {
			return errors.New("email from is required")
		}
		if len(e.To) == 0 {
			return errors.New("email recipient is required")
		}
		for _, a := range append([]string{e.From, e.Username}, e.To...) {
			if strings.ContainsAny(a, "\r\n") {
				return errors.New("email addresses must not contain line breaks")
			}
		}
		for _, a := range e.To {
			if strings.TrimSpace(a) == "" {
				return errors.New("email recipient must not be empty")
			}
		}
		if _, err := mail.ParseAddress(e.From); err != nil {
			return errors.New("email from is not a valid address")
		}
		for _, a := range e.To {
			if _, err := mail.ParseAddress(a); err != nil {
				return fmt.Errorf("email recipient %q is not a valid address", a)
			}
		}
	}
	return nil
}

// ValidateRecipients e-posta alıcı adreslerini denetler (boş liste geçerlidir).
func ValidateRecipients(to []string) error {
	for _, a := range to {
		if strings.ContainsAny(a, "\r\n") {
			return errors.New("email addresses must not contain line breaks")
		}
		if _, err := mail.ParseAddress(a); err != nil {
			return fmt.Errorf("email recipient %q is not a valid address", a)
		}
	}
	return nil
}

func isRule(id string) bool {
	for _, r := range ruleIDs {
		if r == id {
			return true
		}
	}
	return false
}

// FileStore yapılandırmayı Dir/config.json içinde tutar (mod 0600).
type FileStore struct{ Dir string }

func (s FileStore) path() string { return filepath.Join(s.Dir, "config.json") }

// Load dosyayı okur. Dosya yoksa Defaults ve nil; bozuksa Defaults ve hata döner.
// Kayıtlı kurallar varsayılanların üzerine birleştirilir.
func (s FileStore) Load() (Config, error) {
	b, err := os.ReadFile(s.path())
	if errors.Is(err, os.ErrNotExist) {
		return Defaults(), nil
	}
	if err != nil {
		return Defaults(), fmt.Errorf("alerts config read: %w", err)
	}
	stored := Config{}
	if err := json.Unmarshal(b, &stored); err != nil {
		return Defaults(), fmt.Errorf("alerts config corrupt: %w", err)
	}
	cfg := Defaults()
	for id, r := range stored.Rules {
		if isRule(id) {
			cfg.Rules[id] = r
		}
	}
	cfg.Telegram = stored.Telegram
	cfg.Email = stored.Email
	cfg.SearchRules = stored.SearchRules
	cfg.PanelURL = stored.PanelURL
	if stored.Lang != "" {
		cfg.Lang = stored.Lang
	}
	if cfg.Email.Port == 0 {
		cfg.Email.Port = 587
	}
	if cfg.Email.TLS == "" {
		cfg.Email.TLS = "starttls"
	}
	return cfg, nil
}

// Save yapılandırmayı atomik (tmp + rename) ve 0600 olarak yazar.
func (s FileStore) Save(c Config) error {
	b, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	f, err := os.CreateTemp(s.Dir, "config-*.tmp")
	if err != nil {
		return err
	}
	tmp := f.Name()
	ok := false
	defer func() {
		if !ok {
			_ = os.Remove(tmp)
		}
	}()
	if err := f.Chmod(0o600); err != nil {
		_ = f.Close()
		return err
	}
	if _, err := f.Write(b); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Sync(); err != nil {
		_ = f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmp, s.path()); err != nil {
		return err
	}
	ok = true
	return nil
}

// CheckWritable dizinde geçici dosya oluşturabildiğini yoklar (başlangıç denetimi).
func CheckWritable(dir string) error {
	f, err := os.CreateTemp(dir, ".probe-*")
	if err != nil {
		return err
	}
	name := f.Name()
	_ = f.Close()
	return os.Remove(name)
}
