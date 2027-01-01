package auth

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"log/slog"
	"time"
)

// SessionRecord kalıcı oturum kaydıdır. Hash tokenın SHA-256 özetidir; tokenın kendisi hiçbir yerde saklanmaz.
type SessionRecord struct {
	Hash, Username  string
	Issued, Expires time.Time
	IP, UserAgent   string
	Dropped         bool
}

// SessionStore oturumların kalıcı deposudur. Dropped yazılmış bir özet bir daha yüklenmez.
type SessionStore interface {
	LoadSessions(ctx context.Context, now time.Time) ([]SessionRecord, error)
	PutSessions(ctx context.Context, list []SessionRecord) error
}

const persistTimeout = 5 * time.Second

func hashToken(token string) string {
	h := sha256.Sum256([]byte(token))
	return hex.EncodeToString(h[:])
}

// put oturumu ekler. mu tutulmalı; ardından persist çağrılmalıdır.
func (a *Auth) put(token string, s session) {
	h := hashToken(token)
	a.sessions[h] = s
	a.mark(h, s, false)
}

// drop oturumu siler. mu tutulmalı; ardından persist çağrılmalıdır (çağrılmazsa Run yazar).
func (a *Auth) drop(hash string) {
	s, ok := a.sessions[hash]
	if !ok {
		return
	}
	delete(a.sessions, hash)
	a.mark(hash, s, true)
}

func (a *Auth) mark(hash string, s session, dropped bool) {
	if a.cfg.Sessions != nil {
		a.unsaved[hash] = SessionRecord{hash, s.username, s.issued, s.exp, s.ip, s.ua, dropped}
	}
}

// Restore kayıtlı oturumları yükler; RefreshUsers'tan sonra çağrılır. Bitene dek Middleware 401 yerine
// 503 döner: güncelleme sırasında açık duran sayfa giriş ekranına düşmez.
func (a *Auth) Restore(ctx context.Context) error {
	if a.cfg.Sessions == nil {
		return nil
	}
	list, err := a.cfg.Sessions.LoadSessions(ctx, a.now())
	if err != nil {
		return err
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	for _, r := range list {
		if _, changed := a.unsaved[r.Hash]; changed || r.Dropped {
			continue
		}
		if _, ok := a.sessions[r.Hash]; !ok {
			a.sessions[r.Hash] = session{username: r.Username, issued: r.Issued, exp: r.Expires, lastSeen: r.Issued, ip: r.IP, ua: r.UserAgent}
		}
	}
	a.restored = true
	return nil
}

func (a *Auth) restoring() bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.cfg.Sessions != nil && !a.restored
}

// persist bekleyen oturum değişikliklerini yazar. Hata girişi ya da çıkışı bozmaz: değişiklik bellekte
// geçerlidir ve Run 30 sn'de bir yeniden dener.
func (a *Auth) persist() {
	if a.cfg.Sessions == nil {
		return
	}
	a.saveMu.Lock()
	defer a.saveMu.Unlock()
	a.mu.Lock()
	batch := a.unsaved
	a.unsaved = map[string]SessionRecord{}
	a.mu.Unlock()
	if len(batch) == 0 {
		return
	}
	list := make([]SessionRecord, 0, len(batch))
	for _, r := range batch {
		list = append(list, r)
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	err := a.cfg.Sessions.PutSessions(ctx, list)
	if err == nil {
		return
	}
	slog.Warn("oturumlar yazılamadı, yeniden denenecek", "err", err)
	a.mu.Lock()
	for h, r := range batch {
		if _, newer := a.unsaved[h]; !newer {
			a.unsaved[h] = r
		}
	}
	a.mu.Unlock()
}
