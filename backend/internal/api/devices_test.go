package api

import (
	"context"
	"errors"
	"net/netip"
	"net/url"
	"testing"

	"kyr-analyzer/backend/internal/store"
)

// fakeDevices store.DeviceAdmin'in bellek içi taklididir.
type fakeDevices struct {
	meta     map[string]store.DeviceMeta // device_meta
	auto     map[string]bool             // yalnız devices'ta olanlar
	puts     []store.DeviceMeta
	delete   []string
	purged   []string
	purgeIP  netip.Addr
	purgeErr error
}

func newFakeDevices() *fakeDevices {
	return &fakeDevices{meta: map[string]store.DeviceMeta{}, auto: map[string]bool{}}
}

func (f *fakeDevices) Get(ctx context.Context, id string) (store.DeviceMeta, bool, error) {
	if m, ok := f.meta[id]; ok {
		return m, true, nil
	}
	if f.auto[id] {
		return store.DeviceMeta{DevID: id, SourceIP: netip.MustParseAddr("10.0.0.1"), Status: "active", Origin: "auto"}, true, nil
	}
	return store.DeviceMeta{}, false, nil
}
func (f *fakeDevices) Put(ctx context.Context, m store.DeviceMeta) error {
	f.meta[m.DevID] = m
	f.puts = append(f.puts, m)
	return nil
}
func (f *fakeDevices) Delete(ctx context.Context, id string) error {
	f.delete = append(f.delete, id)
	return nil
}
func (f *fakeDevices) Purge(ctx context.Context, id string, ip netip.Addr) error {
	if f.purgeErr != nil {
		return f.purgeErr
	}
	f.purged = append(f.purged, id)
	f.purgeIP = ip
	return nil
}

