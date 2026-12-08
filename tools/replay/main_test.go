package main

import (
	"strings"
	"testing"
	"time"
)

func TestRewrite(t *testing.T) {
	line := `<188>date=2026-12-08 time=16:05:11 devname="FortiGate-60F" devid="FGT60FTK2109B4C6" eventtime=1796735111096445000 tz="+0300" logid="0000000011" type="traffic" msg="Connection Failed"`
	now := time.Unix(1800000000, 123456789)
	got := string(rewrite([]byte(line), "FGTREPLAY0000001", now))
	want := strings.NewReplacer(
		`devid="FGT60FTK2109B4C6"`, `devid="FGTREPLAY0000001"`,
		`eventtime=1796735111096445000`, `eventtime=1800000000123456789`,
	).Replace(line)
	if got != want {
		t.Fatalf("got  %s\nwant %s", got, want)
	}
}
