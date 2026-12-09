package main

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"golang.org/x/crypto/bcrypt"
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
