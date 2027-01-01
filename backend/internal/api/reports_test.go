package api

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/report"
	"kyr-analyzer/backend/internal/store"
)

func TestReportEndpoints(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	if w := e.do("GET", "/api/reports/pdf", "", "", ck); w.Code != 503 {
		t.Fatalf("servissiz: %d", w.Code)
	}
	var mailErr error
	e.reports = &report.Service{Src: e.fs, Path: filepath.Join(t.TempDir(), "reports.json"), Loc: time.UTC, Now: e.nowFn,
		Log:  slog.New(slog.NewTextHandler(io.Discard, nil)),
		Mail: func(context.Context, []string, string, string, string, []byte) error { return mailErr }}
	e.rebuild()
	if w := e.do("GET", "/api/reports/pdf", "", "", nil); w.Code != 401 {
		t.Fatalf("oturumsuz: %d", w.Code)
	}
	w := e.do("GET", "/api/reports/pdf?range=24h&download=1", "", "", ck)
	if w.Code != 200 || w.Header().Get("Content-Type") != "application/pdf" || !strings.HasPrefix(w.Header().Get("Content-Disposition"), "attachment") || !strings.HasPrefix(w.Body.String(), "%PDF-") {
		t.Fatalf("pdf: %d %v", w.Code, w.Header())
	}
	if w := e.do("GET", "/api/reports/pdf?rows=5000", "", "", ck); w.Code != 400 {
		t.Fatalf("rows: %d", w.Code)
	}
	viewer := e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/reports/pdf", "", "", viewer); w.Code != 200 {
		t.Fatalf("izleyici pdf: %d", w.Code)
	}
	if w := e.do("GET", "/api/reports/schedules", "", "", viewer); w.Code != 403 {
		t.Fatalf("izleyici plan: %d", w.Code)
	}
	const js = "application/json"
	if w := e.do("POST", "/api/reports/schedules", js, `{"name":"x","every":"weekly","hour":8}`, ck); w.Code != 400 {
		t.Fatalf("geçersiz plan: %d", w.Code)
	}
	w = e.do("POST", "/api/reports/schedules", js, `{"name":"Haftalık","every":"weekly","weekday":1,"hour":8,"query":"action=deny","to":[],"enabled":true}`, ck)
	if w.Code != 201 {
		t.Fatalf("oluştur: %d %s", w.Code, w.Body)
	}
	id := decode(t, w)["data"].(map[string]any)["id"].(string)
	if w := e.do("PUT", "/api/reports/schedules/"+id, js, `{"name":"Günlük","every":"daily","hour":9,"to":[],"enabled":false}`, ck); w.Code != 200 {
		t.Fatalf("güncelle: %d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/api/reports/schedules/"+id+"/send", js, "", ck); w.Code != 204 {
		t.Fatalf("gönder: %d %s", w.Code, w.Body)
	}
	mailErr = report.ErrNoEmail
	if w := e.do("POST", "/api/reports/schedules/"+id+"/send", js, "", ck); w.Code != 400 {
		t.Fatalf("e-posta yok: %d", w.Code)
	}
	mailErr = errors.New("535 auth")
	if w := e.do("POST", "/api/reports/schedules/"+id+"/send", js, "", ck); w.Code != 502 || !strings.Contains(w.Body.String(), "535 auth") {
		t.Fatalf("posta hatası: %d %s", w.Code, w.Body)
	}
	if w := e.do("GET", "/api/reports/schedules", "", "", ck); !strings.Contains(w.Body.String(), `"name":"Günlük"`) || !strings.Contains(w.Body.String(), `"email_ready":false`) {
		t.Fatalf("liste: %s", w.Body)
	}
	if w := e.do("DELETE", "/api/reports/schedules/"+id, "", "", ck); w.Code != 204 {
		t.Fatalf("sil: %d", w.Code)
	}
	if w := e.do("DELETE", "/api/reports/schedules/"+id, "", "", ck); w.Code != 404 {
		t.Fatalf("ikinci sil: %d", w.Code)
	}
}

type fakeAnom struct {
	scanErr, setErr error
	got             [4]string
}

