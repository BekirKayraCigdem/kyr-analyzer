package config

import (
	"strings"
	"testing"
	"time"
)

func TestLoad_Defaults(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.UDPAddr != ":5514" || c.TCPAddr != ":5514" || c.TCPReliableAddr != ":5601" || c.UDPReadBuffer != 16777216 {
		t.Errorf("syslog varsayilanlari: %+v", c)
	}
	if c.ClickHouseAddr != "clickhouse:9000" || c.ClickHouseDB != "kyr" || c.ClickHouseUser != "kyr" || c.ClickHousePassword != "pw" {
		t.Errorf("clickhouse varsayilanlari: %+v", c)
	}
	if c.DefaultTZ.String() != "Europe/Istanbul" {
		t.Errorf("tz: %v", c.DefaultTZ)
	}
	if c.BatchMaxRows != 10000 || c.BatchMaxWait != time.Second || c.QueueSize != 100000 {
		t.Errorf("batch: %+v", c)
	}
	if c.SpoolDir != "/data/spool" || c.SpoolMaxBytes != 5368709120 || c.StatsInterval != 10*time.Second {
		t.Errorf("spool/stats: %+v", c)
	}
}

func TestLoad_MissingPassword(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "")
	if _, err := Load(); err == nil {
		t.Fatal("hata bekleniyordu")
	}
}

func TestLoad_BadDuration(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_BATCH_MAX_WAIT", "abc")
	if _, err := Load(); err == nil {
		t.Fatal("hata bekleniyordu")
	}
}

func TestLoad_BadTZ(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("DEVICE_DEFAULT_TZ", "Mars/Olympus")
	if _, err := Load(); err == nil {
		t.Fatal("hata bekleniyordu")
	}
}

func TestLoad_BadInt(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_QUEUE_SIZE", "0")
	if _, err := Load(); err == nil {
		t.Fatal("hata bekleniyordu")
	}
}

func TestLoadAPI_Defaults(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_ADMIN_PASSWORD_HASH", "$2a$12$abcdefghijklmnopqrstuv")
	c, err := LoadAPI()
	if err != nil {
		t.Fatal(err)
	}
	if c.Addr != ":8080" || c.AdminUser != "admin" || c.SessionTTL != 168*time.Hour || c.QueryTimeout != 15*time.Second {
		t.Errorf("api varsayilanlari: %+v", c)
	}
	if c.CookieSecure {
		t.Error("CookieSecure varsayilan false olmali")
	}
	if c.AgentDir != "/data/agent" {
		t.Errorf("AgentDir = %q", c.AgentDir)
	}
	if c.GeoIPDir != "/data/geoip" {
		t.Errorf("GeoIPDir = %q", c.GeoIPDir)
	}
	if c.ClickHouseAddr != "clickhouse:9000" || c.ClickHouseDB != "kyr" || c.ClickHouseUser != "kyr" || c.ClickHousePassword != "pw" {
		t.Errorf("clickhouse varsayilanlari: %+v", c)
	}
	if c.AdminPasswordHash != "$2a$12$abcdefghijklmnopqrstuv" {
		t.Errorf("hash: %q", c.AdminPasswordHash)
	}
}

func TestLoadAPI_MissingHash(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_ADMIN_PASSWORD_HASH", "")
	_, err := LoadAPI()
	if err == nil || !strings.Contains(err.Error(), "KYR_ADMIN_PASSWORD_HASH") {
		t.Fatalf("hata KYR_ADMIN_PASSWORD_HASH icermeli: %v", err)
	}
}

func TestLoadAPI_BadHash(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_ADMIN_PASSWORD_HASH", "plain")
	if _, err := LoadAPI(); err == nil {
		t.Fatal("hata bekleniyordu")
	}
}

func TestLoadAPI_CookieSecureAndBadValues(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_ADMIN_PASSWORD_HASH", "$2a$12$x")
	t.Setenv("KYR_COOKIE_SECURE", "true")
	c, err := LoadAPI()
	if err != nil || !c.CookieSecure {
		t.Fatalf("secure=true: %v %+v", err, c)
	}
	t.Setenv("KYR_COOKIE_SECURE", "evet")
	if _, err := LoadAPI(); err == nil {
		t.Fatal("gecersiz KYR_COOKIE_SECURE icin hata bekleniyordu")
	}
	t.Setenv("KYR_COOKIE_SECURE", "")
	t.Setenv("KYR_SESSION_TTL", "abc")
	if _, err := LoadAPI(); err == nil {
		t.Fatal("gecersiz KYR_SESSION_TTL icin hata bekleniyordu")
	}
}

func TestLoadAPI_QueryTimeoutLimit(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_ADMIN_PASSWORD_HASH", "$2a$12$x")
	t.Setenv("KYR_QUERY_TIMEOUT", "54s")
	if c, err := LoadAPI(); err != nil || c.QueryTimeout != 54*time.Second {
		t.Fatalf("54s kabul edilmeli: %v %+v", err, c)
	}
	for _, v := range []string{"55s", "90s"} {
		t.Setenv("KYR_QUERY_TIMEOUT", v)
		_, err := LoadAPI()
		if err == nil || !strings.Contains(err.Error(), "KYR_QUERY_TIMEOUT") {
			t.Errorf("%s için KYR_QUERY_TIMEOUT hatası bekleniyordu: %v", v, err)
		}
	}
}

func TestCookieSecureDerivation(t *testing.T) {
	t.Setenv("CLICKHOUSE_PASSWORD", "pw")
	t.Setenv("KYR_ADMIN_PASSWORD_HASH", "$2a$12$x")
	cases := []struct {
		secure, mode string
		want         bool
	}{
		{"", "", false},
		{"", "off", false},
		{"", "internal", true},
		{"", "acme", true},
		{"false", "acme", false},
		{"true", "off", true},
	}
	for _, tc := range cases {
		t.Setenv("KYR_COOKIE_SECURE", tc.secure)
		t.Setenv("KYR_TLS_MODE", tc.mode)
		c, err := LoadAPI()
		if err != nil {
			t.Fatalf("%+v: %v", tc, err)
		}
		if c.CookieSecure != tc.want {
			t.Errorf("secure=%q mode=%q: CookieSecure=%v, beklenen %v", tc.secure, tc.mode, c.CookieSecure, tc.want)
		}
	}
}
