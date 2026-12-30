package audit

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

type fake struct {
	mu   sync.Mutex
	err  error
	rows []store.AuditEntry
}

func (f *fake) Put(_ context.Context, l ...store.AuditEntry) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.err != nil {
		return f.err
	}
	f.rows = append(f.rows, l...)
	return nil
}
func (f *fake) List(context.Context, store.AuditQuery) ([]store.AuditEntry, error) { return nil, nil }
func (f *fake) Users(context.Context, time.Time, time.Time) ([]string, error)      { return nil, nil }

func newLog(f *fake) *Log { return &Log{Store: f, Log: slog.New(slog.NewTextHandler(io.Discard, nil))} }

func TestFailedWriteIsRetriedInOrder(t *testing.T) {
	f := &fake{err: errors.New("kapalı")}
	l := newLog(f)
	l.Add(store.AuditEntry{Action: "a"})
	if l.Flush(context.Background()) == nil {
		t.Fatal("hata bekleniyordu")
	}
	l.Add(store.AuditEntry{Action: "b", Target: strings.Repeat("ş", maxValue+9)})
	f.err = nil
	if err := l.Flush(context.Background()); err != nil {
		t.Fatal(err)
	}
	if len(f.rows) != 2 || f.rows[0].Action != "a" || f.rows[1].Action != "b" || f.rows[0].ID == f.rows[1].ID || len([]rune(f.rows[1].Target)) != maxValue+1 {
		t.Fatalf("satırlar = %+v", f.rows)
	}
	if err := l.Flush(context.Background()); err != nil || len(f.rows) != 2 {
		t.Errorf("ikinci yazım = %v %d", err, len(f.rows))
	}
}

func TestQueueIsBounded(t *testing.T) {
	l := newLog(&fake{err: errors.New("kapalı")})
	for range maxPending + 10 {
		l.Add(store.AuditEntry{})
	}
	if len(l.pending) != maxPending {
		t.Errorf("kuyruk = %d", len(l.pending))
	}
}

func TestRunWritesWithoutWaiting(t *testing.T) {
	f := &fake{}
	l := newLog(f)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go l.Run(ctx)
	l.Add(store.AuditEntry{Action: "a"})
	for end := time.Now().Add(3 * time.Second); time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		f.mu.Lock()
		n := len(f.rows)
		f.mu.Unlock()
		if n == 1 {
			return
		}
	}
	t.Fatal("kayıt yazılmadı")
}

func TestDiff(t *testing.T) {
	type m = map[string]any
	got := Diff(
		m{"a": 1, "same": "x", "id": "1", "email": m{"host": "h1", "password": "eski", "password_set": false}, "to": []string{"x"}},
		m{"a": 2, "same": "x", "id": "2", "email": m{"host": "h2", "password": "yeni", "password_set": true}, "to": []string{"x", "y"}, "rules": []m{{"k": true}}, "url": "https://a/?key=1"}, "id")
	want := []store.AuditChange{{Key: "a", Old: "1", New: "2"}, {Key: "email.host", Old: "h1", New: "h2"}, {Key: "email.password", Old: Hidden, New: Hidden}, {Key: "email.password_set", Old: "false", New: "true"},
		{Key: "rules", New: `[{"k":true}]`}, {Key: "to", Old: "x", New: "x, y"}, {Key: "url", New: Hidden}}
	if len(got) != len(want) {
		t.Fatalf("fark = %+v", got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("%d = %+v, beklenen %+v", i, got[i], want[i])
		}
	}
	if d := Diff(nil, m{"a": "", "b": int64(5_000_000)}); len(d) != 1 || d[0].New != "5000000" {
		t.Errorf("yeni = %+v", d)
	}
}
