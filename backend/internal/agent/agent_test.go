package agent

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

var t0 = time.Date(2026, 12, 10, 12, 0, 0, 0, time.UTC)

func newClient(t *testing.T) *Client {
	t.Helper()
	d := t.TempDir()
	for _, s := range []string{"requests", "jobs", "exports"} {
		if err := os.Mkdir(filepath.Join(d, s), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	return &Client{Dir: d, Now: func() time.Time { return t0 }}
}

func writeStatus(t *testing.T, c *Client, heartbeat time.Time, running string) {
	t.Helper()
	body := `{"agent_version":1,"agent_heartbeat":"` + heartbeat.Format(time.RFC3339) + `",
"current":{"hash":"abc","date":"2026-12-09T10:00:00Z","subject":"s"},
"remote":{"hash":"","date":null,"subject":""},"behind":2,
"commits":[{"hash":"def","date":null,"subject":"x"}],
"last_check":{"at":null,"ok":false,"error":""},"running":` + running + `,
"last_jobs":[{"id":"20261210-110000-abc123","job":"backup","ok":true,"started":"2026-12-10T11:00:00Z","finished":"2026-12-10T11:01:00Z","requested_by":"admin","prev":"","new":"","error":""}]}`
	if err := os.WriteFile(filepath.Join(c.Dir, "status.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
}

func TestStatus_NoFileOrStaleIsNoAgent(t *testing.T) {
	c := newClient(t)
	if _, err := c.Status(); !errors.Is(err, ErrNoAgent) {
		t.Fatalf("dosya yok: %v", err)
	}
	writeStatus(t, c, t0.Add(-7*time.Hour-time.Minute), "null")
	if _, err := c.Status(); !errors.Is(err, ErrNoAgent) {
		t.Fatalf("bayat: %v", err)
	}
	writeStatus(t, c, t0.Add(-6*time.Hour), "null")
	st, err := c.Status()
	if err != nil {
		t.Fatal(err)
	}
	if st.Behind != 2 || st.Current.Hash != "abc" || st.Current.Date == nil || st.Remote.Date != nil ||
		len(st.Commits) != 1 || st.Running != nil || len(st.LastJobs) != 1 || st.LastJobs[0].Job != "backup" {
		t.Errorf("status: %+v", st)
	}
	if err := os.WriteFile(filepath.Join(c.Dir, "status.json"), []byte("{bozuk"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Status(); !errors.Is(err, ErrNoAgent) {
		t.Fatalf("bozuk: %v", err)
	}
}

func TestRequest_AtomicRename(t *testing.T) {
	c := newClient(t)
	writeStatus(t, c, t0, "null")
	id, err := c.Request("update", "admin")
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^[0-9]{8}-[0-9]{6}-[a-z0-9]{6}$`).MatchString(id) || !strings.HasPrefix(id, "20261210-120000-") {
		t.Errorf("id: %q", id)
	}
	ents, _ := os.ReadDir(filepath.Join(c.Dir, "requests"))
	if len(ents) != 1 || ents[0].Name() != id+".json" {
		t.Fatalf("requests: %v", ents)
	}
	b, _ := os.ReadFile(filepath.Join(c.Dir, "requests", id+".json"))
	var body map[string]string
	if err := json.Unmarshal(b, &body); err != nil {
		t.Fatal(err)
	}
	if body["job"] != "update" || body["requested_by"] != "admin" || body["at"] != "2026-12-10T12:00:00Z" || len(body) != 3 {
		t.Errorf("gövde: %v", body)
	}
	if _, err := newClientWithStatus(t).Request("rm -rf", "admin"); err == nil {
		t.Error("geçersiz iş kabul edildi")
	}
}

func newClientWithStatus(t *testing.T) *Client {
	c := newClient(t)
	writeStatus(t, c, t0, "null")
	return c
}

func TestRequest_BusyWhenRunningOrPending(t *testing.T) {
	c := newClient(t)
	writeStatus(t, c, t0, `{"job":"update","id":"20261210-115900-abc123","started":"2026-12-10T11:59:00Z","requested_by":"a"}`)
	if _, err := c.Request("check", "admin"); !errors.Is(err, ErrBusy) {
		t.Fatalf("running: %v", err)
	}
	writeStatus(t, c, t0, "null")
	if err := os.WriteFile(filepath.Join(c.Dir, "requests", "20261210-115900-abc123.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := c.Request("check", "admin"); !errors.Is(err, ErrBusy) {
		t.Fatalf("pending: %v", err)
	}
	// .tmp bekleyen sayılmaz
	c2 := newClientWithStatus(t)
	_ = os.WriteFile(filepath.Join(c2.Dir, "requests", "x.json.tmp"), []byte("{}"), 0o644)
	if _, err := c2.Request("check", "admin"); err != nil {
		t.Fatalf("tmp: %v", err)
	}
	// ajan yok
	if _, err := newClient(t).Request("check", "admin"); !errors.Is(err, ErrNoAgent) {
		t.Fatalf("no agent: %v", err)
	}
}

func TestBackupDownload_RejectsTraversal(t *testing.T) {
	c := newClient(t)
	_ = os.WriteFile(filepath.Join(c.Dir, "secret.zip"), []byte("x"), 0o644)
	for _, n := range []string{"../x", "kyr-1.zip", "/etc/passwd", "../kyr-20261210-120000.zip",
		"..%2fkyr-20261210-120000.zip", "kyr-20261210-120000.zip/", "sub/kyr-20261210-120000.zip", ""} {
		f, _, err := c.OpenBackup(n)
		if !errors.Is(err, ErrBadName) || f != nil {
			t.Errorf("%q: %v", n, err)
		}
	}
	if _, err := c.JobLog("../../status"); !errors.Is(err, ErrBadName) {
		t.Errorf("log traversal: %v", err)
	}
}

func TestBackupDownload_ServesZip(t *testing.T) {
	c := newClient(t)
	ex := filepath.Join(c.Dir, "exports")
	_ = os.WriteFile(filepath.Join(ex, "kyr-20261209-010000.zip"), []byte("old"), 0o644)
	_ = os.WriteFile(filepath.Join(ex, "kyr-20261210-010000.zip"), []byte("newer"), 0o644)
	_ = os.WriteFile(filepath.Join(ex, "kyr-20261210-010000.zip.tmp"), []byte("x"), 0o644)
	_ = os.WriteFile(filepath.Join(ex, "baska.txt"), []byte("x"), 0o644)
	l, err := c.Backups()
	if err != nil || len(l) != 2 || l[0].Name != "kyr-20261210-010000.zip" || l[0].Size != 5 ||
		!l[0].Created.Equal(time.Date(2026, 12, 10, 1, 0, 0, 0, time.UTC)) {
		t.Fatalf("liste: %+v %v", l, err)
	}
	f, fi, err := c.OpenBackup("kyr-20261209-010000.zip")
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	b, _ := io.ReadAll(f)
	if string(b) != "old" || fi.Size() != 3 {
		t.Errorf("içerik %q", b)
	}
	if _, _, err := c.OpenBackup("kyr-20200101-000000.zip"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("yok: %v", err)
	}
	if l, err := (&Client{Dir: t.TempDir()}).Backups(); err != nil || len(l) != 0 {
		t.Errorf("exports yok: %v %v", l, err)
	}
}

func TestJobLog_Tail64K(t *testing.T) {
	c := newClient(t)
	id := "20261210-110000-abc123"
	big := append(bytes.Repeat([]byte("a"), 100<<10), []byte("SON")...)
	_ = os.WriteFile(filepath.Join(c.Dir, "jobs", id+".log"), big, 0o644)
	b, err := c.JobLog(id)
	if err != nil || len(b) != 64<<10 || !bytes.HasSuffix(b, []byte("SON")) {
		t.Fatalf("tail: %d %v", len(b), err)
	}
	_ = os.WriteFile(filepath.Join(c.Dir, "jobs", "20261210-110001-abc123.log"), []byte("kısa"), 0o644)
	if b, _ := c.JobLog("20261210-110001-abc123"); string(b) != "kısa" {
		t.Errorf("kısa: %q", b)
	}
	if _, err := c.JobLog("20261210-110002-abc123"); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("yok: %v", err)
	}
}
