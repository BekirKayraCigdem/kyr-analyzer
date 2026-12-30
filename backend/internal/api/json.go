package api

import (
	"time"

	"kyr-analyzer/backend/internal/store"
)

// ms zaman damgasını unix milisaniyeye çevirir; sıfır zaman 0 olur.
func ms(t time.Time) int64 {
	if t.IsZero() {
		return 0
	}
	return t.UnixMilli()
}

type meta struct {
	From   int64  `json:"from"`
	To     int64  `json:"to"`
	Source string `json:"source"`
	Step   int64  `json:"step"`
}

type envelope struct {
	Meta *meta `json:"meta,omitempty"`
	Data any   `json:"data"`
}

type errBody struct {
	Error string `json:"error"`
}

type summaryJSON struct {
	Logs      uint64  `json:"logs"`
	Sessions  uint64  `json:"sessions"`
	SentBytes uint64  `json:"sent_bytes"`
	RcvdBytes uint64  `json:"rcvd_bytes"`
	Blocked   uint64  `json:"blocked"`
	Threats   uint64  `json:"threats"` // saldırı ve politika engeli birlikte
	Attacks   uint64  `json:"attacks"`
	EPS       float64 `json:"eps"`
}

func toSummary(s store.Summary) summaryJSON {
	return summaryJSON{s.Logs, s.Sessions, s.SentBytes, s.RcvdBytes, s.Blocked, s.Threats, s.Attacks, s.EPS}
}

type pointJSON struct {
	T         int64  `json:"t"`
	Key       string `json:"key"`
	Logs      uint64 `json:"logs"`
	Sessions  uint64 `json:"sessions"`
	SentBytes uint64 `json:"sent_bytes"`
	RcvdBytes uint64 `json:"rcvd_bytes"`
}

func toPoints(in []store.SeriesPoint) []pointJSON {
	out := make([]pointJSON, 0, len(in))
	for _, p := range in {
		out = append(out, pointJSON{ms(p.T), p.Key, p.Logs, p.Sessions, p.SentBytes, p.RcvdBytes})
	}
	return out
}

type topJSON struct {
	Key       string `json:"key"`
	Logs      uint64 `json:"logs"`
	Sessions  uint64 `json:"sessions"`
	SentBytes uint64 `json:"sent_bytes"`
	RcvdBytes uint64 `json:"rcvd_bytes"`
}

func toTop(in []store.TopRow) []topJSON {
	out := make([]topJSON, 0, len(in))
	for _, r := range in {
		out = append(out, topJSON{r.Key, r.Logs, r.Sessions, r.SentBytes, r.RcvdBytes})
	}
	return out
}

type threatJSON struct {
	Key  string `json:"key"`
	Logs uint64 `json:"logs"`
}

func toThreats(in []store.TopRow) []threatJSON {
	out := make([]threatJSON, 0, len(in))
	for _, r := range in {
		out = append(out, threatJSON{r.Key, r.Logs})
	}
	return out
}

type logsJSON struct {
	Rows []map[string]any `json:"rows"`
	Next string           `json:"next"`
}

type deviceJSON struct {
	Devid     string  `json:"devid"`
	Devname   string  `json:"devname"`
	SourceIP  string  `json:"source_ip"`
	Transport string  `json:"transport"`
	FirstSeen int64   `json:"first_seen"`
	LastSeen  int64   `json:"last_seen"`
	Logs24h   uint64  `json:"logs_24h"`
	Bytes24h  uint64  `json:"bytes_24h"`
	EPS1h     float64 `json:"eps_1h"`
	Note      string  `json:"note"`
	Status    string  `json:"status"`
	Origin    string  `json:"origin"`
	KeyType   string  `json:"key_type"`
	Vendor    string  `json:"vendor"`
}

func toDevices(in []store.DeviceRow) []deviceJSON {
	out := make([]deviceJSON, 0, len(in))
	for _, d := range in {
		out = append(out, deviceJSON{d.Devid, d.Devname, d.SourceIP, d.Transport,
			ms(d.FirstSeen), ms(d.LastSeen), d.Logs24h, d.Bytes24h, d.EPS1h,
			d.Note, d.Status, d.Origin, d.KeyType, d.Vendor})
	}
	return out
}

type tableJSON struct {
	Name         string `json:"name"`
	Rows         uint64 `json:"rows"`
	Compressed   uint64 `json:"compressed"`
	Uncompressed uint64 `json:"uncompressed"`
	OnDisk       uint64 `json:"on_disk"`
}

type countersJSON struct {
	Received        uint64 `json:"received"`
	Parsed          uint64 `json:"parsed"`
	ParseErrors     uint64 `json:"parse_errors"`
	Truncated       uint64 `json:"truncated"`
	Written         uint64 `json:"written"`
	Spooled         uint64 `json:"spooled"`
	SpoolReplayed   uint64 `json:"spool_replayed"`
	Dropped         uint64 `json:"dropped"`
	UDPKernelDrops  uint64 `json:"udp_kernel_drops"`
	ArchiveFailures uint64 `json:"archive_failures"`
}

func toCounters(c store.Counters) countersJSON {
	return countersJSON{c.Received, c.Parsed, c.ParseErrors, c.Truncated, c.Written,
		c.Spooled, c.SpoolReplayed, c.Dropped, c.UDPKernelDrops, c.ArchiveFailures}
}

type systemJSON struct {
	DiskTotal      uint64       `json:"disk_total"`
	DiskFree       uint64       `json:"disk_free"`
	DiskCap        uint64       `json:"disk_cap"`
	Tables         []tableJSON  `json:"tables"`
	Ratio          float64      `json:"ratio"`
	OldestLog      int64        `json:"oldest_log"`
	DailyGrowth    uint64       `json:"daily_growth"`
	DaysLeft       float64      `json:"days_left"`
	CollectorLast  int64        `json:"collector_last"`
	CollectorAlive bool         `json:"collector_alive"`
	Last1h         countersJSON `json:"last_1h"`
	Last24h        countersJSON `json:"last_24h"`
	Filtered1h     uint64       `json:"filtered_1h"`
	Filtered24h    uint64       `json:"filtered_24h"`
	Rejected1h     uint64       `json:"rejected_1h"`
	Rejected24h    uint64       `json:"rejected_24h"`
	GeoipVersion   string       `json:"geoip_version"`
	GeoipError     string       `json:"geoip_error"`
}

func toSystem(s store.SystemInfo) systemJSON {
	tb := make([]tableJSON, 0, len(s.Tables))
	for _, t := range s.Tables {
		tb = append(tb, tableJSON{t.Name, t.Rows, t.Compressed, t.Uncompressed, t.OnDisk})
	}
	return systemJSON{s.DiskTotal, s.DiskFree, s.DiskCap, tb, s.Ratio, ms(s.OldestLog), s.DailyGrowth, s.DaysLeft,
		ms(s.CollectorLast), s.CollectorAlive, toCounters(s.Last1h), toCounters(s.Last24h),
		s.Last1h.Filtered, s.Last24h.Filtered, s.Last1h.Rejected, s.Last24h.Rejected, "", ""}
}
