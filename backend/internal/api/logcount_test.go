package api

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"kyr-analyzer/backend/internal/store"
)

func TestLogCount(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	e.fs.countTotal, e.fs.countOK = 1234, true
	w := e.do("GET", "/api/logs/count?type=traffic&limit=5&cursor=x&columns=raw", "", "", ck)
	if w.Code != http.StatusOK {
		t.Fatalf("kod = %d %s", w.Code, w.Body)
	}
	var b struct{ Data struct{ Total *uint64 } }
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil || b.Data.Total == nil || *b.Data.Total != 1234 {
		t.Fatalf("gövde = %s", w.Body)
	}
	if e.fs.countCalledF == nil {
		t.Fatal("CountLogs çağrılmadı")
	}
}

func TestLogCount_TimeoutIsNull(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	e.fs.countOK = false
	w := e.do("GET", "/api/logs/count", "", "", ck)
	if w.Code != http.StatusOK || strings.TrimSpace(w.Body.String()) != `{"data":{"total":null}}` {
		t.Fatalf("kod = %d gövde = %q", w.Code, w.Body)
	}
}

func TestLogCount_BadFilterAndAuthAndMethod(t *testing.T) {
	e := newEnv(t)
	ck := e.loginAs(t, "izle", "dogru")
	if w := e.do("GET", "/api/logs/count?from=nonsense", "", "", ck); w.Code != http.StatusBadRequest {
		t.Errorf("kötü süzgeç kod = %d", w.Code)
	}
	if w := e.do("GET", "/api/logs/count", "", "", nil); w.Code != http.StatusUnauthorized {
		t.Errorf("oturumsuz kod = %d", w.Code)
	}
	if w := e.do("POST", "/api/logs/count", "", "", ck); w.Code != http.StatusMethodNotAllowed {
		t.Errorf("POST kod = %d", w.Code)
	}
}

func TestStorage_ArchiveFailures24h(t *testing.T) {
	e := newEnv(t)
	e.fs.storage = store.StorageRaw{ArchiveFailures24h: 4}
	if _, raw := getStorage(t, e, "admin"); !strings.Contains(raw, `"archive_failures_24h":4`) {
		t.Fatalf("gövde = %s", raw)
	}
}
