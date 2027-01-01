package api

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) DeviceFlow(ctx context.Context, q query.Filter, src query.Source, _ time.Duration) ([]store.FlowPoint, error) {
	f.gotF, f.gotSrc = q, src
	return []store.FlowPoint{{Devid: "FG1", T: fixedNow.Add(-time.Hour), Logs: 5, Errors: 2}, {Devid: "SILINMIS", T: fixedNow, Logs: 1}}, f.wait(ctx)
}
func (f *fakeStore) DeviceSpans(ctx context.Context, _ query.Filter, _ query.Source, _ time.Duration) ([]store.DeviceSpan, error) {
	return []store.DeviceSpan{{Devid: "FG1", First: fixedNow.Add(-time.Hour), Last: fixedNow}}, f.wait(ctx)
}
func (f *fakeStore) DevicePerf(ctx context.Context, _ query.Filter, _ time.Duration) ([]store.PerfPoint, error) {
	return []store.PerfPoint{{Devid: "FG1", T: fixedNow.Add(-time.Hour), LastCPU: 9}, {Devid: "FG1", T: fixedNow, LastAt: fixedNow, CPU: 10, LastCPU: 20, Uptime: 60}}, f.wait(ctx)
}

func TestDeviceGaps(t *testing.T) {
	from, now := fixedNow.Add(-24*time.Hour), fixedNow
	at := func(h float64) time.Time { return from.Add(time.Duration(h * float64(time.Hour))) }
	d := store.DeviceRow{Status: "active", FirstSeen: from.Add(-time.Hour)}
	span := &store.DeviceSpan{First: at(1), Last: at(20), Gaps: [][2]time.Time{{at(5), at(6)}}}
	check := func(name string, got []gapJSON, want ...[2]float64) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("%s: %+v", name, got)
		}
		for i, w := range want {
			if got[i].From != ms(at(w[0])) || got[i].To != ms(at(w[1])) || got[i].Open != (w[1] == 24) {
				t.Errorf("%s[%d] = %+v", name, i, got[i])
			}
		}
	}
	gap := 10 * time.Minute
	check("baş, orta, son", deviceGaps(d, span, from, now.Add(time.Hour), now, gap), [2]float64{0, 1}, [2]float64{5, 6}, [2]float64{20, 24})
	check("hiç log yok", deviceGaps(d, nil, from, now, now, gap), [2]float64{0, 24})
	d.FirstSeen = at(1)
	check("ilk görülmeden önce", deviceGaps(d, span, from, at(20), now, gap), [2]float64{5, 6})
	d.FirstSeen = time.Unix(0, 0)
	check("hiç görülmedi", deviceGaps(d, nil, from, now, now, gap))
	d.FirstSeen, d.Status = from, "blocked"
	check("engelli", deviceGaps(d, nil, from, now, now, gap))
}

func TestDevicesHealthAPI(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	get := func(path string, out any) {
		t.Helper()
		w := e.do("GET", path, "", "", ck)
		if w.Code != http.StatusOK {
			t.Fatalf("%s = %d %s", path, w.Code, w.Body)
		}
		if err := json.Unmarshal(w.Body.Bytes(), &struct{ Data any }{out}); err != nil {
			t.Fatal(err)
		}
	}
	var h struct {
		Step, MinGap int64
		Devices      map[string]deviceHealthJSON
	}
	get("/api/device-health?"+rangeQ(24*time.Hour), &h)
	if d := h.Devices["FG1"]; len(h.Devices) != 1 || d.Errors != 2 || len(d.Points) != 1 || d.Points[0][1] != 5 || e.fs.gotSrc != query.Minute {
		t.Errorf("sağlık = %+v kaynak %v", h, e.fs.gotSrc)
	}
	get("/api/device-health?"+rangeQ(30*24*time.Hour), &h)
	if e.fs.gotSrc != query.Hour {
		t.Errorf("uzun aralık kaynağı = %v", e.fs.gotSrc)
	}
	var p struct{ Devices map[string]perfJSON }
	get("/api/device-perf?"+rangeQ(24*time.Hour), &p)
	if d := p.Devices["FG1"]; d.CPU != 20 || d.Boot != fixedNow.UnixMilli()-60_000 || len(d.Points) != 2 {
		t.Errorf("performans = %+v", p)
	}
	if w := e.do("GET", "/api/device-health?"+rangeQ(24*time.Hour), "", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("oturumsuz = %d", w.Code)
	}
}

func (f *fakeStore) Coverage(_ context.Context, from time.Time) ([]store.CoverageRow, error) {
	return []store.CoverageRow{{Devid: "PA", Family: "denied", Count: 2, Last: from}, {Devid: "PA", Family: "traffic", Count: 9, Last: from}}, nil
}

func TestCoverage(t *testing.T) {
	e := newEnv(t)
	d := decode(t, e.do("GET", "/api/coverage", "", "", e.login(t)))["data"].(map[string]any)
	pa := d["devices"].(map[string]any)["PA"].(map[string]any)
	if x := pa["traffic"].(map[string]any); d["days"] != 7.0 || len(pa) != 2 || x["count"] != 9.0 || int64(x["last"].(float64)) != fixedNow.Add(-7*24*time.Hour).UnixMilli() {
		t.Errorf("%+v", d)
	}
	if w := e.do("GET", "/api/coverage", "", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("girişsiz = %d", w.Code)
	}
}
