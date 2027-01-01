package store

import (
	"context"
	"sync"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/migrations"
)

func TestUserStore_RoundTrip(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	s := NewUserStore(conn)

	if l, err := s.ListUsers(ctx); err != nil || len(l) != 0 {
		t.Fatalf("boş liste: %v %v", l, err)
	}
	created := time.Date(2026, 3, 1, 10, 0, 0, 0, time.UTC)
	u := auth.User{Username: "ali", PasswordHash: "$2a$h1", Role: auth.RoleViewer, CreatedAt: created}
	if err := s.PutUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if err := s.PutUser(ctx, auth.User{Username: "zeynep", PasswordHash: "$2a$h2", Role: auth.RoleAdmin, CreatedAt: created,
		PasswordChangedAt: created}); err != nil {
		t.Fatal(err)
	}
	l, err := s.ListUsers(ctx)
	if err != nil || len(l) != 2 {
		t.Fatalf("liste: %v %v", l, err)
	}
	if l[0].Username != "ali" || l[0].Role != auth.RoleViewer || l[0].Disabled || !l[0].CreatedAt.Equal(created) ||
		!l[0].PasswordChangedAt.IsZero() || !l[0].LastLogin.IsZero() {
		t.Fatalf("ali: %+v", l[0])
	}
	if l[1].Role != auth.RoleAdmin || !l[1].PasswordChangedAt.Equal(created) {
		t.Fatalf("zeynep: %+v", l[1])
	}

	// Güncelleme: yeni sürüm eskisini geçer.
	u.Role, u.Disabled = auth.RoleAdmin, true
	if err := s.PutUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.ListUsers(ctx); l[0].Role != auth.RoleAdmin || !l[0].Disabled {
		t.Fatalf("güncelleme: %+v", l[0])
	}

	// TouchLogin diğer alanları korur.
	at := time.Date(2026, 4, 2, 8, 30, 15, 0, time.UTC)
	if err := s.TouchLogin(ctx, "ali", at); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.ListUsers(ctx); !l[0].LastLogin.Equal(at) || l[0].Role != auth.RoleAdmin || !l[0].Disabled ||
		l[0].PasswordHash != "$2a$h1" || !l[0].CreatedAt.Equal(created) {
		t.Fatalf("touch: %+v", l[0])
	}

	// Silinen kullanıcı listeden düşer; TouchLogin onu geri getirmez.
	if err := s.DeleteUser(ctx, "ali"); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.ListUsers(ctx); len(l) != 1 || l[0].Username != "zeynep" {
		t.Fatalf("silme sonrası: %+v", l)
	}
	if err := s.TouchLogin(ctx, "ali", at); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.ListUsers(ctx); len(l) != 1 {
		t.Fatalf("touch silineni geri getirdi: %+v", l)
	}
	// Silinmiş adla yeniden oluşturma çalışır.
	if err := s.PutUser(ctx, auth.User{Username: "ali", PasswordHash: "$2a$h3", Role: auth.RoleViewer}); err != nil {
		t.Fatal(err)
	}
	if l, _ = s.ListUsers(ctx); len(l) != 2 || l[0].PasswordHash != "$2a$h3" {
		t.Fatalf("yeniden oluşturma: %+v", l)
	}
}

