package api

import (
	"context"
	"encoding/json"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

func (f *fakeStore) Exposed(ctx context.Context, from, now time.Time, _ []string) ([]store.ExposedService, map[string]time.Time, error) {
	f.exposedFrom = from
	old := now.Add(-60 * day)
	return []store.ExposedService{
		{Devid: "FG1", IP: "10.0.0.5", Port: 3389, Proto: 6, Ports: 1, Policies: []string{"12|a|b"}, Answered: 1, First: now.Add(-day), Last: now},
		{Devid: "FG1", IP: "10.0.0.6", Port: 22, Proto: 6, Ports: 1, First: old, Last: now},
		{Devid: "FG1", IP: "10.0.0.7", Port: 443, Proto: 6, Ports: 1, Answered: 9, Attacks: 3, First: old, Last: now},
		{Devid: "FG1", IP: "10.0.0.8", Port: 443, Proto: 17, Ports: 1, Answered: 9, AttacksPassed: 1, Attacks: 1, First: old, Last: now},
		{Devid: "YENI", IP: "10.0.0.9", Port: 443, Proto: 6, Ports: 1, Answered: 9, First: now.Add(-day), Last: now},
	}, map[string]time.Time{"FG1": old, "YENI": now.Add(-day)}, f.wait(ctx)
}

func TestExposedAPI(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	w := e.do("GET", "/api/exposed?days=7", "", "", ck)
	var v struct {
		Data struct {
			Days     int
			Services []exposedJSON
		}
	}
	if err := json.Unmarshal(w.Body.Bytes(), &v); err != nil || w.Code != 200 {
		t.Fatalf("%d %s %v", w.Code, w.Body, err)
	}
	l := v.Data.Services
	for i, want := range []string{"high", "medium", "medium", "high", "low"} {
		if l[i].Risk != want || l[i].New != (i == 0) {
			t.Errorf("%s: risk %s, yeni %v", l[i].IP, l[i].Risk, l[i].New)
		}
	}
	if p := l[0].Policies; l[0].Group != "remote" || len(p) != 1 || p[0].ID != 12 || p[0].Name != "a|b" || l[3].Proto != "udp" {
		t.Errorf("servis = %+v", l[0])
	}
	if v.Data.Days != 7 || !e.fs.exposedFrom.Equal(fixedNow.Add(-7*day)) {
		t.Errorf("dönem = %d %v", v.Data.Days, e.fs.exposedFrom)
	}
	if w := e.do("GET", "/api/exposed?days=8", "", "", ck); w.Code != 400 {
		t.Errorf("geçersiz dönem = %d", w.Code)
	}
	if w := e.do("GET", "/api/exposed", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz = %d", w.Code)
	}
}
