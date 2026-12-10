package main

import (
	"bytes"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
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
