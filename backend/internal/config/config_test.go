package config

import (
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
