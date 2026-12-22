package settings

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestNormalize_Errors(t *testing.T) {
	rules51 := "[" + strings.TrimSuffix(strings.Repeat(`{"type":"traffic"},`, 51), ",") + "]"
	cases := []struct{ name, key, raw string }{
		{"negatif", "retention.raw_days", `-1`},
		{"metin", "retention.raw_days", `"abc"`},
		{"ondalik", "retention.raw_days", `1.5`},
		{"ust sinir", "retention.raw_days", `3651`},
		{"alt sinir", "retention.minute_days", `0`},
		{"enum disi", "profile", `"huge"`},
		{"enum sayi", "compression.level", `3`},
		{"bool metin", "ingest.store_raw", `"yes"`},
		{"51 kural", "filters.rules", rules51},
		{"bos kural", "filters.rules", `[{}]`},
		{"bos alanli kural", "filters.rules", `[{"type":"","subtype":"","action":""}]`},
		{"kural tipi yanlis", "filters.rules", `{"type":"x"}`},
		{"bilinmeyen kural alani", "filters.rules", `[{"type":"x","foo":1}]`},
		{"bilinmeyen anahtar", "nope", `1`},
		{"_applied", "_applied.profile", `"x"`},
		{"cop", "retention.raw_days", `1 2`},
	}
	for _, c := range cases {
		if v, err := Normalize(c.key, json.RawMessage(c.raw)); err == nil {
			t.Errorf("%s: hata bekleniyordu, değer %v", c.name, v)
		}
	}
}

func TestNormalize_OK(t *testing.T) {
	if v, err := Normalize("retention.raw_days", json.RawMessage(`30`)); err != nil || v != int64(30) {
		t.Fatalf("int: %v %v", v, err)
	}
	// float64'te kaybolacak büyüklükte sayı tam kalmalı (sınır dışı olduğu için hata, ama yuvarlanmamalı).
	if _, err := Normalize("retention.raw_days", json.RawMessage(`9007199254740993`)); err == nil {
		t.Fatal("sınır dışı sayı kabul edildi")
	}
	if v, err := Normalize("ingest.store_raw", json.RawMessage(`false`)); err != nil || v != false {
		t.Fatalf("bool: %v %v", v, err)
	}
	if v, err := Normalize("compression.level", json.RawMessage(`"9"`)); err != nil || v != "9" {
		t.Fatalf("enum: %v %v", v, err)
	}
	v, err := Normalize("filters.rules", json.RawMessage(`[{"type":"traffic","subtype":"","action":"accept"},{"subtype":"dns"}]`))
	if err != nil {
		t.Fatal(err)
	}
	rs := v.([]Rule)
	if len(rs) != 2 || rs[0].Type != "traffic" || rs[0].Action != "accept" || rs[1].Subtype != "dns" {
		t.Fatalf("kurallar: %+v", rs)
	}
	if v, err := Normalize("filters.rules", json.RawMessage(`null`)); err != nil || len(v.([]Rule)) != 0 {
		t.Fatalf("null: %v %v", v, err)
	}
	if _, err := Normalize("filters.rules", json.RawMessage(`[{"type":"a"}`+strings.Repeat(`,{"type":"a"}`, 49)+`]`)); err != nil {
		t.Fatalf("50 kural kabul edilmeli: %v", err)
	}
}

func TestDefs(t *testing.T) {
	want := []string{"retention.raw_days", "retention.archive", "retention.archive_days", "retention.disk_cap_gb", "profile", "compression.level",
		"ingest.store_raw", "retention.minute_days", "retention.hour_days", "filters.rules", "devices.accept_mode", "geoip.auto_update", "anomaly.enabled", "anomaly.sensitivity"}
	ds := Defs()
	if len(ds) != len(want) {
		t.Fatalf("%d tanım", len(ds))
	}
	for i, d := range ds {
		if d.Key != want[i] {
			t.Errorf("sıra %d: %s, want %s", i, d.Key, want[i])
		}
		if l, ok := Lookup(d.Key); !ok || l.Key != d.Key {
			t.Errorf("Lookup(%s)", d.Key)
		}
	}
	// Defs dönüşü kayıt defterini değiştirmemeli.
	ds[0].Key = "x"
	if Defs()[0].Key != want[0] {
		t.Error("Defs kopya dönmüyor")
	}
	if _, ok := Lookup("nope"); ok {
		t.Error("bilinmeyen anahtar bulundu")
	}
	if len(ProfilePresets) != 3 {
		t.Fatalf("presets: %v", ProfilePresets)
	}
	long := ProfilePresets["long"]
	if long["compression.level"] != "9" || long["ingest.store_raw"] != false {
		t.Errorf("long: %v", long)
	}
	if ProfilePresets["detailed"]["retention.minute_days"] != int64(180) {
		t.Errorf("detailed: %v", ProfilePresets["detailed"])
	}
	// Önayar değerleri kendi tanımlarından geçmeli.
	for p, m := range ProfilePresets {
		for k, v := range m {
			b, _ := json.Marshal(v)
			if _, err := Normalize(k, b); err != nil {
				t.Errorf("%s/%s: %v", p, k, err)
			}
		}
	}
}

func TestMerge(t *testing.T) {
	d := Values{"a": int64(1), "b": int64(2)}
	got := Merge(d, Values{"b": int64(5), "zzz": int64(9)})
	if got["a"] != int64(1) || got["b"] != int64(5) {
		t.Fatalf("got %v", got)
	}
	if _, ok := got["zzz"]; ok {
		t.Fatal("bilinmeyen anahtar atlanmalı")
	}
	if d["b"] != int64(2) {
		t.Fatal("defaults değişti")
	}
}

func TestDefaultsPassNormalize(t *testing.T) {
	for _, d := range Defs() {
		b, err := json.Marshal(d.Default)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := Normalize(d.Key, b); err != nil {
			t.Errorf("%s varsayılanı Normalize'dan geçmiyor: %v", d.Key, err)
		}
	}
	if v, err := Normalize("retention.disk_cap_gb", json.RawMessage(`0`)); err != nil || v != int64(0) {
		t.Errorf("disk_cap_gb 0 (hesaplanmadı) kabul edilmeli: %v %v", v, err)
	}
	if _, err := Normalize("retention.disk_cap_gb", json.RawMessage(`-1`)); err == nil {
		t.Error("disk_cap_gb -1 reddedilmeli")
	}
}

func TestDefsDoNotShareMutableState(t *testing.T) {
	ds := Defs()
	for i := range ds {
		if len(ds[i].Enum) > 0 {
			ds[i].Enum[0].Value = "x"
		}
		if ds[i].Min != nil {
			*ds[i].Min = 999
		}
	}
	d, _ := Lookup("profile")
	if d.Enum[0].Value == "x" {
		t.Error("Enum paylaşılıyor")
	}
	d, _ = Lookup("retention.minute_days")
	if *d.Min != 1 {
		t.Error("Min paylaşılıyor")
	}
}
