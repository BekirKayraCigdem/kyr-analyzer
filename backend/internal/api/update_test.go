package api

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func (e *env) writeAgentStatus(t *testing.T, running string) {
	t.Helper()
	body := `{"agent_version":"1","agent_heartbeat":"` + fixedNow.Format(time.RFC3339) + `","current":{"hash":"abc","date":null,"subject":""},
"remote":{"hash":"","date":null,"subject":""},"behind":3,"commits":[],"last_check":{"at":null,"ok":false,"error":""},
"running":` + running + `,"last_jobs":[]}`
	if err := os.WriteFile(filepath.Join(e.agentDir, "status.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestUpdateStatus_AllRolesAndNoAgent(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/update/status", "", "", nil); w.Code != 401 {
		t.Errorf("oturumsuz: %d", w.Code)
	}
	w := e.do("GET", "/api/update/status", "", "", ck)
	if w.Code != 503 || decode(t, w)["error"] != "Güncelleme ajanı kurulu değil veya çalışmıyor" {
		t.Fatalf("ajan yok: %d %s", w.Code, w.Body)
	}
	e.writeAgentStatus(t, "null")
	w = e.do("GET", "/api/update/status", "", "", ck)
	d, _ := decode(t, w)["data"].(map[string]any)
	if w.Code != 200 || d["behind"] != float64(3) {
		t.Fatalf("durum: %d %s", w.Code, w.Body)
	}
}

func TestUpdateRequests_202_409_503(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for _, p := range []string{"/api/update/check", "/api/update/apply", "/api/backups"} {
		w := e.do("POST", p, "", "", ck)
		if w.Code != 503 || decode(t, w)["error"] != "Güncelleme ajanı kurulu değil veya çalışmıyor" {
			t.Errorf("%s ajan yok: %d %s", p, w.Code, w.Body)
		}
	}
	e.writeAgentStatus(t, "null")
	w := e.do("POST", "/api/update/apply", "", "", ck)
	if w.Code != 202 {
		t.Fatalf("apply: %d %s", w.Code, w.Body)
	}
	id := decode(t, w)["data"].(map[string]any)["job"].(string)
	b, err := os.ReadFile(filepath.Join(e.agentDir, "requests", id+".json"))
	if err != nil {
		t.Fatal(err)
	}
	var body map[string]string
	_ = json.Unmarshal(b, &body)
	if body["job"] != "update" || body["requested_by"] != "admin" {
		t.Errorf("istek: %s", b)
	}
	for _, p := range []string{"/api/update/check", "/api/backups"} {
		w := e.do("POST", p, "", "", ck)
		if w.Code != 409 || decode(t, w)["error"] != "başka bir işlem sürüyor" {
			t.Errorf("%s meşgul: %d %s", p, w.Code, w.Body)
		}
	}
	_ = os.Remove(filepath.Join(e.agentDir, "requests", id+".json"))
	if w := e.do("POST", "/api/backups", "", "", ck); w.Code != 202 {
		t.Errorf("yedek: %d %s", w.Code, w.Body)
	}
}

func TestUpdateJobLog(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	id := "20261210-110000-abc123"
	_ = os.WriteFile(filepath.Join(e.agentDir, "jobs", id+".log"), []byte("merhaba\n"), 0o644)
	w := e.do("GET", "/api/update/jobs/"+id+"/log", "", "", ck)
	if w.Code != 200 || w.Body.String() != "merhaba\n" || !strings.HasPrefix(w.Header().Get("Content-Type"), "text/plain") {
		t.Errorf("log: %d %q %s", w.Code, w.Body, w.Header().Get("Content-Type"))
	}
	if w := e.do("GET", "/api/update/jobs/20261210-110000-zzzzzz/log", "", "", ck); w.Code != 404 {
		t.Errorf("yok: %d", w.Code)
	}
	if w := e.do("GET", "/api/update/jobs/bad/log", "", "", ck); w.Code != 400 {
		t.Errorf("bad: %d", w.Code)
	}
}

func TestBackupsAPI_ListAndDownload(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	name := "kyr-20261210-120000.zip"
	_ = os.WriteFile(filepath.Join(e.agentDir, "exports", name), []byte("PKzip"), 0o644)
	_ = os.WriteFile(filepath.Join(e.agentDir, "secret.zip"), []byte("x"), 0o644)

	w := e.do("GET", "/api/backups", "", "", ck)
	rows, _ := decode(t, w)["data"].([]any)
	if w.Code != 200 || len(rows) != 1 || rows[0].(map[string]any)["name"] != name {
		t.Fatalf("liste: %d %s", w.Code, w.Body)
	}
	w = e.do("GET", "/api/backups/"+name, "", "", ck)
	if w.Code != 200 || w.Body.String() != "PKzip" || w.Header().Get("Content-Type") != "application/zip" ||
		w.Header().Get("Content-Disposition") != `attachment; filename="`+name+`"` ||
		w.Header().Get("Cache-Control") != "no-store" {
		t.Fatalf("indir: %d %q %v", w.Code, w.Body, w.Header())
	}
	for _, n := range []string{"kyr-1.zip", "%2e%2e%2fkyr-20261210-120000.zip", "%2e%2e%2fsecret.zip", "..%2fsecret.zip"} {
		if w := e.do("GET", "/api/backups/"+n, "", "", ck); w.Code != 400 {
			t.Errorf("%s = %d", n, w.Code)
		}
	}
	if w := e.do("GET", "/api/backups/kyr-20200101-000000.zip", "", "", ck); w.Code != http.StatusNotFound {
		t.Errorf("yok: %d", w.Code)
	}
}

// deadlineRecorder SetWriteDeadline çağrılarını kaydeder (ResponseController için).
type deadlineRecorder struct {
	*httptest.ResponseRecorder
	deadlines []time.Time
}

func (d *deadlineRecorder) SetWriteDeadline(t time.Time) error {
	d.deadlines = append(d.deadlines, t)
	return nil
}

func TestBackupDownload_ClearsWriteDeadline(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	name := "kyr-20261210-120000.zip"
	_ = os.WriteFile(filepath.Join(e.agentDir, "exports", name), []byte("PKzip"), 0o644)
	r := httptest.NewRequest("GET", "/api/backups/"+name, nil)
	r.AddCookie(ck)
	w := &deadlineRecorder{ResponseRecorder: httptest.NewRecorder()}
	e.h.ServeHTTP(w, r)
	if w.Code != 200 || len(w.deadlines) != 1 || !w.deadlines[0].IsZero() {
		t.Errorf("deadline: %d %v", w.Code, w.deadlines)
	}
}