// TestUserStore_TouchLoginNeverUndoesAdminWrites eşzamanlı TouchLogin'in devre dışı
// bırakma ve silmeyi geri almadığını doğrular.
func TestUserStore_TouchLoginNeverUndoesAdminWrites(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	s := NewUserStore(conn)
	base := auth.User{Username: "ali", PasswordHash: "$2a$old", Role: auth.RoleAdmin, CreatedAt: time.Now()}
	if err := s.PutUser(ctx, base); err != nil {
		t.Fatal(err)
	}

	var wg sync.WaitGroup
	stop := make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = s.TouchLogin(ctx, "ali", time.Now())
				}
			}
		}()
	}
	time.Sleep(200 * time.Millisecond)
	reset := base
	reset.Disabled, reset.PasswordHash = true, "$2a$new"
	if err := s.PutUser(ctx, reset); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()
	l, err := s.ListUsers(ctx)
	if err != nil || len(l) != 1 || !l[0].Disabled || l[0].PasswordHash != "$2a$new" {
		t.Fatalf("devre dışı/parola geri alındı: %+v %v", l, err)
	}

	// Silme sonrası TouchLogin kullanıcıyı geri getirmez.
	stop = make(chan struct{})
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case <-stop:
					return
				default:
					_ = s.TouchLogin(ctx, "ali", time.Now())
				}
			}
		}()
	}
	time.Sleep(200 * time.Millisecond)
	if err := s.DeleteUser(ctx, "ali"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(200 * time.Millisecond)
	close(stop)
	wg.Wait()
	if l, _ = s.ListUsers(ctx); len(l) != 0 {
		t.Fatalf("silinen kullanıcı geri geldi: %+v", l)
	}
}

func TestUserStore_TOTPFieldsRoundTrip(t *testing.T) {
	conn := newTestDB(t)
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	if _, err := Migrate(ctx, conn, migrations.FS); err != nil {
		t.Fatal(err)
	}
	s := NewUserStore(conn)
	u := auth.User{Username: "ali", PasswordHash: "$2a$h1", Role: auth.RoleViewer, TOTPSecret: "JBSWY3DPEHPK3PXP", TOTPEnabled: true,
		TOTPRecovery: []string{"aa", "bb"}}
	if err := s.PutUser(ctx, u); err != nil {
		t.Fatal(err)
	}
	// TouchLogin alanları korur.
	if err := s.TouchLogin(ctx, "ali", time.Now()); err != nil {
		t.Fatal(err)
	}
	l, err := s.ListUsers(ctx)
	if err != nil || len(l) != 1 {
		t.Fatal(l, err)
	}
	g := l[0]
	if g.TOTPSecret != u.TOTPSecret || !g.TOTPEnabled || len(g.TOTPRecovery) != 2 || g.TOTPRecovery[1] != "bb" {
		t.Fatalf("TOTP alanları: %+v", g)
	}
	// Temizleme: boş sır, kapalı, kurtarma kodu yok.
	g.TOTPSecret, g.TOTPEnabled, g.TOTPRecovery = "", false, nil
	if err := s.PutUser(ctx, g); err != nil {
		t.Fatal(err)
	}
	l, _ = s.ListUsers(ctx)
	if l[0].TOTPEnabled || l[0].TOTPSecret != "" || len(l[0].TOTPRecovery) != 0 {
		t.Fatalf("temizlenmedi: %+v", l[0])
	}
}

func TestSessionStore(t *testing.T) {
	conn, ctx := migrated(t)
	s := NewSessionStore(conn)
	now := time.Now().UTC().Truncate(time.Millisecond)
	rec := func(h string, exp time.Duration, dropped bool) auth.SessionRecord {
		return auth.SessionRecord{Hash: h, Username: "ali", Issued: now, Expires: now.Add(exp), IP: "10.0.0.1", UserAgent: "Firefox", Dropped: dropped}
	}
	// b kapatıldıktan sonra açık satırı geç gelir; c'nin süresi dolmuştur.
	for _, r := range []auth.SessionRecord{rec("a", time.Hour, false), rec("b", time.Hour, true), rec("b", time.Hour, false), rec("c", -time.Second, false)} {
		if err := s.PutSessions(ctx, []auth.SessionRecord{r}); err != nil {
			t.Fatal(err)
		}
	}
	l, err := s.LoadSessions(ctx, now)
	if err != nil || len(l) != 1 || l[0].Hash != "a" || l[0].Username != "ali" || !l[0].Issued.Equal(now) || !l[0].Expires.Equal(now.Add(time.Hour)) || l[0].UserAgent != "Firefox" {
		t.Fatalf("%+v %v", l, err)
	}
}
