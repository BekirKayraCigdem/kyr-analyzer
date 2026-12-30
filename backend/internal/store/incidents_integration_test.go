package store

import (
	"net/netip"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/model"
)

func TestIncidentStore(t *testing.T) {
	r, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	s := NewIncidentStore(conn)
	now := time.Now().UTC().Truncate(time.Millisecond)
	if n, err := s.LastNumber(ctx); err != nil || n != 0 {
		t.Fatalf("boş numara = %d %v", n, err)
	}
	x := Incident{ID: "i1", Number: 4, Subject: "10.0.0.5", Severity: "high", Status: "new", Kinds: []string{"beacon"}, Devids: []string{"FG1"}, Actors: []string{"10.0.0.5", "user:ali"},
		Anomalies: []string{"a2", "a1"}, History: []IncidentStep{{At: 1, Kind: "note", Text: "ş\"x"}}, FirstSeen: now.Add(-time.Hour), LastSeen: now}
	old := Incident{ID: "i2", Number: 5, Status: "closed", FirstSeen: now.Add(-50 * time.Hour), LastSeen: now.Add(-48 * time.Hour)}
	openOld := Incident{ID: "i3", Number: 3, Status: "new", FirstSeen: now.Add(-50 * time.Hour), LastSeen: now.Add(-48 * time.Hour)}
	if err := s.Put(ctx, x, old, openOld); err != nil {
		t.Fatal(err)
	}
	x.Status = "investigating"
	if err := s.Put(ctx, x); err != nil {
		t.Fatal(err)
	}
	got, ok, err := s.Get(ctx, "i1")
	if err != nil || !ok || got.Status != "investigating" || got.History[0].Text != "ş\"x" || len(got.Actors) != 2 || !got.LastSeen.Equal(now) {
		t.Fatalf("olay = %+v %v %v", got, ok, err)
	}
	if _, ok, err := s.Get(ctx, "yok"); ok || err != nil {
		t.Errorf("yok = %v %v", ok, err)
	}
	if n, err := s.LastNumber(ctx); err != nil || n != 5 {
		t.Errorf("numara = %d %v", n, err)
	}
	// Açık olay aralık dışında da görünür, kapanmış olan görünmez.
	if l, err := s.Since(ctx, now.Add(-24*time.Hour)); err != nil || len(l) != 2 || l[0].ID != "i1" || l[1].ID != "i3" {
		t.Errorf("liste = %+v %v", l, err)
	}

	an := func(id string, at time.Time) Anomaly {
		return Anomaly{ID: id, Kind: "beacon", Status: "open", Severity: "high", Details: "{}", FirstSeen: at, LastSeen: at}
	}
	if err := NewAnomalyStore(conn).Put(ctx, an("a1", now.Add(-2*time.Hour)), an("a2", now.Add(-3*time.Hour)), an("a3", now.Add(-90*time.Hour))); err != nil {
		t.Fatal(err)
	}
	if l, err := s.Members(ctx, x.Anomalies); err != nil || len(l) != 2 || l[0].ID != "a2" {
		t.Errorf("bulgular = %+v %v", l, err)
	}
	if l, err := s.Recent(ctx, now.Add(-24*time.Hour)); err != nil || len(l) != 2 || l[0].ID != "a2" {
		t.Errorf("son bulgular = %+v %v", l, err)
	}

	log := func(i int, dev, src, dst, sub, action string) model.Log {
		at := now.Add(-time.Duration(i) * time.Minute)
		return model.Log{Ts: at, ReceivedAt: at, DevID: dev, Type: "utm", Subtype: sub, Action: action, SrcIP: netip.MustParseAddr(src), DstIP: netip.MustParseAddr(dst), Attack: "Log4Shell", Severity: "critical", Raw: "x", SessionID: uint64(i)}
	}
	if err := NewWriter(conn).InsertLogs(ctx, []model.Log{log(1, "FG1", "8.8.8.8", "10.0.0.5", "ips", "detected"), log(3, "FG1", "8.8.8.8", "10.0.0.5", "ips", "dropped"),
		log(2, "FG1", "10.0.0.5", "7.7.7.7", "ips", "dropped"), log(4, "FG1", "8.8.8.8", "10.0.0.6", "ips", "dropped"), log(5, "FG2", "8.8.8.8", "10.0.0.5", "ips", "dropped"),
		log(6, "FG1", "10.0.0.5", "7.7.7.7", "webfilter", "blocked")}); err != nil {
		t.Fatal(err)
	}
	a, err := r.AttacksOf(ctx, []string{"10.0.0.5"}, []string{"FG1"}, now.Add(-time.Hour), now, 10)
	if err != nil || len(a) != 2 || a[1].Src != "8.8.8.8" || a[1].Events != 1 || a[1].Passed != 1 || a[1].Signature != "Log4Shell" || !a[1].First.Equal(now.Add(-time.Minute)) || a[0].Dst != "7.7.7.7" {
		t.Errorf("saldırılar = %+v %v", a, err)
	}
	if a, err := r.AttacksOf(ctx, []string{"8.8.8.8"}, nil, now.Add(-time.Hour), now, 10); err != nil || len(a) != 2 || a[0].Events != 3 {
		t.Errorf("saldırgan = %+v %v", a, err)
	}
	if a, err := r.AttacksOf(ctx, nil, nil, now.Add(-time.Hour), now, 10); err != nil || len(a) != 0 {
		t.Errorf("adressiz = %+v %v", a, err)
	}
}
