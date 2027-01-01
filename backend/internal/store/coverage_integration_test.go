package store

import (
	"fmt"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestCoverage(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Hour)
	var logs []model.Log
	add := func(dev, typ, sub, act string, ago time.Duration) {
		logs = append(logs, model.Log{Ts: now.Add(-ago), ReceivedAt: now, DevID: dev, Type: typ, Subtype: sub, Action: act})
	}
	add("PA", "traffic", "forward", "accept", time.Hour)
	add("PA", "traffic", "forward", "deny", 2*time.Hour)
	add("PA", "event", "user", "auth-fail", time.Hour) // hiçbir aileye girmez
	add("PA", "utm", "ips", "dropped", 200*time.Hour)  // aralık dışı
	add("FG", "utm", "virus", "blocked", time.Hour)
	add("FG", "utm", "webfilter", "passthrough", time.Hour)
	add("FG", "utm", "dns", "pass", time.Hour)
	add("FG", "event", "vpn", "tunnel-up", time.Hour)
	add("FG", "event", "system", "login", time.Hour)
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	list, err := NewReader(conn).Coverage(ctx, now.Add(-7*24*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, c := range list {
		got += fmt.Sprintf("%s/%s=%d@%d ", c.Devid, c.Family, c.Count, int(now.Sub(c.Last).Hours()))
	}
	if want := "FG/dns=1@1 FG/system=1@1 FG/threat=1@1 FG/vpn=1@1 FG/web=1@1 PA/denied=1@2 PA/traffic=2@1 "; got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
}
