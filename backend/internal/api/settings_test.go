package api

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"kyr-analyzer/backend/internal/settings"
)

type fakeSettings struct {
	values  settings.Values
	applied map[string]string
	put     []map[string]any
	err     error
}

func (f *fakeSettings) Load(ctx context.Context) (settings.Values, error) {
	return f.values, f.err
}
func (f *fakeSettings) Applied(ctx context.Context) (map[string]string, error) {
	return f.applied, f.err
}
func (f *fakeSettings) Put(ctx context.Context, c map[string]any) error {
	if f.err != nil {
		return f.err
	}
	f.put = append(f.put, c)
	return nil
}

func TestSettingsSchema(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/settings/schema", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if strings.Contains(w.Body.String(), "_applied") || strings.Contains(w.Body.String(), "Validate") {
		t.Fatalf("sızıntı: %s", w.Body)
	}
	var out struct {
		Data struct {
			Defs []struct {
				Key  string          `json:"key"`
				Enum json.RawMessage `json:"enum"`
				Min  *int64          `json:"min"`
				Max  *int64          `json:"max"`
			} `json:"defs"`
			Presets map[string]map[string]any `json:"presets"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Data.Defs) != len(settings.Defs()) {
		t.Fatalf("defs sayısı %d", len(out.Data.Defs))
	}
	found := false
	for _, d := range out.Data.Defs {
		if d.Key == "retention.raw_days" {
			found = true
			if d.Max == nil || *d.Max != 3650 {
				t.Fatalf("max: %v", d.Max)
			}
		}
		if string(d.Enum) != "null" && !strings.HasPrefix(string(d.Enum), "[") {
			t.Fatalf("enum: %s", d.Enum)
		}
	}
	if !found || out.Data.Presets["long"]["compression.level"] != "9" {
		t.Fatalf("şema: %s", w.Body)
	}
}

func TestSettingsGet(t *testing.T) {
	e := newEnv(t)
	fs := e.set
	fs.values = settings.Defaults()
	fs.applied = map[string]string{"retention.raw_days": "30"}
	ck := e.login(t)
	w := e.do("GET", "/api/settings", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	d := decode(t, w)["data"].(map[string]any)
	if d["values"].(map[string]any)["retention.raw_days"] == nil && len(d["values"].(map[string]any)) == 0 {
		t.Fatalf("values: %s", w.Body)
	}
	if d["applied"].(map[string]any)["retention.raw_days"] != "30" {
		t.Fatalf("applied: %s", w.Body)
	}
	fs.applied = nil
	w = e.do("GET", "/api/settings", "", "", ck)
	if !strings.Contains(w.Body.String(), `"applied":{}`) {
		t.Fatalf("boş applied: %s", w.Body)
	}
	fs.err = errors.New("boom")
	if w = e.do("GET", "/api/settings", "", "", ck); w.Code != 500 {
		t.Fatalf("hata: %d", w.Code)
	}
}

func TestSettingsPut(t *testing.T) {
	const js = "application/json"
	e := newEnv(t)
	fs := e.set
	ck := e.login(t)

	if w := e.do("PUT", "/api/settings", js, `{}`, nil); w.Code != 401 {
		t.Fatalf("401: %d", w.Code)
	}
	if w := e.do("PUT", "/api/settings", "text/plain", `{}`, ck); w.Code != 415 {
		t.Fatalf("415: %d", w.Code)
	}
	if w := e.do("PUT", "/api/settings", js, `{"retention.raw_days":30,"compression.level":"9"}`, ck); w.Code != 204 || len(fs.put) != 1 {
		t.Fatalf("geçerli: %d %s %v", w.Code, w.Body, fs.put)
	}
	if v := fs.put[0]["retention.raw_days"]; v != int64(30) {
		t.Fatalf("normalize edilmiş değer: %#v", v)
	}
	fs.put = nil

	bad := []struct{ body, msg string }{
		{`{"retention.raw_days":30,"retention.minute_days":-1}`, "retention.minute_days: "},
		{`{"zzz":1}`, `bilinmeyen ayar: zzz`},
		{`{"retention.raw_days":30,"_applied.x":1}`, `bilinmeyen ayar: _applied.x`},
		{`{"compression.level":9}`, "compression.level: "},
		{`{"retention.raw_days":"x"}`, "retention.raw_days: "},
		{`{"retention.disk_cap_gb":0}`, "retention.disk_cap_gb: "},
		{`{"retention.disk_cap_gb":11}`, "retention.disk_cap_gb: "}, // DiskTotal=10 bayt -> sınır 0 GB
		{`[1]`, ""},
		{`null`, ""},
		{`{`, ""},
	}
	for _, c := range bad {
		w := e.do("PUT", "/api/settings", js, c.body, ck)
		msg, _ := decode(t, w)["error"].(string)
		if w.Code != 400 || !strings.HasPrefix(msg, c.msg) || msg == "" {
			t.Errorf("%s: %d %s", c.body, w.Code, w.Body)
		}
		if len(fs.put) != 0 {
			t.Fatalf("%s: yazıldı", c.body)
		}
	}
	// ilk geçersiz anahtar sıralı düzende kazanır
	w := e.do("PUT", "/api/settings", js, `{"retention.raw_days":-1,"compression.level":"7"}`, ck)
	if msg := decode(t, w)["error"].(string); !strings.HasPrefix(msg, "compression.level: ") {
		t.Fatalf("sıra: %s", msg)
	}
	// 64 KiB sınırı
	big := `{"filters.rules":[` + strings.Repeat(`{"type":"a","subtype":"b","action":"c"},`, 3000) + `{}]}`
	if w := e.do("PUT", "/api/settings", js, big, ck); w.Code != 400 {
		t.Fatalf("büyük: %d", w.Code)
	}
	// store hatası
	fs.err = errors.New("boom")
	if w := e.do("PUT", "/api/settings", js, `{"retention.raw_days":5}`, ck); w.Code != 500 {
		t.Fatalf("store hatası: %d", w.Code)
	}
}

func TestSettingsPutDiskCap(t *testing.T) {
	const js = "application/json"
	e := newEnv(t)
	fs := e.set
	e.fs.diskTotal = 500e9
	ck := e.login(t)
	if w := e.do("PUT", "/api/settings", js, `{"retention.disk_cap_gb":500}`, ck); w.Code != 204 || len(fs.put) != 1 {
		t.Fatalf("sınırda: %d %s", w.Code, w.Body)
	}
	if w := e.do("PUT", "/api/settings", js, `{"retention.disk_cap_gb":501}`, ck); w.Code != 400 {
		t.Fatalf("üstü: %d", w.Code)
	}
	if w := e.do("PUT", "/api/settings", js, `{"retention.disk_cap_gb":1}`, ck); w.Code != 204 {
		t.Fatalf("alt sınır: %d", w.Code)
	}
}

func TestSystemFields(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/system", "", "", ck)
	d := decode(t, w)["data"].(map[string]any)
	for k, want := range map[string]float64{"disk_cap": 0, "filtered_1h": 3, "filtered_24h": 7, "rejected_1h": 2, "rejected_24h": 9} {
		if v, ok := d[k]; !ok || v.(float64) != want {
			t.Fatalf("%s: %v, want %v", k, d[k], want)
		}
	}
}
