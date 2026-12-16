package alerts

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestFileStore_RoundTrip(t *testing.T) {
	s := FileStore{Dir: t.TempDir()}
	c := Defaults()
	c.Rules[RuleDeviceSilent] = Rule{Enabled: false, Threshold: 30}
	c.Telegram = Telegram{Enabled: true, BotToken: "tok", ChatID: "42"}
	c.Email = Email{Enabled: true, Host: "h", Port: 25, From: "a@x", To: []string{"b@x"}, TLS: "none", Password: "pw"}
	if err := s.Save(c); err != nil {
		t.Fatal(err)
	}
	fi, err := os.Stat(filepath.Join(s.Dir, "config.json"))
	if err != nil || fi.Mode().Perm() != 0o600 {
		t.Fatalf("mode = %v err = %v", fi.Mode().Perm(), err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Rules[RuleDeviceSilent] != c.Rules[RuleDeviceSilent] || got.Telegram != c.Telegram || got.Email.Password != "pw" || got.Email.To[0] != "b@x" {
		t.Errorf("got = %+v", got)
	}
	if ents, _ := os.ReadDir(s.Dir); len(ents) != 1 {
		t.Errorf("tmp artığı: %v", ents)
	}
}

func TestFileStore_MissingAndCorrupt(t *testing.T) {
	s := FileStore{Dir: t.TempDir()}
	got, err := s.Load()
	if err != nil || got.Rules[RuleDiskLow].Threshold != 7 {
		t.Fatalf("missing: %+v %v", got, err)
	}
	if err := os.WriteFile(filepath.Join(s.Dir, "config.json"), []byte("{nope"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = s.Load()
	if err == nil || got.Rules[RuleDeviceSilent].Threshold != 10 {
		t.Fatalf("corrupt: %+v %v", got, err)
	}
}

func TestFileStore_MergesNewRuleDefault(t *testing.T) {
	s := FileStore{Dir: t.TempDir()}
	old := `{"rules":{"device_silent":{"enabled":false,"threshold":99},"bogus":{"enabled":true}}}`
	if err := os.WriteFile(filepath.Join(s.Dir, "config.json"), []byte(old), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Rules[RuleDeviceSilent].Threshold != 99 || got.Rules[RuleThreatSpike].Threshold != 100 || !got.Rules[RuleCollectorDown].Enabled {
		t.Errorf("merge: %+v", got.Rules)
	}
	if _, ok := got.Rules["bogus"]; ok {
		t.Error("bilinmeyen kural taşındı")
	}
	if got.Email.Port != 587 || got.Email.TLS != "starttls" {
		t.Errorf("email varsayılanı: %+v", got.Email)
	}
}

func TestValidate(t *testing.T) {
	if err := Defaults().Validate(); err != nil {
		t.Fatalf("defaults: %v", err)
	}
	cases := []struct {
		name string
		mod  func(*Config)
		want string
	}{
		{"silent0", func(c *Config) { c.Rules[RuleDeviceSilent] = Rule{Threshold: 0} }, "device_silent threshold must be 1-1440"},
		{"silent1441", func(c *Config) { c.Rules[RuleDeviceSilent] = Rule{Threshold: 1441} }, "device_silent threshold must be 1-1440"},
		{"disk366", func(c *Config) { c.Rules[RuleDiskLow] = Rule{Threshold: 366} }, "disk_low threshold must be 1-365"},
		{"threat0", func(c *Config) { c.Rules[RuleThreatSpike] = Rule{Threshold: 0} }, "threat_spike threshold must be 1-1000000"},
		{"unknownrule", func(c *Config) { c.Rules["x"] = Rule{} }, "unknown rule"},
		{"tgtoken", func(c *Config) { c.Telegram = Telegram{Enabled: true, ChatID: "1"} }, "telegram bot token"},
		{"tgchat", func(c *Config) { c.Telegram = Telegram{Enabled: true, BotToken: "t"} }, "telegram chat id"},
		{"mailhost", func(c *Config) { c.Email = Email{Enabled: true, Port: 25, TLS: "none", From: "a", To: []string{"b"}} }, "email host"},
		{"mailport", func(c *Config) {
			c.Email = Email{Enabled: true, Host: "h", Port: 0, TLS: "none", From: "a", To: []string{"b"}}
		}, "email port"},
		{"mailtls", func(c *Config) {
			c.Email = Email{Enabled: true, Host: "h", Port: 25, TLS: "ssl", From: "a", To: []string{"b"}}
		}, "email tls"},
		{"mailto", func(c *Config) { c.Email = Email{Enabled: true, Host: "h", Port: 25, TLS: "none", From: "a"} }, "email recipient"},
		{"mailcrlf", func(c *Config) {
			c.Email = Email{Enabled: true, Host: "h", Port: 25, TLS: "none", From: "a\r\nBcc: x", To: []string{"b"}}
		}, "line breaks"},
	}
	for _, tc := range cases {
		c := Defaults()
		tc.mod(&c)
		err := c.Validate()
		if err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", tc.name, err, tc.want)
		}
	}
	c := Defaults()
	c.Rules[RuleDeviceSilent] = Rule{Threshold: 1440}
	c.Rules[RuleThreatSpike] = Rule{Threshold: 1_000_000}
	if err := c.Validate(); err != nil {
		t.Errorf("sınır değerler: %v", err)
	}
	// Kapalı kanal doğrulanmaz.
	c.Telegram = Telegram{Enabled: false}
	if err := c.Validate(); err != nil {
		t.Errorf("kapalı kanal: %v", err)
	}
}

func TestCheckWritable(t *testing.T) {
	if err := CheckWritable(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	if err := CheckWritable(t.TempDir() + "/missing"); err == nil {
		t.Fatal("olmayan dizin hata vermeli")
	}
}
