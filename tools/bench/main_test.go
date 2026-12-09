package main

import (
	"bytes"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestPercentile(t *testing.T) {
	var ds []time.Duration
	for i := 1; i <= 100; i++ {
		ds = append(ds, time.Duration(i)*time.Millisecond)
	}
	for _, c := range []struct {
		p    float64
		want time.Duration
	}{{50, 50 * time.Millisecond}, {95, 95 * time.Millisecond}, {100, 100 * time.Millisecond}, {0, time.Millisecond}} {
		if got := percentile(ds, c.p); got != c.want {
			t.Errorf("p%v = %v, want %v", c.p, got, c.want)
		}
	}
	if got := percentile([]time.Duration{7 * time.Millisecond}, 95); got != 7*time.Millisecond {
		t.Errorf("tek eleman: %v", got)
	}
	if got := percentile(nil, 95); got != 0 {
		t.Errorf("boş: %v", got)
	}
}

func TestSummarizeAndPass(t *testing.T) {
	r := result{sc: scenario{target: 300 * time.Millisecond}}
	r.summarize([]time.Duration{400 * time.Millisecond, 100 * time.Millisecond, 200 * time.Millisecond})
	if r.p50 != 200*time.Millisecond || r.p95 != 400*time.Millisecond || r.max != 400*time.Millisecond {
		t.Fatalf("p50=%v p95=%v max=%v", r.p50, r.p95, r.max)
	}
	if r.pass() {
		t.Fatal("p95 hedefi aştı, FAIL olmalı")
	}
	r.summarize([]time.Duration{100 * time.Millisecond})
	if !r.pass() {
		t.Fatal("PASS olmalı")
	}
}

func TestScenarios(t *testing.T) {
	scs := scenarios()
	if len(scs) != 18 {
		t.Fatalf("senaryo sayısı %d, want 18", len(scs))
	}
	now := time.UnixMilli(1_800_000_000_000)
	targets := map[string]time.Duration{"24sa ": target24h, "30g ": target30d, "logs ": targetLogs}
	for _, sc := range scs {
		var want time.Duration
		for p, d := range targets {
			if strings.HasPrefix(sc.name, p) {
				want = d
			}
		}
		if want == 0 || sc.target != want {
			t.Errorf("%s: hedef %v, want %v", sc.name, sc.target, want)
		}
		q := sc.query(now)
		if q.Get("from") == "" || q.Get("to") != "" {
			t.Errorf("%s: from/to %v", sc.name, q)
		}
		if strings.HasPrefix(sc.name, "logs") && q.Get("limit") != "100" {
			t.Errorf("%s: limit %v", sc.name, q)
		}
	}
	if q := scs[len(scs)-1].query(now); q.Get("from") != "1799913600000" {
		t.Errorf("logs from: %v", q.Get("from"))
	}
}

func TestRunAgainstAPI(t *testing.T) {
	var gotCookie bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/auth/login":
			http.SetCookie(w, &http.Cookie{Name: "kyr_session", Value: "x", Path: "/"})
			w.WriteHeader(http.StatusNoContent)
		case "/api/stats/summary":
			_, err := r.Cookie("kyr_session")
			gotCookie = err == nil
			_, _ = w.Write([]byte(`{"meta":{"source":"1m"},"data":{}}`))
		default:
			w.WriteHeader(http.StatusInternalServerError)
			_, _ = w.Write([]byte(`{"error":"iç hata"}`))
		}
	}))
	defer srv.Close()
	jar, _ := cookiejar.New(nil)
	c := &client{base: srv.URL, http: &http.Client{Jar: jar}}
	if err := c.login("admin", "x"); err != nil {
		t.Fatal(err)
	}
	scs := scenarios()
	ok := run(c, scs[0], 3)
	if ok.err != nil || ok.source != "1m" || !gotCookie || !ok.pass() {
		t.Fatalf("ok senaryo: %+v cookie=%v", ok, gotCookie)
	}
	bad := run(c, scs[1], 3)
	if bad.err == nil || bad.pass() {
		t.Fatalf("hatalı senaryo FAIL olmalı: %+v", bad)
	}
	var buf bytes.Buffer
	if fails := printTable(&buf, []result{ok, bad}); fails != 1 {
		t.Fatalf("fails=%d\n%s", fails, buf.String())
	}
	if !strings.Contains(buf.String(), "FAIL (HTTP 500: iç hata)") {
		t.Fatalf("tablo:\n%s", buf.String())
	}
}

func TestSplitStatements(t *testing.T) {
	got := splitStatements("-- yorum\nCREATE TABLE a (x UInt8);\r\n\n-- yalnız yorum\n;\nSELECT 1;\nSELECT 2")
	want := []string{"-- yorum\nCREATE TABLE a (x UInt8)", "SELECT 1", "SELECT 2"}
	if strings.Join(got, "|") != strings.Join(want, "|") {
		t.Fatalf("got %q", got)
	}
}
