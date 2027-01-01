package store

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
)

func TestDeniedPorts(t *testing.T) {
	conn, ctx := migrated(t)
	now := time.Now().UTC().Truncate(time.Second)
	var logs []model.Log
	add := func(n int, dev, action string, port uint16, src string) {
		for range n {
			ts := now.Add(-time.Minute)
			logs = append(logs, model.Log{Ts: ts, ReceivedAt: ts, DevID: dev, Type: "traffic", Subtype: "forward", Action: action, DstPort: port, SrcIP: netip.MustParseAddr(src),
				Service: fmt.Sprintf("tcp/%d", port), Raw: "x", SessionID: uint64(len(logs) + 1)})
		}
	}
	add(3, "FG1", "deny", 445, "198.51.100.1")
	add(1, "FG1", "deny", 445, "198.51.100.2")
	add(2, "FG1", "deny", 22, "198.51.100.3")
	add(1, "FG1", "deny", 23, "198.51.100.3")
	add(9, "FG1", "accept", 443, "198.51.100.3") // engellenmemiş
	add(9, "FG2", "deny", 3389, "198.51.100.3")  // başka cihaz
	add(9, "FG1", "deny", 0, "198.51.100.3")     // portsuz
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	l, err := NewReader(conn).DeniedPorts(ctx, query.Filter{From: now.Add(-time.Hour), To: now, Devids: []string{"FG1"}}, 2)
	if err != nil || len(l) != 2 {
		t.Fatalf("portlar = %+v %v", l, err)
	}
	if l[0] != (PortRow{Port: 445, Service: "tcp/445", Top: "198.51.100.1", Count: 4, Sources: 2}) || l[1].Port != 22 || l[1].Count != 2 {
		t.Errorf("portlar = %+v", l)
	}
}
