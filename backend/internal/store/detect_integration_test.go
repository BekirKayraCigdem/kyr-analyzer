package store

import (
	"fmt"
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestOutbreakAndServiceQueries(t *testing.T) {
	conn, ctx := migrated(t)
	to := time.Now().UTC().Truncate(time.Hour)
	from := to.Add(-time.Hour)
	ip := netip.MustParseAddr
	var logs []model.Log
	add := func(ts time.Time, l model.Log) {
		l.Ts, l.ReceivedAt, l.DevID = ts, ts, "FG1"
		if !l.SrcIP.IsValid() {
			l.SrcIP = netip.IPv6Unspecified()
		}
		if !l.DstIP.IsValid() {
			l.DstIP = netip.IPv6Unspecified()
		}
		logs = append(logs, l)
	}
	in := from.Add(10 * time.Minute)
	for i := 1; i <= 3; i++ {
		host := ip(fmt.Sprintf("10.0.0.%d", i))
		add(in, model.Log{Type: "utm", Subtype: "virus", Action: "passthrough", Virus: "Solucan", SrcIP: host, DstIP: ip("6.6.6.6")})
		if i < 3 { // iki cihaz yayılma değildir
			add(in, model.Log{Type: "utm", Subtype: "virus", Action: "blocked", Virus: "Tekil", SrcIP: host, DstIP: ip("6.6.6.6")})
		}
		add(in, model.Log{Type: "utm", Subtype: "ips", Action: "detected", Severity: "low", Attack: "Hafif", SrcIP: host, DstIP: ip("6.6.6.6")})
	}
	// RDP denemesi: aynı oturumun açılış ve kapanış kaydı bir sayılır.
	for i := 0; i < 100; i++ {
		for _, act := range []string{"accept", "close"} {
			add(in.Add(time.Duration(i)*time.Second), model.Log{Type: "traffic", Action: act, Proto: 6, SessionID: uint64(i), SrcPort: uint16(40000 + i), SrcIP: ip("4.4.4.4"), DstIP: ip("10.0.0.50"), DstPort: 3389, RcvdByte: 1500, RcvdDelta: 1500, SentDelta: 900})
		}
		add(in, model.Log{Type: "traffic", Action: "close", Proto: 6, SessionID: uint64(i), SrcPort: uint16(i), SrcIP: ip("4.4.4.5"), DstIP: ip("10.0.0.50"), DstPort: 22, RcvdByte: 9_000_000, RcvdDelta: 9_000_000}) // dosya aktarımı
		add(in, model.Log{Type: "traffic", Action: "deny", Proto: 6, SessionID: uint64(i), SrcPort: uint16(i), SrcIP: ip("4.4.4.6"), DstIP: ip("10.0.0.50"), DstPort: 22})
	}
	for d := 2; d < 6; d++ {
		add(to.AddDate(0, 0, -d), model.Log{Type: "traffic", Action: "close", Proto: 6, SrcIP: ip("4.4.4.4"), DstIP: ip("10.0.0.50"), DstPort: 3389, RcvdByte: 900})
	}
	add(in, model.Log{Type: "traffic", Action: "close", Proto: 6, SrcIP: ip("10.0.0.1"), DstIP: ip("7.7.7.20"), DstPort: 443})
	add(in, model.Log{Type: "event", Subtype: "vpn", Action: "tunnel-up", User: "ali", SrcIP: ip("8.8.4.4"), Extra: map[string]string{"remip": "8.8.4.4"}})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)
	if g, err := r.Outbreaks(ctx, from, to, 3); err != nil || len(g) != 1 || g[0].Entity != "Solucan" || g[0].Target != "10.0.0.1, 10.0.0.2, 10.0.0.3" || g[0].Passed != 3 || g[0].Extra != "virus" {
		t.Errorf("Outbreaks: %+v %v", g, err)
	}
	if g, err := r.ServiceGuesses(ctx, from, to, 90); err != nil || len(g) != 1 || g[0].Src != "4.4.4.4" || g[0].Port != 3389 || g[0].Sessions != 100 || g[0].Days < 3 {
		t.Errorf("ServiceGuesses: %+v %v", g, err)
	}
	g, err := r.ContactedNets(ctx, []string{"7.7.7.0/24", "8.8.4.0/24", "9.9.9.0/24"}, from.Add(-24*time.Hour))
	if err != nil || len(g) != 2 || !g["7.7.7.0/24"] || !g["8.8.4.0/24"] {
		t.Errorf("ContactedNets: %v %v", g, err)
	}
}
