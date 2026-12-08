// Package config collector ayarlarını ortam değişkenlerinden okur.
package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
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

// Load ortam değişkenlerinden Config üretir; geçersiz değer veya eksik parola hatadır.
func Load() (Config, error) {
	var errs []error
	num := func(key string, def int64) int64 {
		v := os.Getenv(key)
		if v == "" {
			return def
		}
		n, err := strconv.ParseInt(v, 10, 64)
		if err != nil || n <= 0 {
			errs = append(errs, fmt.Errorf("%s: geçersiz değer %q", key, v))
			return def
		}
		return n
	}
	dur := func(key string, def time.Duration) time.Duration {
		v := os.Getenv(key)
		if v == "" {
			return def
		}
		d, err := time.ParseDuration(v)
		if err != nil || d <= 0 {
			errs = append(errs, fmt.Errorf("%s: geçersiz süre %q", key, v))
			return def
		}
		return d
	}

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
		errs = append(errs, errors.New("CLICKHOUSE_PASSWORD zorunlu"))
	}
	tz := str("DEVICE_DEFAULT_TZ", "Europe/Istanbul")
	loc, err := time.LoadLocation(tz)
	if err != nil {
		errs = append(errs, fmt.Errorf("DEVICE_DEFAULT_TZ: %w", err))
	}
	c.DefaultTZ = loc
	if len(errs) > 0 {
		return Config{}, errors.Join(errs...)
	}
	return c, nil
}
