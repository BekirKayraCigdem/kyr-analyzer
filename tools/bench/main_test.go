package main

import (
	"bytes"
	"errors"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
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
		if q.Get("from") == "" || q.Get("to") != "1800000000000" {
			t.Errorf("%s: from/to %v (to çıpa olmalı)", sc.name, q)
		}
		if strings.HasPrefix(sc.name, "logs") && q.Get("limit") != "100" {
			t.Errorf("%s: limit %v", sc.name, q)
		}
	}
	if q := scs[len(scs)-1].query(now); q.Get("from") != "1799913600000" {
		t.Errorf("logs from: %v", q.Get("from"))
	}
}

func TestWindow(t *testing.T) {
	anchor := time.UnixMilli(1_800_000_000_000)
	for _, c := range []struct {
		d              time.Duration
		wantFrom, want string
	}{
		{24 * time.Hour, "1799913600000", "1800000000000"},
		{30 * 24 * time.Hour, "1797408000000", "1800000000000"},
	} {
		v := window(anchor, c.d)
		if v.Get("from") != c.wantFrom || v.Get("to") != c.want {
			t.Errorf("window(%v) = %v", c.d, v)
		}
	}
	// Duvar saati değil çıpa belirleyici: now bilinmez, aynı çıpa aynı pencere.
	if window(anchor, time.Hour).Encode() != window(anchor, time.Hour).Encode() {
		t.Error("pencere deterministik olmalı")
	}
}

func TestResolveAnchor(t *testing.T) {
	dir := t.TempDir()
	file := dir + "/anchor"
	chOK := func() (int64, error) { return 222, nil }
	chErr := func() (int64, error) { return 0, errors.New("ch yok") }

	// 1) bayrak her şeyden önce gelir.
	if a, err := resolveAnchor(111, file, chOK); err != nil || a != 111 {
		t.Errorf("bayrak: %d %v", a, err)
	}
	// 2) dosya yoksa ClickHouse max(ts).
	if a, err := resolveAnchor(0, file, chOK); err != nil || a != 222 {
		t.Errorf("ch: %d %v", a, err)
	}
	// 3) dosya varsa dosya (boşluk/satır sonu kırpılır).
	if err := os.WriteFile(file, []byte("333\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if a, err := resolveAnchor(0, file, chErr); err != nil || a != 333 {
		t.Errorf("dosya: %d %v", a, err)
	}
	// 4) bozuk dosya hata verir (sessizce yutulmaz).
	if err := os.WriteFile(file, []byte("abc"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := resolveAnchor(0, file, chOK); err == nil {
		t.Error("bozuk dosya için hata bekleniyordu")
	}
	// 5) hiçbiri yoksa hata, -anchor istenir.
	if _, err := resolveAnchor(0, dir+"/yok", chErr); err == nil || !strings.Contains(err.Error(), "-anchor") {
		t.Errorf("-anchor hatası bekleniyordu: %v", err)
	}
	// ClickHouse boş tablo (max(ts)=epoch 0) çıpa sayılmaz.
	zero := func() (int64, error) { return 0, nil }
	if _, err := resolveAnchor(0, dir+"/yok", zero); err == nil {
		t.Error("boş tablo için hata bekleniyordu")
	}
}

func TestCheckWindows(t *testing.T) {
	ok := []windowCount{{"24sa", 3_500_000}, {"30g", 10_000_000}}
	if err := checkWindows(ok, 3_000_000); err != nil {
		t.Errorf("yeterli satır: %v", err)
	}
	low := []windowCount{{"24sa", 2_999_999}, {"30g", 10_000_000}}
	if err := checkWindows(low, 3_000_000); err == nil || !strings.Contains(err.Error(), "24sa") {
		t.Errorf("24sa < 3M için hata bekleniyordu: %v", err)
	}
	// 30g penceresi tek başına eşiğe tabi değil.
	if err := checkWindows([]windowCount{{"24sa", 3_000_000}, {"30g", 1}}, 3_000_000); err != nil {
		t.Errorf("30g eşiği yok: %v", err)
	}
	// 24sa penceresi hiç yoksa (örn. -only 30g) kontrol uygulanmaz.
	if err := checkWindows([]windowCount{{"30g", 5}}, 3_000_000); err != nil {
		t.Errorf("24sa yokken: %v", err)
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
	ok := run(c, scs[0], time.UnixMilli(1_800_000_000_000), 3)
	if ok.err != nil || ok.source != "1m" || !gotCookie || !ok.pass() {
		t.Fatalf("ok senaryo: %+v cookie=%v", ok, gotCookie)
	}
	bad := run(c, scs[1], time.UnixMilli(1_800_000_000_000), 3)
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

func TestClientRows(t *testing.T) {
	var gotQuery string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotQuery = r.URL.RawQuery
		_, _ = w.Write([]byte(`{"meta":{"source":"1h"},"data":{"logs":3500000}}`))
	}))
	defer srv.Close()
	c := &client{base: srv.URL, http: &http.Client{}}
	n, err := c.rows(time.UnixMilli(1_800_000_000_000), 24*time.Hour)
	if err != nil || n != 3_500_000 {
		t.Fatalf("rows = %d %v", n, err)
	}
	if gotQuery != "from=1799913600000&to=1800000000000" {
		t.Errorf("sorgu %q", gotQuery)
	}
}
