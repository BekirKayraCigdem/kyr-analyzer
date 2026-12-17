package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"golang.org/x/crypto/bcrypt"

	"kyr-analyzer/backend/internal/auth"
)

func TestHashPasswordCmd(t *testing.T) {
	var out bytes.Buffer
	if err := hashPassword(strings.NewReader("s3cret\n"), &out); err != nil {
		t.Fatal(err)
	}
	hash := strings.TrimSpace(out.String())
	if err := bcrypt.CompareHashAndPassword([]byte(hash), []byte("s3cret")); err != nil {
		t.Fatalf("hash parolayı doğrulamadı: %v", err)
	}
	for _, in := range []string{"", "\n", "\r\n"} {
		out.Reset()
		if err := hashPassword(strings.NewReader(in), &out); err == nil {
			t.Errorf("boş girdi %q hata vermeli", in)
		}
		if out.Len() != 0 {
			t.Errorf("hata durumunda çıktı yazılmamalı: %q", out.String())
		}
	}
}

func TestHealthcheckCmd(t *testing.T) {
	for _, tc := range []struct{ status, want int }{{http.StatusOK, 0}, {http.StatusServiceUnavailable, 1}} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(tc.status)
		}))
		if got := healthcheck(srv.URL); got != tc.want {
			t.Errorf("status %d: çıkış %d, beklenen %d", tc.status, got, tc.want)
		}
		srv.Close()
	}
	if got := healthcheck("http://127.0.0.1:1"); got != 1 {
		t.Errorf("bağlantı hatası: çıkış %d, beklenen 1", got)
	}
}

type memUsers struct{ m map[string]auth.User }

func (f *memUsers) ListUsers(ctx context.Context) ([]auth.User, error) {
	var out []auth.User
	for _, u := range f.m {
		out = append(out, u)
	}
	return out, nil
}
func (f *memUsers) PutUser(ctx context.Context, u auth.User) error { f.m[u.Username] = u; return nil }
func (f *memUsers) DeleteUser(ctx context.Context, n string) error { delete(f.m, n); return nil }
func (f *memUsers) TouchLogin(ctx context.Context, n string, at time.Time) error {
	return nil
}

func TestResetPassword(t *testing.T) {
	old, _ := auth.HashPassword("eski")
	st := &memUsers{m: map[string]auth.User{"ali": {Username: "ali", PasswordHash: old, Role: auth.RoleViewer}}}
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	if err := resetPassword(context.Background(), st, " Ali", func() time.Time { return at }, &out); err != nil {
		t.Fatal(err)
	}
	pw := strings.TrimPrefix(strings.TrimSpace(out.String()), "yeni parola: ")
	if len(pw) != 16 {
		t.Fatalf("çıktı: %q", out.String())
	}
	u := st.m["ali"]
	if !auth.CheckPassword(u.PasswordHash, pw) || u.Role != auth.RoleViewer || !u.PasswordChangedAt.Equal(at) {
		t.Fatalf("kullanıcı: %+v", u)
	}
	out.Reset()
	err := resetPassword(context.Background(), st, "yok", time.Now, &out)
	if err == nil || !strings.Contains(err.Error(), "kullanıcı bulunamadı") {
		t.Fatalf("eksik kullanıcı: %v", err)
	}
}

func TestResetTOTP(t *testing.T) {
	st := &memUsers{m: map[string]auth.User{"ali": {Username: "ali", PasswordHash: "h", Role: auth.RoleViewer,
		TOTPSecret: "S", TOTPEnabled: true, TOTPRecovery: []string{"x"}}}}
	at := time.Date(2026, 5, 1, 0, 0, 0, 0, time.UTC)
	var out bytes.Buffer
	if err := resetTOTP(context.Background(), st, " Ali", func() time.Time { return at }, &out); err != nil {
		t.Fatal(err)
	}
	u := st.m["ali"]
	if u.TOTPSecret != "" || u.TOTPEnabled || len(u.TOTPRecovery) != 0 || u.PasswordHash != "h" || u.Role != auth.RoleViewer || !u.PasswordChangedAt.Equal(at) {
		t.Fatalf("kullanıcı: %+v", u)
	}
	if !strings.Contains(out.String(), "ali") {
		t.Fatalf("çıktı: %q", out.String())
	}
	err := resetTOTP(context.Background(), st, "yok", time.Now, &out)
	if err == nil || !strings.Contains(err.Error(), "kullanıcı bulunamadı") {
		t.Fatalf("eksik kullanıcı: %v", err)
	}
}

func TestEnsureGeoLoop_RetriesUntilSuccess(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var calls atomic.Int32
	var ready atomic.Bool
	done := make(chan struct{})
	go func() {
		ensureGeoLoop(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), ready.Load, 5*time.Millisecond, func(context.Context) error {
			if calls.Add(1) < 3 {
				return errors.New("izin yok")
			}
			return nil
		})
		close(done)
	}()
	time.Sleep(30 * time.Millisecond)
	if calls.Load() != 0 {
		t.Fatalf("hazır olmadan çağrıldı: %d", calls.Load())
	}
	ready.Store(true)
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("döngü bitmedi")
	}
	if calls.Load() != 3 {
		t.Errorf("çağrı = %d, want 3", calls.Load())
	}
}

func TestEnsureGeoLoop_AttemptsAsSoonAsReady(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var ready atomic.Bool
	called := make(chan struct{}, 1)
	go ensureGeoLoop(ctx, slog.New(slog.NewTextHandler(io.Discard, nil)), ready.Load, time.Hour, func(context.Context) error {
		called <- struct{}{}
		return nil
	})
	time.AfterFunc(50*time.Millisecond, func() { ready.Store(true) })
	select {
	case <-called:
	case <-time.After(2 * time.Second):
		t.Fatal("ready olduktan sonra 2 sn içinde denenmedi (aralık 1 saat)")
	}
}