func TestDevicesCreate(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("POST", "/api/devices", jsonCT, `{"devid":"FGT60F0000000001","devname":"merkez","note":"n"}`, ck)
	if w.Code != 201 || decode(t, w)["data"].(map[string]any)["devid"] != "FGT60F0000000001" {
		t.Fatalf("devid: %d %s", w.Code, w.Body)
	}
	m := e.dev.meta["FGT60F0000000001"]
	if m.Origin != "manual" || m.Status != "active" || m.DevName != "merkez" || m.Note != "n" {
		t.Fatalf("meta = %+v", m)
	}
	// Yalnız IP: devid ip:<ip> olur.
	w = e.do("POST", "/api/devices", jsonCT, `{"source_ip":"192.168.1.254","devname":"","note":""}`, ck)
	if w.Code != 201 || decode(t, w)["data"].(map[string]any)["devid"] != "ip:192.168.1.254" {
		t.Fatalf("ip: %d %s", w.Code, w.Body)
	}
	if m := e.dev.meta["ip:192.168.1.254"]; m.SourceIP != netip.MustParseAddr("192.168.1.254") || m.Origin != "manual" {
		t.Fatalf("ip meta = %+v", m)
	}
	for body, want := range map[string]string{
		`{"devname":"x"}`:                    "cihaz kimliği veya kaynak IP gerekli",
		`{"source_ip":"300.1.1.1"}`:          "geçersiz IP adresi",
		`{"devid":"FG","source_ip":"bozuk"}`: "geçersiz IP adresi",
		`{"devid":"unknown"}`:                "geçersiz cihaz kimliği",
		`{"devid":"ip:1.2.3.4"}`:             "geçersiz cihaz kimliği",
	} {
		w = e.do("POST", "/api/devices", jsonCT, body, ck)
		if w.Code != 400 || decode(t, w)["error"] != want {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
	// Mevcut: meta'da da, yalnız devices'ta da 409.
	e.dev.auto["AUTO1"] = true
	for _, body := range []string{`{"devid":"FGT60F0000000001"}`, `{"devid":"AUTO1"}`, `{"source_ip":"192.168.1.254"}`} {
		w = e.do("POST", "/api/devices", jsonCT, body, ck)
		if w.Code != 409 || decode(t, w)["error"] != "cihaz zaten kayıtlı" {
			t.Errorf("%s: %d %s", body, w.Code, w.Body)
		}
	}
}

func TestDevicesPatch(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.dev.auto["AUTO1"] = true
	e.dev.meta["ip:10.1.1.1"] = store.DeviceMeta{DevID: "ip:10.1.1.1", SourceIP: netip.MustParseAddr("10.1.1.1"), Status: "active", Origin: "manual", Note: "eski"}

	// devices'ta olup meta'sı olmayan cihaz: meta oluşur, origin auto kalır.
	if w := e.do("PATCH", "/api/devices/AUTO1", jsonCT, `{"status":"blocked","note":"şüpheli"}`, ck); w.Code != 204 {
		t.Fatalf("auto: %d %s", w.Code, w.Body)
	}
	if m := e.dev.meta["AUTO1"]; m.Status != "blocked" || m.Note != "şüpheli" || m.Origin != "auto" || m.SourceIP.String() != "10.0.0.1" {
		t.Fatalf("meta = %+v", m)
	}
	// Verilmeyen alanlar korunur; ':' içeren kimlik PathEscape ile gelir.
	if w := e.do("PATCH", "/api/devices/"+url.PathEscape("ip:10.1.1.1"), jsonCT, `{"devname":"yeni"}`, ck); w.Code != 204 {
		t.Fatalf("ip: %d %s", w.Code, w.Body)
	}
	if m := e.dev.meta["ip:10.1.1.1"]; m.DevName != "yeni" || m.Note != "eski" || m.Status != "active" {
		t.Fatalf("ip meta = %+v", m)
	}
	if w := e.do("PATCH", "/api/devices/YOK", jsonCT, `{"note":"x"}`, ck); w.Code != 404 || decode(t, w)["error"] != "cihaz bulunamadı" {
		t.Fatalf("404: %d %s", w.Code, w.Body)
	}
	if w := e.do("PATCH", "/api/devices/AUTO1", jsonCT, `{"status":"kapali"}`, ck); w.Code != 400 {
		t.Fatalf("status: %d %s", w.Code, w.Body)
	}
}

func TestDevicesDeletePurgeConfirm(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.dev.auto["AUTO1"] = true
	e.dev.meta["ip:10.1.1.1"] = store.DeviceMeta{DevID: "ip:10.1.1.1", SourceIP: netip.MustParseAddr("10.1.1.1"), Status: "active", Origin: "manual"}

	if w := e.do("DELETE", "/api/devices/AUTO1", "", "", ck); w.Code != 204 {
		t.Fatalf("delete: %d %s", w.Code, w.Body)
	}
	if len(e.dev.delete) != 1 || len(e.dev.purged) != 0 {
		t.Fatalf("delete=%v purged=%v", e.dev.delete, e.dev.purged)
	}
	for _, q := range []string{"?purge=1", "?purge=1&confirm=BASKA"} {
		w := e.do("DELETE", "/api/devices/AUTO1"+q, "", "", ck)
		if w.Code != 400 || decode(t, w)["error"] != "onay için cihaz kimliğini yazın" {
			t.Errorf("%s: %d %s", q, w.Code, w.Body)
		}
	}
	if len(e.dev.delete) != 1 || len(e.dev.purged) != 0 {
		t.Fatalf("hatalı onayda yazım olmamalı: %v %v", e.dev.delete, e.dev.purged)
	}
	if w := e.do("DELETE", "/api/devices/AUTO1?purge=1&confirm=AUTO1", "", "", ck); w.Code != 202 {
		t.Fatalf("purge: %d %s", w.Code, w.Body)
	}
	if len(e.dev.delete) != 2 || len(e.dev.purged) != 1 || e.dev.purged[0] != "AUTO1" {
		t.Fatalf("delete=%v purged=%v", e.dev.delete, e.dev.purged)
	}
	id := url.PathEscape("ip:10.1.1.1")
	if w := e.do("DELETE", "/api/devices/"+id+"?purge=1&confirm="+id, "", "", ck); w.Code != 202 || e.dev.purgeIP.String() != "10.1.1.1" {
		t.Fatalf("ip purge: %d %s ip=%v", w.Code, w.Body, e.dev.purgeIP)
	}
	if w := e.do("DELETE", "/api/devices/YOK", "", "", ck); w.Code != 404 {
		t.Fatalf("404: %d", w.Code)
	}
}

func TestDevicesUnknownAndListShape(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("GET", "/api/devices/unknown", "", "", ck)
	row := decode(t, w)["data"].([]any)[0].(map[string]any)
	if w.Code != 200 || row["source_ip"] != "10.9.9.9" || row["devid"] != "FGX" || row["count"].(float64) != 7 || row["sample"] != "date=..." {
		t.Fatalf("unknown: %d %v", w.Code, row)
	}
	d := decode(t, e.do("GET", "/api/devices", "", "", ck))["data"].([]any)[0].(map[string]any)
	for _, k := range []string{"note", "status", "origin", "key_type", "devid", "logs_24h"} {
		if _, ok := d[k]; !ok {
			t.Errorf("alan yok: %s", k)
		}
	}
}

func TestDevicesDeletePurgeFailureKeepsDevice(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.dev.auto["AUTO1"] = true
	e.dev.purgeErr = errors.New("ch kapalı")
	if w := e.do("DELETE", "/api/devices/AUTO1?purge=1&confirm=AUTO1", "", "", ck); w.Code != 500 {
		t.Fatalf("purge hatası: %d %s", w.Code, w.Body)
	}
	if len(e.dev.delete) != 0 {
		t.Fatalf("temizlik başarısızken kayıt silinmemeli: %v", e.dev.delete)
	}
	if _, ok, _ := e.dev.Get(context.Background(), "AUTO1"); !ok {
		t.Fatal("cihaz hâlâ listelenmeli")
	}
	e.dev.purgeErr = nil
	if w := e.do("DELETE", "/api/devices/AUTO1?purge=1&confirm=AUTO1", "", "", ck); w.Code != 202 {
		t.Fatalf("yeniden deneme: %d", w.Code)
	}
}

func TestDevicesUnknownMethodNotAllowed(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for _, m := range []string{"POST", "PUT", "PATCH", "DELETE", "OPTIONS"} {
		w := e.do(m, "/api/devices/unknown", jsonCT, `{}`, ck)
		if w.Code != 405 || w.Header().Get("Allow") != "GET" {
			t.Errorf("%s: %d Allow=%q", m, w.Code, w.Header().Get("Allow"))
		}
	}
}

func TestDevicesCreateStatus(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("POST", "/api/devices", jsonCT, `{"devid":"B1","status":"blocked"}`, ck)
	if w.Code != 201 || e.dev.meta["B1"].Status != "blocked" {
		t.Fatalf("blocked: %d %s %+v", w.Code, w.Body, e.dev.meta["B1"])
	}
	w = e.do("POST", "/api/devices", jsonCT, `{"devid":"B2","status":"active"}`, ck)
	if w.Code != 201 || e.dev.meta["B2"].Status != "active" {
		t.Fatalf("active: %d %s", w.Code, w.Body)
	}
	w = e.do("POST", "/api/devices", jsonCT, `{"devid":"B3","status":"x"}`, ck)
	if w.Code != 400 || decode(t, w)["error"] != "durum active veya blocked olmalı" {
		t.Fatalf("bad: %d %s", w.Code, w.Body)
	}
	if _, ok := e.dev.meta["B3"]; ok {
		t.Fatal("bad status must not create")
	}
}

// Kimlik alanına yazılan IP, seri numarası değil IP kaydı olur.
func TestDevicesCreateIPInDevidField(t *testing.T) {
	for _, body := range []string{`{"devid":"10.1.1.254"}`, `{"devid":"10.1.1.254","source_ip":"10.1.1.254"}`} {
		e := newEnv(t)
		w := e.do("POST", "/api/devices", jsonCT, body, e.login(t))
		if m := e.dev.meta["ip:10.1.1.254"]; w.Code != 201 || m.SourceIP != netip.MustParseAddr("10.1.1.254") {
			t.Errorf("%s: %d %s %+v", body, w.Code, w.Body, e.dev.meta)
		}
	}
}
