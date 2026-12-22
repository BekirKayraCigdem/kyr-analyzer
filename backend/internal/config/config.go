// Package config collector ayarlarını ortam değişkenlerinden okur.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config collector'ın tüm ayarlarıdır.
type Config struct {
	UDPAddr, TCPAddr, TCPReliableAddr string
	UDPReadBuffer                     int

	ClickHouseAddr, ClickHouseDB, ClickHouseUser, ClickHousePassword string

	DefaultTZ *time.Location

	BatchMaxRows  int
	BatchMaxWait  time.Duration
	QueueSize     int
	SpoolDir      string
	SpoolMaxBytes int64
	StatsInterval time.Duration
}

func str(key, def string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return def
}

// envReader ortam değişkenlerini okur ve geçersiz değerleri biriktirir.
type envReader struct{ errs []error }

func (e *envReader) num(key string, def int64) int64 {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	n, err := strconv.ParseInt(v, 10, 64)
	if err != nil || n <= 0 {
		e.errs = append(e.errs, fmt.Errorf("%s: geçersiz değer %q", key, v))
		return def
	}
	return n
}

func (e *envReader) dur(key string, def time.Duration) time.Duration {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	d, err := time.ParseDuration(v)
	if err != nil || d <= 0 {
		e.errs = append(e.errs, fmt.Errorf("%s: geçersiz süre %q", key, v))
		return def
	}
	return d
}

func (e *envReader) boolean(key string, def bool) bool {
	v := os.Getenv(key)
	if v == "" {
		return def
	}
	b, err := strconv.ParseBool(v)
	if err != nil {
		e.errs = append(e.errs, fmt.Errorf("%s: geçersiz değer %q", key, v))
		return def
	}
	return b
}

// Load ortam değişkenlerinden Config üretir; geçersiz değer veya eksik parola hatadır.
func Load() (Config, error) {
	env := &envReader{}
	num, dur := env.num, env.dur

	c := Config{
		UDPAddr:            str("KYR_UDP_ADDR", ":5514"),
		TCPAddr:            str("KYR_TCP_ADDR", ":5514"),
		TCPReliableAddr:    str("KYR_TCP_RELIABLE_ADDR", ":5601"),
		UDPReadBuffer:      int(num("KYR_UDP_READ_BUFFER", 16777216)),
		ClickHouseAddr:     str("CLICKHOUSE_ADDR", "clickhouse:9000"),
		ClickHouseDB:       str("CLICKHOUSE_DB", "kyr"),
		ClickHouseUser:     str("CLICKHOUSE_USER", "kyr"),
		ClickHousePassword: os.Getenv("CLICKHOUSE_PASSWORD"),
		BatchMaxRows:       int(num("KYR_BATCH_MAX_ROWS", 10000)),
		BatchMaxWait:       dur("KYR_BATCH_MAX_WAIT", time.Second),
		QueueSize:          int(num("KYR_QUEUE_SIZE", 100000)),
		SpoolDir:           str("KYR_SPOOL_DIR", "/data/spool"),
		SpoolMaxBytes:      num("KYR_SPOOL_MAX_BYTES", 5368709120),
		StatsInterval:      dur("KYR_STATS_INTERVAL", 10*time.Second),
	}
	if c.ClickHousePassword == "" {
		env.errs = append(env.errs, errors.New("CLICKHOUSE_PASSWORD zorunlu"))
	}
	tz := str("DEVICE_DEFAULT_TZ", "Europe/Istanbul")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		env.errs = append(env.errs, fmt.Errorf("DEVICE_DEFAULT_TZ: %w", err))
	}
	c.DefaultTZ = loc
	if len(env.errs) > 0 {
		return Config{}, errors.Join(env.errs...)
	}
	return c, nil
}

// MaxQueryTimeout KYR_QUERY_TIMEOUT için (hariç) üst sınırdır.
const MaxQueryTimeout = 55 * time.Second

// APIConfig REST API sunucusunun ayarlarıdır.
type APIConfig struct {
	ReportTZ string // rapor saatleri ve zamanlama (collector ile aynı değişken)
	Addr     string

	ClickHouseAddr, ClickHouseDB, ClickHouseUser, ClickHousePassword string

	AdminUser         string
	AdminPasswordHash string
	SessionTTL        time.Duration
	CookieSecure      bool
	QueryTimeout      time.Duration
	AgentDir          string // host ajanı dizini (status.json, requests/, jobs/, exports/)
	GeoIPDir          string // DB-IP dosyaları ve state.json
	AlertsDir         string // uyarı yapılandırması (config.json, 0600)
}

// tlsEnabled KYR_TLS_MODE değerinin TLS sonlandırdığını (internal, acme) söyler.
func tlsEnabled(mode string) bool { return mode == "internal" || mode == "acme" }

// LoadAPI ortam değişkenlerinden APIConfig üretir; geçersiz değer, eksik
// ClickHouse parolası veya eksik/bcrypt olmayan yönetici hash'i hatadır.
func LoadAPI() (APIConfig, error) {
	env := &envReader{}
	c := APIConfig{
		Addr:               str("KYR_API_ADDR", ":8080"),
		ClickHouseAddr:     str("CLICKHOUSE_ADDR", "clickhouse:9000"),
		ClickHouseDB:       str("CLICKHOUSE_DB", "kyr"),
		ClickHouseUser:     str("CLICKHOUSE_USER", "kyr"),
		ClickHousePassword: os.Getenv("CLICKHOUSE_PASSWORD"),
		AdminUser:          str("KYR_ADMIN_USER", "admin"),
		AdminPasswordHash:  os.Getenv("KYR_ADMIN_PASSWORD_HASH"),
		SessionTTL:         env.dur("KYR_SESSION_TTL", 168*time.Hour),
		// KYR_COOKIE_SECURE verilmişse ona uyulur; verilmemişse TLS açıkken (internal/acme) Secure.
		CookieSecure: env.boolean("KYR_COOKIE_SECURE", tlsEnabled(os.Getenv("KYR_TLS_MODE"))),
		QueryTimeout: env.dur("KYR_QUERY_TIMEOUT", 15*time.Second),
		AgentDir:     str("KYR_AGENT_DIR", "/data/agent"),
		GeoIPDir:     str("KYR_GEOIP_DIR", "/data/geoip"),
		AlertsDir:    str("KYR_ALERTS_DIR", "/data/alerts"),
		ReportTZ:     str("DEVICE_DEFAULT_TZ", "Europe/Istanbul"),
	}
	if c.ClickHousePassword == "" {
		env.errs = append(env.errs, errors.New("CLICKHOUSE_PASSWORD zorunlu"))
	}
	if c.AdminPasswordHash == "" {
		env.errs = append(env.errs, errors.New("KYR_ADMIN_PASSWORD_HASH zorunlu"))
	} else if !strings.HasPrefix(c.AdminPasswordHash, "$2") {
		env.errs = append(env.errs, errors.New("KYR_ADMIN_PASSWORD_HASH: bcrypt hash'i ($2 ile başlamalı) olmalı"))
	}
	// HTTP WriteTimeout 60 sn; sorgu zaman aşımı bunu aşarsa istemci JSON 504 yerine kopan bağlantı görür.
	if c.QueryTimeout >= MaxQueryTimeout {
		env.errs = append(env.errs, fmt.Errorf("KYR_QUERY_TIMEOUT: %s'den küçük olmalı", MaxQueryTimeout))
	}
	if len(env.errs) > 0 {
		return APIConfig{}, errors.Join(env.errs...)
	}
	return c, nil
}
