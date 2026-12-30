// Package audit panel işlemlerini veritabanına yazar. İstek yazmayı beklemez; veritabanı yanıt vermezse
// kayıtlar bellekte tutulup yeniden denenir.
package audit

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/store"
)

// Sonuçlar.
const (
	OK     = "ok"
	Denied = "denied"
	Failed = "failed"
)

const (
	maxPending = 5000
	maxValue   = 500 // tek değerin en çok karakteri
	retryEvery = 5 * time.Second
	putTimeout = 5 * time.Second
)

// Store kayıtların deposudur; *store.AuditStore uygular.
type Store interface {
	Put(ctx context.Context, list ...store.AuditEntry) error
	List(ctx context.Context, q store.AuditQuery) ([]store.AuditEntry, error)
	Users(ctx context.Context, from, to time.Time) ([]string, error)
}

// Log kayıt kuyruğudur.
type Log struct {
	Store Store
	Log   *slog.Logger

	mu      sync.Mutex
	pending []store.AuditEntry
	flushMu sync.Mutex
	wake    chan struct{}
	once    sync.Once
}

func (l *Log) init() { l.once.Do(func() { l.wake = make(chan struct{}, 1) }) }

// NewID rastgele kayıt kimliğidir.
func NewID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Add kaydı kuyruğa koyar ve beklemez.
func (l *Log) Add(e store.AuditEntry) {
	l.init()
	e.ID, e.At = NewID(), e.At.UTC().Truncate(time.Millisecond)
	e.Target = clip(e.Target)
	for i := range e.Changes {
		e.Changes[i].Old, e.Changes[i].New = clip(e.Changes[i].Old), clip(e.Changes[i].New)
	}
	l.push([]store.AuditEntry{e}, false)
	select {
	case l.wake <- struct{}{}:
	default:
	}
}

// push kuyruğa ekler; sınır aşılırsa en eskiler düşer.
func (l *Log) push(list []store.AuditEntry, front bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if front {
		l.pending = append(list, l.pending...)
	} else {
		l.pending = append(l.pending, list...)
	}
	if n := len(l.pending) - maxPending; n > 0 {
		l.pending = slices.Clone(l.pending[n:])
		l.Log.Error("işlem kaydı kuyruğu doldu, eski kayıtlar yazılamadan düştü", "count", n)
	}
}

// Flush bekleyenleri yazar; yazılamayanlar kuyrukta kalır.
func (l *Log) Flush(ctx context.Context) error {
	l.flushMu.Lock()
	defer l.flushMu.Unlock()
	l.mu.Lock()
	list := l.pending
	l.pending = nil
	l.mu.Unlock()
	if len(list) == 0 {
		return nil
	}
	ctx, cancel := context.WithTimeout(ctx, putTimeout)
	defer cancel()
	if err := l.Store.Put(ctx, list...); err != nil {
		l.push(list, true)
		return err
	}
	return nil
}

// Run ctx bitene dek kuyruğu boşaltır; son yazımı çağıran Flush ile yapar.
func (l *Log) Run(ctx context.Context) {
	l.init()
	t := time.NewTicker(retryEvery)
	defer t.Stop()
	warned := false
	for {
		select {
		case <-ctx.Done():
			return
		case <-l.wake:
			if warned { // veritabanı kapalıyken her istekte değil, yalnız aralıkla dene
				continue
			}
		case <-t.C:
		}
		err := l.Flush(ctx)
		if err != nil && !warned && ctx.Err() == nil {
			l.Log.Warn("işlem kaydı yazılamadı, yeniden denenecek", "err", err)
		}
		warned = err != nil
	}
}

func clip(s string) string {
	s = strings.ToValidUTF8(s, "?")
	if r := []rune(s); len(r) > maxValue {
		return string(r[:maxValue]) + "…"
	}
	return s
}

// Hidden gizli bir değerin yerine yazılır.
const Hidden = "***"

var secretWords = []string{"password", "token", "secret", "hash", "url"}

// secret alan adı gizli bilgi taşıyor mu ("password_set" gibi var/yok bilgileri taşımaz). Liste adresleri
// erişim anahtarı içerebildiğinden url de gizlidir.
func secret(key string) bool {
	k := strings.ToLower(key[strings.LastIndexByte(key, '.')+1:])
	return !strings.HasSuffix(k, "_set") && slices.ContainsFunc(secretWords, func(w string) bool { return strings.Contains(k, w) })
}

// Diff iki değerin JSON alanlarını karşılaştırır; iç içe nesneler "email.host" biçiminde açılır. nil "yok" demektir.
// skip verilen üst düzey alanları atlar. Gizli alanların değeri değil, yalnız değiştiği yazılır.
func Diff(old, new any, skip ...string) []store.AuditChange {
	a, b := flat(old), flat(new)
	keys := map[string]bool{}
	for k := range a {
		keys[k] = true
	}
	for k := range b {
		keys[k] = true
	}
	out := []store.AuditChange{}
	for k := range keys {
		top, _, _ := strings.Cut(k, ".")
		if a[k] == b[k] || slices.Contains(skip, top) {
			continue
		}
		c := store.AuditChange{Key: k, Old: a[k], New: b[k]}
		if secret(k) {
			c.Old, c.New = hide(c.Old), hide(c.New)
		}
		out = append(out, c)
	}
	slices.SortFunc(out, func(x, y store.AuditChange) int { return strings.Compare(x.Key, y.Key) })
	return out
}

func hide(s string) string {
	if s == "" {
		return ""
	}
	return Hidden
}

func flat(v any) map[string]string {
	out := map[string]string{}
	b, err := json.Marshal(v)
	if err != nil {
		return out
	}
	d := json.NewDecoder(strings.NewReader(string(b)))
	d.UseNumber()
	var x any
	if d.Decode(&x) == nil {
		flatten("", x, out)
	}
	return out
}

func flatten(key string, v any, out map[string]string) {
	switch x := v.(type) {
	case nil:
	case map[string]any:
		for k, y := range x {
			if key != "" {
				k = key + "." + k
			}
			flatten(k, y, out)
		}
	case string:
		out[key] = x
	case []any:
		parts, plain := make([]string, len(x)), true
		for i, y := range x {
			switch z := y.(type) {
			case string:
				parts[i] = z
			case json.Number:
				parts[i] = z.String()
			default:
				plain = false
			}
		}
		if plain {
			out[key] = strings.Join(parts, ", ")
			return
		}
		b, _ := json.Marshal(x)
		out[key] = string(b)
	default:
		b, _ := json.Marshal(x)
		out[key] = string(b)
	}
}
