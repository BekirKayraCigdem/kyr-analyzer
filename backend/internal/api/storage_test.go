package api

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/store"
)

type storageResp struct {
	Data struct {
		Groups []struct {
			Key   string `json:"key"`
			Bytes uint64 `json:"bytes"`
		} `json:"groups"`
		Logs     map[string]any `json:"logs"`
		Rate     map[string]any `json:"rate"`
		Disk     map[string]any `json:"disk"`
		Estimate map[string]any `json:"estimate"`
	} `json:"data"`
}

func getStorage(t *testing.T, e *env, role string) (*storageResp, string) {
	t.Helper()
	ck := e.loginAs(t, role, "dogru")
	w := e.do("GET", "/api/storage", "", "", ck)
	if w.Code != 200 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	var r storageResp
	if err := json.Unmarshal(w.Body.Bytes(), &r); err != nil {
		t.Fatal(err)
	}
	return &r, w.Body.String()
}

func TestStorage_EmptyDataNullEstimates(t *testing.T) {
	e := newEnv(t)
	r, body := getStorage(t, e, "izle") // viewer da görebilir
	for _, bad := range []string{"NaN", "Inf"} {
		if strings.Contains(body, bad) {
			t.Fatalf("%s in %s", bad, body)
		}
	}
	keys := []string{}
	for _, g := range r.Data.Groups {
		keys = append(keys, g.Key)
	}
	if strings.Join(keys, ",") != "logs,rollups,geo,archive,system,other" {
		t.Fatalf("groups: %v", keys)
	}
	for k, v := range r.Data.Estimate {
		if v != nil {
			t.Errorf("estimate.%s = %v, want null", k, v)
		}
	}
	if len(r.Data.Estimate) != 3 {
		t.Errorf("estimate keys: %v", r.Data.Estimate)
	}
	if r.Data.Logs["oldest"] != nil || r.Data.Logs["newest"] != nil || r.Data.Logs["ratio"] != 0.0 || r.Data.Logs["bytes_per_log"] != 0.0 {
		t.Errorf("logs: %v", r.Data.Logs)
	}
	if r.Data.Rate["days"] != 0.0 || r.Data.Rate["logs_per_day"] != 0.0 || r.Data.Rate["bytes_per_day"] != 0.0 {
		t.Errorf("rate: %v", r.Data.Rate)
	}
}

func TestStorage_UnderOneDayHasNoEstimates(t *testing.T) {
	e := newEnv(t)
	e.fs.storage = store.StorageRaw{Logs: 1000, LogsRows: 10, LogsCompressed: 500, LogsUncompressed: 2000,
		Oldest: fixedNow.Add(-time.Hour), Newest: fixedNow, DiskFree: 1 << 30, WindowDays: 0}
	r, _ := getStorage(t, e, "admin")
	if r.Data.Estimate["raw_days_fit"] != nil || r.Data.Estimate["logs_fit"] != nil || r.Data.Rate["days"] != 0.0 {
		t.Fatalf("%v %v", r.Data.Estimate, r.Data.Rate)
	}
	if r.Data.Logs["ratio"] != 4.0 || r.Data.Logs["bytes_per_log"] != 100.0 {
		t.Fatalf("logs: %v", r.Data.Logs)
	}
}

func TestStorage_RatioAndEstimateMath(t *testing.T) {
	e := newEnv(t)
	e.fs.storage = store.StorageRaw{
		Logs: 6000, Rollups: 300, Geo: 100, Other: 100, System: 50, Archive: 900, ArchiveCount: 3,
		LogsRows: 600, LogsCompressed: 4000, LogsUncompressed: 10000,
		Oldest: fixedNow.Add(-10 * 24 * time.Hour), Newest: fixedNow,
		WindowDays: 7, WindowRows: 700, WindowBytes: 7000,
		DiskFree: 5000, DiskTotal: 20000, DiskCap: 0,
	}
	r, _ := getStorage(t, e, "admin")
	if r.Data.Logs["ratio"] != 2.5 || r.Data.Logs["bytes_per_log"] != 10.0 {
		t.Errorf("logs: %v", r.Data.Logs)
	}
	if r.Data.Rate["days"] != 7.0 || r.Data.Rate["logs_per_day"] != 100.0 || r.Data.Rate["bytes_per_day"] != 1000.0 {
		t.Errorf("rate: %v", r.Data.Rate)
	}
	// used = 6500, budget = 6500+5000 = 11500, non-log = 500 -> 11000; 11000/1000 = 11 gün, 11000/10 = 1100 log.
	if r.Data.Estimate["raw_days_fit"] != 11.0 || r.Data.Estimate["logs_fit"] != 1100.0 || r.Data.Estimate["archive_bytes_per_day"] != 300.0 {
		t.Errorf("estimate: %v", r.Data.Estimate)
	}
	if r.Data.Groups[3].Key != "archive" || r.Data.Groups[3].Bytes != 900 || r.Data.Disk["total"] != 20000.0 {
		t.Errorf("groups/disk: %v %v", r.Data.Groups, r.Data.Disk)
	}

	// Disk sınırı (cap) kullanılabilir alandan küçükse o kullanılır.
	e.fs.storage.DiskCap = 8500 // budget 8500 - 500 = 8000 -> 8 gün
	r, _ = getStorage(t, e, "admin")
	if r.Data.Estimate["raw_days_fit"] != 8.0 {
		t.Errorf("cap: %v", r.Data.Estimate)
	}
	// Sınır log dışı baytlardan küçükse oda 0 (negatif/NaN yok).
	e.fs.storage.DiskCap = 100
	r, _ = getStorage(t, e, "admin")
	if r.Data.Estimate["raw_days_fit"] != 0.0 {
		t.Errorf("cap küçük: %v", r.Data.Estimate)
	}
}

func TestStorage_NoArchivesNullAndAuth(t *testing.T) {
	e := newEnv(t)
	e.fs.storage = store.StorageRaw{WindowDays: 2, WindowRows: 10, WindowBytes: 100, Logs: 100, LogsRows: 10, DiskFree: 1000}
	r, _ := getStorage(t, e, "admin")
	if r.Data.Estimate["archive_bytes_per_day"] != nil || r.Data.Estimate["raw_days_fit"] == nil {
		t.Errorf("estimate: %v", r.Data.Estimate)
	}
	if w := e.do("GET", "/api/storage", "", "", nil); w.Code != 401 {
		t.Errorf("auth yok = %d", w.Code)
	}
}
