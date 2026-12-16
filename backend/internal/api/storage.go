package api

import (
	"math"
	"net/http"
	"time"

	"kyr-analyzer/backend/internal/store"
)

type storageGroupJSON struct {
	Key   string `json:"key"`
	Bytes uint64 `json:"bytes"`
}

type storageLogsJSON struct {
	Rows         uint64  `json:"rows"`
	Compressed   uint64  `json:"compressed"`
	Uncompressed uint64  `json:"uncompressed"`
	Ratio        float64 `json:"ratio"`
	BytesPerLog  float64 `json:"bytes_per_log"`
	Oldest       *string `json:"oldest"`
	Newest       *string `json:"newest"`
}

type storageRateJSON struct {
	Days        float64 `json:"days"`
	LogsPerDay  float64 `json:"logs_per_day"`
	BytesPerDay float64 `json:"bytes_per_day"`
}

type storageDiskJSON struct {
	Free  uint64 `json:"free"`
	Total uint64 `json:"total"`
	Cap   uint64 `json:"cap"`
}

type storageEstimateJSON struct {
	RawDaysFit         *float64 `json:"raw_days_fit"`
	LogsFit            *float64 `json:"logs_fit"`
	ArchiveBytesPerDay *float64 `json:"archive_bytes_per_day"`
}

type storageJSON struct {
	Groups   []storageGroupJSON  `json:"groups"`
	Logs     storageLogsJSON     `json:"logs"`
	Rate     storageRateJSON     `json:"rate"`
	Disk     storageDiskJSON     `json:"disk"`
	Estimate storageEstimateJSON `json:"estimate"`
	// ArchiveFailures24h son 24 saatte arşivlenemeyen partition denemeleridir.
	ArchiveFailures24h uint64 `json:"archive_failures_24h"`
}

// finite NaN/Inf ve negatif değerleri 0'a indirir; JSON'a asla NaN/Inf girmez.
func finite(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return v
}

func ptr(v float64) *float64 { v = finite(v); return &v }

func rfc3339(t time.Time) *string {
	if t.IsZero() {
		return nil
	}
	s := t.UTC().Format(time.RFC3339)
	return &s
}

// toStorage ham ölçümlerden yanıtı kurar. Pencere 1 günden kısaysa hız alanları 0, tahminler null olur.
func toStorage(r store.StorageRaw) storageJSON {
	out := storageJSON{
		Groups: []storageGroupJSON{
			{"logs", r.Logs}, {"rollups", r.Rollups}, {"geo", r.Geo},
			{"archive", r.Archive}, {"system", r.System}, {"other", r.Other},
		},
		Logs: storageLogsJSON{
			Rows: r.LogsRows, Compressed: r.LogsCompressed, Uncompressed: r.LogsUncompressed,
			Oldest: rfc3339(r.Oldest), Newest: rfc3339(r.Newest),
		},
		Disk:               storageDiskJSON{Free: r.DiskFree, Total: r.DiskTotal, Cap: r.DiskCap},
		ArchiveFailures24h: r.ArchiveFailures24h,
	}
	if r.LogsCompressed > 0 {
		out.Logs.Ratio = finite(float64(r.LogsUncompressed) / float64(r.LogsCompressed))
	}
	if r.LogsRows > 0 {
		out.Logs.BytesPerLog = finite(float64(r.Logs) / float64(r.LogsRows))
	}
	if r.ArchiveCount > 0 {
		out.Estimate.ArchiveBytesPerDay = ptr(float64(r.Archive) / float64(r.ArchiveCount))
	}
	if r.WindowDays < 1 {
		return out
	}
	days := float64(r.WindowDays)
	out.Rate = storageRateJSON{Days: days, LogsPerDay: finite(float64(r.WindowRows) / days), BytesPerDay: finite(float64(r.WindowBytes) / days)}
	// Ham logların sığabileceği alan: min(cap, kullanılan+boş) eksi log dışı baytlar.
	used := r.Logs + r.Rollups + r.Geo + r.Other
	budget := used + r.DiskFree
	if r.DiskCap > 0 && r.DiskCap < budget {
		budget = r.DiskCap
	}
	var room float64
	if nonLog := r.Rollups + r.Geo + r.Other; budget > nonLog {
		room = float64(budget - nonLog)
	}
	if out.Rate.BytesPerDay > 0 {
		out.Estimate.RawDaysFit = ptr(room / out.Rate.BytesPerDay)
	}
	if out.Logs.BytesPerLog > 0 {
		out.Estimate.LogsFit = ptr(room / out.Logs.BytesPerLog)
	}
	return out
}

func (s *server) storage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	raw, err := s.Store.Storage(ctx, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: toStorage(raw)})
}
