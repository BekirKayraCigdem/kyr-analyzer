package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) UploadReport(ctx context.Context, from, now time.Time, _ []string) (store.UploadReport, error) {
	return store.UploadReport{Total: 900, Prev: 300, HostCount: 1, Since: from.Add(-20 * day), Days: []store.UploadDay{{Day: now, Bytes: 900}}, Channels: []store.Named{{Name: "web", Bytes: 900}},
		Hosts: []store.UploadHost{{IP: "10.0.0.5", Bytes: 900}},
		Dests: []store.UploadDest{{Key: "AS1", Org: "Yeni", First: from.Add(time.Hour)}, {Key: "AS2", Org: "Eski", First: from.Add(-time.Hour)}, {First: time.Time{}}}}, f.wait(ctx)
}
func (f *fakeStore) UploadDetail(ctx context.Context, src string, _, _ time.Time, _ []string) (store.UploadDetail, error) {
	f.uploadSrc = src
	return store.UploadDetail{Dests: []store.UploadDest{{Key: "AS1"}}}, f.wait(ctx)
}
func (f *fakeStore) FileEvents(ctx context.Context, src string, _, now time.Time, _ []string, _ int) ([]store.FileEvent, error) {
	f.uploadSrc = src
	return []store.FileEvent{{Ts: now, IP: "10.0.0.5", File: "a.pdf", Action: "blocked"}, {Ts: now, Action: "pass"}}, f.wait(ctx)
}

func TestUploadsAPI(t *testing.T) {
	e := newEnv(t)
	e.fs.anomalies = []store.Anomaly{{Kind: anomaly.SlowUpload, Entity: "10.0.0.5", Status: anomaly.Open}, {Kind: anomaly.PortScan, Entity: "10.0.0.5", Status: anomaly.Open}, {Kind: anomaly.UploadSpike, Entity: "10.0.0.5", Status: anomaly.Resolved}}
	ck := e.loginAs(t, "izle", "dogru")
	var v struct {
		Data struct {
			Total   uint64
			HasPrev bool `json:"has_prev"`
			Hosts   []uploadHostJSON
			Dests   []uploadDestJSON
			Files   []fileEventJSON
		}
	}
	get := func(path string) {
		t.Helper()
		w := e.do("GET", path, "", "", ck)
		if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
			t.Fatalf("%s: %d %s %v", path, w.Code, w.Body, err)
		}
	}
	get("/api/uploads?days=7")
	if d := v.Data; d.Total != 900 || !d.HasPrev || len(d.Hosts) != 1 || len(d.Hosts[0].Anomalies) != 1 || len(d.Dests) != 3 || !d.Dests[0].New || d.Dests[1].New || d.Dests[2].New {
		t.Errorf("özet = %+v", d)
	}
	get("/api/uploads?days=30") // önceki 30 günün tamamı kayıtlı değil
	if v.Data.HasPrev {
		t.Error("eksik önceki dönem karşılaştırıldı")
	}
	get("/api/uploads/detail?ip=::ffff:10.0.0.5")
	if e.fs.uploadSrc != "10.0.0.5" {
		t.Errorf("adres = %q", e.fs.uploadSrc)
	}
	get("/api/uploads/files")
	if f := v.Data.Files; len(f) != 2 || !f[0].Blocked || f[1].Blocked || e.fs.uploadSrc != "" {
		t.Errorf("dosyalar = %+v", f)
	}
	for _, x := range []string{"/api/uploads?days=2", "/api/uploads/detail", "/api/uploads/detail?ip=x", "/api/uploads/files?ip=x"} {
		if w := e.do("GET", x, "", "", ck); w.Code != 400 {
			t.Errorf("%s = %d", x, w.Code)
		}
	}
	for _, x := range []string{"/api/uploads", "/api/uploads/detail?ip=10.0.0.5", "/api/uploads/files"} {
		if w := e.do("GET", x, "", "", nil); w.Code != 401 {
			t.Errorf("oturumsuz %s = %d", x, w.Code)
		}
	}
}
