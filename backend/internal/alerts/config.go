// Package alerts uyarı kurallarını, bildirim kanallarını ve değerlendiriciyi içerir.
package alerts

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/mail"
	"os"
	"path/filepath"
	"strings"
)

// Kural kimlikleri.
const (
	RuleDeviceSilent  = "device_silent"
	RuleCollectorDown = "collector_down"
	RuleDiskLow       = "disk_low"
	RuleThreatSpike   = "threat_spike"
	RuleUnknownSender = "unknown_sender"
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
}

// bound eşik sınırlarıdır; eşiksiz kurallar burada yoktur.
var bounds = map[string][2]int{
	RuleDeviceSilent: {1, 1440},
	RuleDiskLow:      {1, 365},
	RuleThreatSpike:  {1, 1_000_000},
}

// ruleIDs kuralların sabit sırasıdır.
var ruleIDs = []string{RuleDeviceSilent, RuleCollectorDown, RuleDiskLow, RuleThreatSpike, RuleUnknownSender}

// Defaults varsayılan yapılandırmayı verir.
func Defaults() Config {
	return Config{
		Rules: map[string]Rule{
			RuleDeviceSilent:  {Enabled: true, Threshold: 10},
			RuleCollectorDown: {Enabled: true},
			RuleDiskLow:       {Enabled: true, Threshold: 7},
			RuleThreatSpike:   {Enabled: false, Threshold: 100},
			RuleUnknownSender: {Enabled: false},
		},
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
