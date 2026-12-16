package api

import (
	"context"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/retention"
)

type fakeArchives struct {
	list       []retention.ArchiveInfo
	err        error // sonraki Restore/Delete hatası
	restored   string
	until      time.Time
	released   string
	deleted    string
	restoreHit int
}

func (f *fakeArchives) Archive(context.Context, string) error { return nil }
func (f *fakeArchives) Restore(context.Context, string) error { return nil }
func (f *fakeArchives) RestorePinned(_ context.Context, id string, until time.Time) error {
	f.restoreHit++
	if f.err != nil {
		return f.err
	}
	f.restored, f.until = id, until
	return nil
}
func (f *fakeArchives) Release(_ context.Context, id string) error { f.released = id; return nil }
func (f *fakeArchives) Pinned(context.Context) (map[string]time.Time, error) {
	return nil, nil
}
func (f *fakeArchives) List(context.Context) ([]retention.ArchiveInfo, error) { return f.list, nil }
func (f *fakeArchives) Delete(_ context.Context, id string) error {
	if f.err != nil {
		return f.err
	}
	f.deleted = id
	return nil
}

func TestArchivesAPI_ListShape(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	until := fixedNow.Add(time.Hour)
	e.arch.list = []retention.ArchiveInfo{
		{ID: "20261208", Day: "2026-12-08", Bytes: 1234, CreatedAt: fixedNow, Restored: true, KeepUntil: &until},
		{ID: "20261207", Day: "2026-12-07", Bytes: 99, CreatedAt: fixedNow},
	}
	w := e.do("GET", "/api/archives", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	b := w.Body.String()
	for _, want := range []string{`"data":[{"id":"20261208","day":"2026-12-08","bytes":1234,"created_at":`, `"restored":true,"keep_until":"`, `"restored":false,"keep_until":null`} {
		if !strings.Contains(b, want) {
			t.Errorf("%q yok: %s", want, b)
		}
	}
	e.arch.list = nil
	if w := e.do("GET", "/api/archives", "", "", ck); strings.TrimSpace(w.Body.String()) != `{"data":[]}` {
		t.Errorf("boş liste: %s", w.Body)
	}
}

func TestArchivesAPI_AdminOnly(t *testing.T) {
	e := newEnv(t)
	viewer := e.loginAs(t, "izle", "dogru")
	for _, c := range [][2]string{{"GET", "/api/archives"}, {"POST", "/api/archives/20261208/restore"}, {"POST", "/api/archives/20261208/release"}, {"DELETE", "/api/archives/20261208"}} {
		if w := e.do(c[0], c[1], jsonCT, `{}`, viewer); w.Code != 403 {
			t.Errorf("%s %s izleyici = %d", c[0], c[1], w.Code)
		}
		if w := e.do(c[0], c[1], jsonCT, `{}`, nil); w.Code != 401 {
			t.Errorf("%s %s oturumsuz = %d", c[0], c[1], w.Code)
		}
	}
}

func TestArchivesAPI_Restore(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	w := e.do("POST", "/api/archives/20261208/restore", jsonCT, `{"keep_days":7}`, ck)
	if w.Code != 202 || e.arch.restored != "20261208" || !e.arch.until.Equal(fixedNow.Add(7*24*time.Hour)) {
		t.Fatalf("%d %s %v", w.Code, w.Body, e.arch.until)
	}
	// Gövdesiz istek varsayılan 7 gün.
	e.arch.restored = ""
	if w := e.do("POST", "/api/archives/20261207/restore", "", "", ck); w.Code != 202 || !e.arch.until.Equal(fixedNow.Add(7*24*time.Hour)) {
		t.Fatalf("gövdesiz: %d %s", w.Code, w.Body)
	}
	for _, c := range []struct{ id, body string }{
		{"20261208", `{"keep_days":0}`}, {"20261208", `{"keep_days":31}`}, {"20261208", `{"keep_days":-1}`},
		{"20261208", `{"keep_days":"x"}`}, {"2026121", `{"keep_days":7}`}, {"20261340", `{"keep_days":7}`}, {"abcdefgh", `{}`},
	} {
		before := e.arch.restoreHit
		if w := e.do("POST", "/api/archives/"+c.id+"/restore", jsonCT, c.body, ck); w.Code != 400 || e.arch.restoreHit != before {
			t.Errorf("%s %s = %d", c.id, c.body, w.Code)
		}
	}
	for err, code := range map[error]int{retention.ErrActive: 409, retention.ErrNotFound: 404} {
		e.arch.err = err
		if w := e.do("POST", "/api/archives/20261208/restore", jsonCT, `{"keep_days":3}`, ck); w.Code != code {
			t.Errorf("%v = %d", err, w.Code)
		}
	}
}

func TestArchivesAPI_ReleaseDeleteAndIDValidation(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("POST", "/api/archives/20261208/release", "", "", ck); w.Code != 204 || e.arch.released != "20261208" {
		t.Fatalf("release = %d", w.Code)
	}
	if w := e.do("DELETE", "/api/archives/20261208", "", "", ck); w.Code != 204 || e.arch.deleted != "20261208" {
		t.Fatalf("delete = %d", w.Code)
	}
	for err, code := range map[error]int{retention.ErrPinned: 409, retention.ErrNotFound: 404, retention.ErrUnsupported: 501} {
		e.arch.err = err
		if w := e.do("DELETE", "/api/archives/20261208", "", "", ck); w.Code != code {
			t.Errorf("%v = %d", err, w.Code)
		}
	}
	for _, id := range []string{"2026121", "..%2Fetc", "202612089", "2026121x"} {
		for _, m := range [][2]string{{"POST", "/restore"}, {"POST", "/release"}, {"DELETE", ""}} {
			if w := e.do(m[0], "/api/archives/"+id+m[1], jsonCT, `{}`, ck); w.Code != 400 && w.Code != 404 {
				t.Errorf("%s %s = %d", m[0], id+m[1], w.Code)
			}
		}
	}
	if w := e.do("DELETE", "/api/archives/2026121", "", "", ck); w.Code != 400 {
		t.Errorf("kısa id = %d", w.Code)
	}
	if w := e.do("DELETE", "/api/archives/..%2Fetc", "", "", ck); w.Code != 400 {
		t.Errorf("../etc = %d", w.Code)
	}
}

func TestArchivesAPI_Unavailable(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.arch = nil
	e.rebuild()
	if w := e.do("GET", "/api/archives", "", "", ck); w.Code != 503 {
		t.Fatalf("%d", w.Code)
	}
}
