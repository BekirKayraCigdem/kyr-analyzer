package api

import (
	"bytes"
	"context"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/geoip"
)

type nopImp struct{}

func (nopImp) ImportCountry(ctx context.Context, rows func(func(geoip.CountryRow) error) error) (int, error) {
	n := 0
	return n, rows(func(geoip.CountryRow) error { n++; return nil })
}
func (nopImp) ImportASN(ctx context.Context, rows func(func(geoip.ASNRow) error) error) (int, error) {
	n := 0
	return n, rows(func(geoip.ASNRow) error { n++; return nil })
}

// fakeGeo gerçek Updater'ı sarar; busy açıkken Start ErrBusy verir.
type fakeGeo struct {
	*geoip.Updater
	busy     bool
	notReady bool
	started  int
}

func newFakeGeo(t *testing.T) *fakeGeo {
	u := geoip.NewUpdater(t.TempDir(), nopImp{}, func(context.Context) bool { return true },
		func() time.Time { return fixedNow }, "http://127.0.0.1:1/", http.DefaultClient)
	t.Cleanup(u.Close)
	return &fakeGeo{Updater: u}
}

func (f *fakeGeo) Start(ctx context.Context) error {
	if f.notReady {
		return geoip.ErrNotReady
	}
	if f.busy {
		return geoip.ErrBusy
	}
	f.started++
	return nil
}

func multipartBody(t *testing.T, field, name string, data []byte) (string, *bytes.Buffer) {
	t.Helper()
	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	fw, err := mw.CreateFormFile(field, name)
	if err != nil {
		t.Fatal(err)
	}
	_, _ = fw.Write(data)
	_ = mw.Close()
	return mw.FormDataContentType(), &buf
}

func (e *env) upload(ck *http.Cookie, field, name string, data []byte, t *testing.T) *httptest.ResponseRecorder {
	ct, body := multipartBody(t, field, name, data)
	r := httptest.NewRequest("POST", "/api/geoip/upload", body)
	r.Header.Set("Content-Type", ct)
	if ck != nil {
		r.AddCookie(ck)
	}
	w := httptest.NewRecorder()
	e.h.ServeHTTP(w, r)
	return w
}

func TestGeoipUpload_Rejects(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	good, err := os.ReadFile(filepath.Join("..", "geoip", "testdata", "dbip-country-lite-2026-12.csv.gz"))
	if err != nil {
		t.Fatal(err)
	}

	w := e.upload(ck, "file", "evil.csv", good, t)
	if w.Code != 400 || decode(t, w)["error"] != "Dosya adı tanınmadı (dbip-…-lite-YYYY-AA biçiminde olmalı)" {
		t.Fatalf("yanlış ad: %d %s", w.Code, w.Body)
	}
	w = e.upload(ck, "file", "dbip-country-lite-2026-12.csv", bytes.Repeat([]byte{0x00, 0xff, 0x13, 0x37, 0xa5}, 400), t)
	if w.Code != 400 || len(decode(t, w)["error"].(string)) < len("Dosya geçersiz: ") {
		t.Fatalf("ikili: %d %s", w.Code, w.Body)
	}
	if v := e.geo.Status().Sets[geoip.SetCountry].Version; v != "" {
		t.Errorf("Status değişti: %q", v)
	}
	if w := e.upload(ck, "other", "dbip-country-lite-2026-12.csv.gz", good, t); w.Code != 400 {
		t.Errorf("alan yok: %d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/api/geoip/upload", "application/json", `{}`, ck); w.Code != 400 {
		t.Errorf("multipart değil: %d %s", w.Code, w.Body)
	}

	// Geçerli yükleme: 200 ve güncel durum.
	w = e.upload(ck, "file", "dbip-country-lite-2026-12.csv.gz", good, t)
	if w.Code != 200 {
		t.Fatalf("geçerli: %d %s", w.Code, w.Body)
	}
	d := decode(t, w)["data"].(map[string]any)
	c := d["sets"].(map[string]any)["country"].(map[string]any)
	if c["version"] != "2026-12" || c["loaded_at"] == nil || d["auto_update"] != true {
		t.Errorf("durum: %v", d)
	}

	// İzleyici 403.
	if w := e.upload(e.loginAs(t, "izle", "dogru"), "file", "dbip-country-lite-2026-12.csv.gz", good, t); w.Code != 403 {
		t.Errorf("izleyici: %d", w.Code)
	}
}

func TestGeoipGetAndUpdate(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/geoip", "", "", ck)
	d := decode(t, w)["data"].(map[string]any)
	if w.Code != 200 || d["last_check"] != nil || d["running"] != false {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if c := d["sets"].(map[string]any)["city"].(map[string]any); c["version"] != "" || c["loaded_at"] != nil {
		t.Errorf("city: %v", c)
	}
	w = e.do("POST", "/api/geoip/update", "", "", ck)
	if w.Code != 202 || w.Body.String() != `{"data":{"started":true}}` || e.geo.started != 1 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestGeoipUpdate_Conflict(t *testing.T) {
	e := newEnv(t)
	e.geo.busy = true
	w := e.do("POST", "/api/geoip/update", "", "", e.login(t))
	if w.Code != 409 || decode(t, w)["error"] != "Güncelleme zaten sürüyor" {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestSystem_GeoipFields(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	d := decode(t, e.do("GET", "/api/system", "", "", ck))["data"].(map[string]any)
	if v, ok := d["geoip_version"]; !ok || v != "" {
		t.Errorf("geoip_version: %v", v)
	}
	if v, ok := d["geoip_error"]; !ok || v != "" {
		t.Errorf("geoip_error: %v", v)
	}
	good, _ := os.ReadFile(filepath.Join("..", "geoip", "testdata", "dbip-country-lite-2026-12.csv.gz"))
	if w := e.upload(ck, "file", "dbip-country-lite-2026-12.csv.gz", good, t); w.Code != 200 {
		t.Fatal(w.Body)
	}
	d = decode(t, e.do("GET", "/api/system", "", "", ck))["data"].(map[string]any)
	if d["geoip_version"] != "2026-12" {
		t.Errorf("geoip_version: %v", d["geoip_version"])
	}
}

func TestGeoip_NotReady503(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	good, err := os.ReadFile(filepath.Join("..", "geoip", "testdata", "dbip-country-lite-2026-12.csv.gz"))
	if err != nil {
		t.Fatal(err)
	}
	e.geo.notReady = true
	e.geo.SetReadyFunc(func() bool { return false })
	if w := e.do("POST", "/api/geoip/update", "", "", ck); w.Code != 503 || decode(t, w)["error"] != "IP veritabanı hazır değil" {
		t.Errorf("update: %d %s", w.Code, w.Body)
	}
	if w := e.upload(ck, "file", "dbip-country-lite-2026-12.csv.gz", good, t); w.Code != 503 || decode(t, w)["error"] != "IP veritabanı hazır değil" {
		t.Errorf("upload: %d %s", w.Code, w.Body)
	}
	if e.geo.Status().Sets[geoip.SetCountry].Version != "" {
		t.Error("veri yüklenmemeliydi")
	}
}
