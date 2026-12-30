package store

import (
	"fmt"
	"net/netip"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/parser"
	"kyr-analyzer/backend/internal/query"
)

// Palo Alto satırları FortiGate ile aynı sorgulardan, özetlerden ve anomali kurallarından geçmeli.
func TestPaloAltoQueries(t *testing.T) {
	conn, ctx := migrated(t)
	to := time.Now().UTC().Truncate(time.Hour)
	from := to.Add(-time.Hour)
	at := from.Add(10 * time.Minute)
	var logs []model.Log
	add := func(kind, sub string, n int, set map[int]string) {
		f := make([]string, n)
		f[0], f[1], f[2], f[3], f[4], f[6] = "1", at.Format("2006/01/02 15:04:05"), "0128", kind, sub, at.Format("2006/01/02 15:04:05")
		for i, v := range set {
			f[i] = v
		}
		l := parser.Parse(model.Message{Data: []byte("<14>Dec 1 00:00:00 PA " + strings.Join(f, ",")), Source: netip.MustParseAddr("192.0.2.9"), Received: to, Transport: "tcp"}, time.UTC)
		if l.Type == "unparsed" || !l.Ts.Equal(at) {
			t.Fatalf("%s/%s ayrıştırılamadı: %+v", kind, sub, l)
		}
		logs = append(logs, l)
	}
	session := func(src, dst, port, action string, more map[int]string) map[int]string {
		m := map[int]string{7: src, 8: dst, 12: `corp\ayse`, 14: "ssl", 15: "vsys1", 25: port, 29: "tcp", 30: action, 32: "100", 33: "900", 46: "tcp-fin", 52: "PA", 59: "PA"}
		for k, v := range more {
			m[k] = v
		}
		return m
	}
	add("TRAFFIC", "start", 110, session("10.0.0.5", "8.8.8.8", "443", "allow", nil))
	add("TRAFFIC", "end", 110, session("10.0.0.5", "8.8.8.8", "443", "allow", nil))
	add("TRAFFIC", "deny", 110, session("10.0.0.5", "8.8.8.8", "443", "reset-both", map[int]string{32: "0", 33: "0"}))
	for i := range 25 {
		add("TRAFFIC", "drop", 110, session("203.0.113.7", "10.0.0.1", fmt.Sprint(100+i), "drop", map[int]string{32: "0", 33: "0"}))
	}
	for _, act := range []string{"alert", "block-url"} {
		add("THREAT", "url", 125, session("10.0.0.5", "8.8.8.8", "443", act, map[int]string{31: "www.site.com/a", 32: "(9999)", 33: "news", 34: "informational"}))
	}
	add("THREAT", "vulnerability", 120, session("203.0.113.7", "10.0.0.1", "443", "alert", map[int]string{31: "", 32: "Log4j(1)", 33: "any", 34: "critical"}))
	add("THREAT", "file", 120, session("10.0.0.5", "8.8.8.8", "443", "alert", map[int]string{31: "a.pdf", 32: "PDF(2)", 33: "any", 34: "low"}))
	add("THREAT", "spyware", 120, session("10.0.0.6", "8.8.8.8", "53", "sinkhole", map[int]string{31: "", 32: "Suspicious DNS Query (generic:kotu.com)(3)", 33: "any", 34: "high", 69: "dns-c2"}))
	for range 3 {
		add("SYSTEM", "auth", 26, map[int]string{8: "auth-fail", 13: "medium", 14: "failed authentication for user 'admin'.  Reason: x. From: 192.0.2.50.", 22: "PA"})
		add("GLOBALPROTECT", "0", 50, map[int]string{8: "gateway-auth", 12: "veli", 15: "192.0.2.51", 28: "failure", 47: "PA"})
	}
	add("SYSTEM", "general", 26, map[int]string{8: "general", 13: "informational", 14: "User admin logged in via Web from 10.0.0.9 using https", 22: "PA"})
	add("CONFIG", "0", 28, map[int]string{7: "10.0.0.9", 9: "delete", 10: "admin", 11: "Web", 12: "Succeeded", 13: "vsys vsys1 rulebase security rules Kural", 14: "5", 21: "PA"})

	w := NewWriter(conn)
	if err := w.InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	if err := w.UpsertDevices(ctx, []model.Device{{DevID: "0128", DevName: "PA", Vendor: model.VendorPaloAlto, FirstSeen: from, LastSeen: to}, {DevID: "FG1", FirstSeen: from, LastSeen: from}}); err != nil {
		t.Fatal(err)
	}
	r := NewReader(conn)

	devs, err := r.Devices(ctx, to)
	if err != nil || len(devs) != 2 || devs[0].Vendor != model.VendorPaloAlto || devs[1].Vendor != model.VendorFortinet || devs[0].Logs24h != uint64(len(logs)) {
		t.Errorf("Devices: %+v %v", devs, err)
	}
	if m, err := w.LoadDevices(ctx); err != nil || m["0128"].Vendor != model.VendorPaloAlto {
		t.Errorf("LoadDevices: %+v %v", m, err)
	}

	f := query.Filter{From: from, To: to}
	for _, src := range []query.Source{query.Raw, query.Hour} {
		s, err := r.Summary(ctx, f, src)
		// 28 trafik kaydının biri "start": oturum ve bayt bir kez sayılır. İzinli dosya aktarımı tehdit değildir.
		if err != nil || s.SentBytes != 100 || s.RcvdBytes != 900 || s.Threats != 3 || s.Attacks != 2 || s.Logs != uint64(len(logs)) || s.Sessions != uint64(len(logs)-1) {
			t.Errorf("Summary(%v): %+v %v", src, s, err)
		}
	}
	if g, err := r.PortScans(ctx, from, to, 20); err != nil || len(g) != 1 || g[0].Src != "203.0.113.7" || g[0].Distinct != 25 {
		t.Errorf("PortScans: %+v %v", g, err)
	}
	if g, err := r.LoginFails(ctx, from, to, 3); err != nil || len(g) != 2 || g[0].Fails != 3 || g[1].Fails != 3 {
		t.Errorf("LoginFails: %+v %v", g, err)
	}
	if g, err := r.NewAdminSources(ctx, from.Add(-24*time.Hour), from, to); err != nil || len(g) != 1 || g[0].Value != "10.0.0.9" {
		t.Errorf("NewAdminSources: %+v %v", g, err)
	}
	if g, err := r.Compromised(ctx, from, to); err != nil || len(g) != 1 || g[0].Entity != "10.0.0.6" {
		t.Errorf("Compromised: %+v %v", g, err)
	}
	if g, err := r.UnblockedThreats(ctx, from, to); err != nil || len(g) != 1 || g[0].Entity != "Log4j" {
		t.Errorf("UnblockedThreats: %+v %v", g, err)
	}
	if g, err := r.ConfigChanges(ctx, from, to); err != nil || len(g) != 1 || g[0].Entity != "firewall.policy" || g[0].Passed != 1 {
		t.Errorf("ConfigChanges: %+v %v", g, err)
	}
	if g, err := r.WebURLs(ctx, WebQuery{F: f}, 10); err != nil || len(g) != 1 || g[0].URL != "www.site.com/a" || g[0].Count != 2 || g[0].Blocked != 1 {
		t.Errorf("WebURLs: %+v %v", g, err)
	}
	if g, err := r.WebPeople(ctx, f, 10); err != nil || len(g) == 0 || g[0].Key != "ayse" || g[0].Sent != 100 {
		t.Errorf("WebPeople: %+v %v", g, err)
	}
}
