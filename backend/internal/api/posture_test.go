package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/store"
)

type memPosture struct{ dev *string }

func (memPosture) Put(context.Context, []store.PostureDay, time.Time) error { return nil }
func (m memPosture) History(_ context.Context, devid, _ string) ([]store.PostureDay, error) {
	*m.dev = devid
	return []store.PostureDay{{Day: "2000-01-01", Devid: devid, Score: 70}, {Day: fixedNow.UTC().Format(time.DateOnly), Devid: devid, Score: 1}}, nil
}

func TestPostureAPI(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	get := func(q string) (int, postureJSON) {
		t.Helper()
		var v struct{ Data postureJSON }
		w := e.do("GET", "/api/posture"+q, "", "", ck)
		if w.Code == 200 {
			if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil {
				t.Fatal(err)
			}
		}
		return w.Code, v.Data
	}
	if c, _ := get(""); c != 503 {
		t.Errorf("hizmet yokken %d", c)
	}
	var dev string
	e.fs.anomalies = []store.Anomaly{{Kind: anomaly.BruteForce, Entity: "1.2.3.4", Severity: anomaly.High, Status: anomaly.Open}}
	e.posture = &posture.Service{Src: e.fs, Hist: memPosture{&dev}, Now: func() time.Time { return e.clock }}
	e.rebuild()
	c, d := get("?days=90")
	if c != 200 || !d.HasData || d.Score >= 100 || len(d.Areas) != 6 || len(d.History) != 2 || d.History[0].Score != 70 || d.History[1].Score != d.Score || len(d.Reasons) == 0 || len(d.Devices) == 0 || dev != "" {
		t.Errorf("özet = %d %+v", c, d)
	}
	id := d.Devices[0].Devid
	if _, d = get("?devid=" + id); dev != id || len(d.Devices) != 1 {
		t.Errorf("tek cihaz = %q %+v", dev, d.Devices)
	}
	if _, d = get("?devid=" + id + "&devid=baska"); len(d.History) != 0 {
		t.Error("çoklu seçimde geçmiş döndü")
	}
	if c, _ := get("?days=7"); c != 400 {
		t.Errorf("geçersiz dönem %d", c)
	}
	if w := e.do("GET", "/api/posture", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz %d", w.Code)
	}
}