func (f *fakeAnom) Scan(context.Context) error { return f.scanErr }
func (f *fakeAnom) Status(context.Context) anomaly.Status {
	return anomaly.Status{Enabled: true, LastScan: time.UnixMilli(5000)}
}
func (f *fakeAnom) Habits(_ context.Context, ips []string, list []store.Anomaly) ([]anomaly.Habit, error) {
	return []anomaly.Habit{{Entity: strings.Join(ips, ","), Role: anomaly.RoleScanner, Days: len(list), Covered: []string{}, Open: []string{}}}, nil
}

func (f *fakeAnom) Suggest(context.Context) ([]anomaly.Suggestion, error) {
	return []anomaly.Suggestion{{Entity: "10.0.0.1", Role: anomaly.RoleDC, Kinds: []anomaly.SuggestKind{{Kind: anomaly.Lateral, Count: 2}}, Days: 6, Targets: 60, Clients: 43, Last: time.UnixMilli(5000)}}, nil
}
func (f *fakeAnom) SetStatus(_ context.Context, id, status, note, by string) (store.Anomaly, error) {
	f.got = [4]string{id, status, note, by}
	return store.Anomaly{ID: id, Status: status, Note: note, UpdatedBy: by}, f.setErr
}

func TestAnomalyEndpoints(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	e.fs.anomalies = []store.Anomaly{{ID: "a1", Kind: "port_scan", Severity: "critical", Status: "open", Details: `{"targets":40}`}}
	if w := e.do("GET", "/api/anomalies", "", "", ck); w.Code != 200 || !strings.Contains(w.Body.String(), `"enabled":false`) {
		t.Fatalf("motorsuz: %d %s", w.Code, w.Body)
	}
	const js = "application/json"
	if w := e.do("POST", "/api/anomalies/scan", js, "", ck); w.Code != 503 {
		t.Fatalf("motorsuz tarama: %d", w.Code)
	}
	an := &fakeAnom{}
	e.anom = an
	e.rebuild()
	w := e.do("GET", "/api/anomalies", "", "", ck)
	for _, want := range []string{`"id":"a1"`, `"targets":40`, `"enabled":true`, `"last_scan":5000`} {
		if !strings.Contains(w.Body.String(), want) {
			t.Errorf("%s yok: %s", want, w.Body)
		}
	}
	if decode(t, w)["data"].(map[string]any)["risk"].(float64) <= 0 {
		t.Error("risk 0")
	}
	if w := e.do("PATCH", "/api/anomalies/a1", js, `{"status":"ack","note":"bakıyorum"}`, ck); w.Code != 200 || an.got != [4]string{"a1", "ack", "bakıyorum", "admin"} {
		t.Fatalf("patch: %d %v", w.Code, an.got)
	}
	if w := e.do("PATCH", "/api/anomalies/a1", js, `{"status":"sil"}`, ck); w.Code != 400 {
		t.Errorf("durum: %d", w.Code)
	}
	if w := e.do("PATCH", "/api/anomalies/a1", js, `{"status":"ack","note":"`+strings.Repeat("a", 501)+`"}`, ck); w.Code != 400 {
		t.Errorf("not: %d", w.Code)
	}
	an.setErr = anomaly.ErrNotFound
	if w := e.do("PATCH", "/api/anomalies/zz", js, `{"status":"ack"}`, ck); w.Code != 404 {
		t.Errorf("yok: %d", w.Code)
	}
	if w := e.do("POST", "/api/anomalies/scan", js, "", ck); w.Code != 204 {
		t.Errorf("tarama: %d", w.Code)
	}
	an.scanErr = anomaly.ErrBusy
	if w := e.do("POST", "/api/anomalies/scan", js, "", ck); w.Code != 409 {
		t.Errorf("meşgul: %d", w.Code)
	}
	viewer := e.loginAs(t, "izle", "dogru")
	if w := e.do("PATCH", "/api/anomalies/a1", js, `{"status":"ack"}`, viewer); w.Code != 403 {
		t.Errorf("izleyici: %d", w.Code)
	}
}
