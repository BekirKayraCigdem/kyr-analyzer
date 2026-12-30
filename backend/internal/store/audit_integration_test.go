package store

import (
	"testing"
	"time"
)

func TestAuditStore(t *testing.T) {
	_, conn, _ := geoReader(t)
	ctx, cancel := ctxT(t)
	defer cancel()
	s := NewAuditStore(conn, conn)
	now := time.Now().UTC().Truncate(time.Millisecond)
	list := []AuditEntry{
		{At: now.Add(-time.Hour), ID: "a", User: "admin", IP: "10.0.0.9", Action: "settings.update", Target: "", Result: "ok", Changes: []AuditChange{{Key: "k", Old: "Şifreli 1", New: "2"}}},
		{At: now, ID: "b", User: "ali", Action: "auth.login", Result: "denied"},
		{At: now, ID: "c", Action: "user.reset_password", Target: "admin", Result: "ok"},
		{At: now.Add(-48 * time.Hour), ID: "d", User: "eski", Action: "auth.login", Result: "ok"},
	}
	// Yinelenen yazma çift satır göstermez.
	for range 2 {
		if err := s.Put(ctx, list...); err != nil {
			t.Fatal(err)
		}
	}
	base := AuditQuery{From: now.Add(-24 * time.Hour), To: now.Add(time.Minute), Limit: 10}
	ids := func(f func(*AuditQuery)) string {
		t.Helper()
		q := base
		f(&q)
		l, err := s.List(ctx, q)
		if err != nil {
			t.Fatal(err)
		}
		out := ""
		for _, x := range l {
			out += x.ID
		}
		return out
	}
	for want, f := range map[string]func(*AuditQuery){
		"cba": func(*AuditQuery) {},
		"cb":  func(q *AuditQuery) { q.Limit = 2 },
		"ba":  func(q *AuditQuery) { q.Before, q.BeforeID = now, "c" },
		"a":   func(q *AuditQuery) { q.Search = "şifreli" },
		"b":   func(q *AuditQuery) { q.Category = "auth" },
		"ca":  func(q *AuditQuery) { q.Result = "ok" },
		"":    func(q *AuditQuery) { q.User = "x' OR 1=1 --" },
	} {
		if got := ids(f); got != want {
			t.Errorf("sonuç = %q, beklenen %q", got, want)
		}
	}
	l, _ := s.List(ctx, AuditQuery{From: base.From, To: base.To, User: "admin", Limit: 5})
	if len(l) != 1 || !l[0].At.Equal(now.Add(-time.Hour)) || l[0].IP != "10.0.0.9" || len(l[0].Changes) != 1 || l[0].Changes[0].Old != "Şifreli 1" {
		t.Errorf("satır = %+v", l)
	}
	if u, err := s.Users(ctx, base.From, base.To); err != nil || len(u) != 2 || u[0] != "admin" || u[1] != "ali" {
		t.Errorf("kullanıcılar = %v %v", u, err)
	}
}
