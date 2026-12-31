package store

import (
	"net/netip"
	"slices"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/migrations"
)

func TestPolicies(t *testing.T) {
	conn, ctx := migrated(t)
	r := NewReader(conn)
	now := time.Now().UTC().Truncate(time.Hour)
	var logs []model.Log
	add := func(daysAgo int, l model.Log) {
		l.Ts = now.AddDate(0, 0, -daysAgo).Add(time.Duration(len(logs)) * time.Millisecond)
		l.ReceivedAt, l.Raw, l.SessionID = l.Ts, "x", uint64(len(logs)+1)
		if l.DevID == "" {
			l.DevID, l.VD = "FG1", "root"
		}
		if l.Type == "" {
			l.Type, l.Subtype = "traffic", "forward"
		}
		if !l.SrcIP.IsValid() {
			l.SrcIP = netip.MustParseAddr("10.0.0.1")
		}
		l.DstIP = netip.MustParseAddr("8.8.8.8")
		logs = append(logs, l)
	}
	add(60, model.Log{PolicyID: 7, PolicyName: "eski", Action: "close", DstPort: 21, Proto: 6, Service: "FTP"})
	add(20, model.Log{PolicyID: 5, PolicyName: "ad1", Action: "close", DstPort: 443, Proto: 6, Service: "HTTPS", SrcIntf: "lan", DstIntf: "wan", SentByte: 9, SentDelta: 9})
	add(1, model.Log{PolicyID: 5, PolicyName: "ad2", Action: "close", DstPort: 443, Proto: 6, Service: "HTTPS", SrcIP: netip.MustParseAddr("10.0.0.2")})
	add(1, model.Log{PolicyID: 5, PolicyName: "ad2", Action: "accept", LogID: "0000000020", DstPort: 53, Proto: 17, Service: "DNS"}) // ara log: oturum sayılmaz
	add(1, model.Log{PolicyID: 9, Action: "deny", DstPort: 22, Proto: 6})
	add(2, model.Log{PolicyID: 8, Type: "utm", Subtype: "webfilter", Action: "blocked", DstPort: 443}) // yalnız güvenlik kaydı
	add(1, model.Log{PolicyID: 3, Extra: map[string]string{"policytype": "proxy-policy"}, Action: "close", DstPort: 8080, Proto: 6})
	for _, l := range []model.Log{ // kural sayılmayanlar
		{PolicyID: 0, Action: "deny"}, {PolicyID: 1, Type: "traffic", Subtype: "local", Action: "deny"}, {PolicyID: 2, Type: "utm", Subtype: "anomaly", Action: "drop"},
		{PolicyID: 4, Type: "traffic", Subtype: "forward", Extra: map[string]string{"policytype": "local-in-policy"}}, {PolicyName: "interzone-default", Action: "deny"},
	} {
		add(1, l)
	}
	const uuid = "0f5b3c1e-0000-4000-8000-000000000001"
	add(9, model.Log{DevID: "PA1", VD: "vsys1", PolicyName: "web", PolUUID: uuid, Action: "accept", DstPort: 443, Proto: 6})
	add(1, model.Log{DevID: "PA1", VD: "vsys1", PolicyName: "web-yeni", PolUUID: uuid, Action: "accept", DstPort: 443, Proto: 6})
	if err := NewWriter(conn).InsertLogs(ctx, logs); err != nil {
		t.Fatal(err)
	}
	check := func(when string) {
		t.Helper()
		l, err := r.Policies(ctx, now.AddDate(0, 0, -30), now.Add(time.Hour), nil)
		if err != nil {
			t.Fatal(err)
		}
		by := map[string]Policy{}
		var keys []string
		for _, p := range l {
			by[p.Key] = p
			keys = append(keys, p.Key)
		}
		if !slices.Equal(keys, []string{"5", "7", "8", "9", "proxy-policy:3", uuid}) {
			t.Fatalf("%s: kurallar = %v", when, keys)
		}
		if p := by["5"]; p.Name != "ad2" || p.ID != 5 || p.Sessions != 2 || p.Days != 2 || p.Srcs != 2 || p.Dsts != 1 || p.Ports != 2 || p.Sent != 9 ||
			!slices.Equal(p.Services, []string{"DNS", "HTTPS"}) || !slices.Equal(p.SrcIfs, []string{"lan"}) || p.Blocked != 0 {
			t.Errorf("%s: 5 = %+v", when, p)
		}
		if p := by["7"]; p.Sessions != 0 || p.Name != "eski" || now.Sub(p.Last) < 59*24*time.Hour || len(p.Services) != 0 {
			t.Errorf("%s: 7 = %+v", when, p)
		}
		if p := by["8"]; p.Sessions != 0 || p.Srcs != 0 || now.Sub(p.Last) > 49*time.Hour {
			t.Errorf("%s: 8 = %+v", when, p)
		}
		if p := by["9"]; p.Blocked != 1 || p.Sessions != 1 {
			t.Errorf("%s: 9 = %+v", when, p)
		}
		if p := by[uuid]; p.Name != "web-yeni" || p.ID != 0 || p.Sessions != 2 || now.Sub(p.First) < 8*24*time.Hour {
			t.Errorf("%s: palo alto = %+v", when, p)
		}
	}
	check("canlı")
	// Sayfadaki kullanım listeleri /api/stats/top'tan gelir.
	f := query.Filter{From: now.AddDate(0, 0, -30), To: now.Add(time.Hour), Fields: []query.FieldCond{{Field: "policyid", Values: []string{"5"}}}}
	if l, err := r.Top(ctx, f, query.Raw, "service", "sessions", 8); err != nil || len(l) != 2 || l[0].Key != "HTTPS" || l[0].Sessions != 2 {
		t.Errorf("servisler = %+v %v", l, err)
	}
	if _, err := r.Top(ctx, f, query.Hour, "service", "sessions", 8); err == nil {
		t.Error("özetten servis kabul edildi")
	}
	if l, err := r.Policies(ctx, now.AddDate(0, 0, -30), now.Add(time.Hour), []string{"PA1"}); err != nil || len(l) != 1 {
		t.Errorf("cihaz süzgeci = %+v %v", l, err)
	}
	// Migration mevcut logları da özetler ve yeniden çalışınca sayılar katlanmaz.
	if err := conn.Exec(ctx, "ALTER TABLE schema_migrations DELETE WHERE version = '0034_policies.sql' SETTINGS mutations_sync = 1"); err != nil {
		t.Fatal(err)
	}
	if a, err := Migrate(ctx, conn, migrations.FS); err != nil || len(a) != 1 {
		t.Fatalf("yeniden migration = %v %v", a, err)
	}
	check("geriye dönük")
}

func TestPolicyMarks(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewPolicyMarkStore(conn)
	m := PolicyMark{Devid: "FG1", VD: "root", Key: "5", Finding: "unused", By: "ali", At: time.Now().UTC().Truncate(time.Millisecond)}
	if err := s.Put(ctx, m); err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(ctx); err != nil || len(l) != 1 || l[0] != m {
		t.Fatalf("işaret = %+v %v", l, err)
	}
	time.Sleep(2 * time.Millisecond)
	m.At = time.Time{}
	if err := s.Put(ctx, m); err != nil {
		t.Fatal(err)
	}
	if l, err := s.List(ctx); err != nil || len(l) != 0 {
		t.Errorf("kaldırılan işaret = %+v %v", l, err)
	}
}
