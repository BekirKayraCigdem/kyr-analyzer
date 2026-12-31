package api

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/anomaly"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const uploadFileRows = 500

// newDestAge: hedefin "yeni" sayılması için ağın gönderim kaydı bundan daha önce başlamış olmalıdır.
const newDestAge = 7 * day

var uploadKinds = []string{anomaly.UploadSpike, anomaly.NewUploadDest, anomaly.SlowUpload, anomaly.DNSTunnel}

type namedJSON struct {
	Name  string `json:"name"`
	Bytes uint64 `json:"bytes"`
}

type uploadDayJSON struct {
	Day   int64  `json:"day"`
	Bytes uint64 `json:"bytes"`
}

type uploadHostJSON struct {
	IP        string        `json:"ip"`
	Name      string        `json:"name"`
	Users     []string      `json:"users"`
	Devids    []string      `json:"devids"`
	Bytes     uint64        `json:"bytes"`
	Prev      uint64        `json:"prev"`
	Rcvd      uint64        `json:"rcvd"`
	Days      uint64        `json:"days"`
	Dests     uint64        `json:"dests"`
	Channels  []namedJSON   `json:"channels"`
	TopDest   string        `json:"top_dest"`
	Last      int64         `json:"last"`
	Anomalies []anomalyJSON `json:"anomalies"`
}

type uploadDestJSON struct {
	Key       string      `json:"key"` // boş: hedefi tutulmayan küçük aktarımlar
	Org       string      `json:"org"`
	IPs       []string    `json:"ips"`
	Countries []string    `json:"countries"`
	Apps      []string    `json:"apps"`
	Channels  []namedJSON `json:"channels"`
	Bytes     uint64      `json:"bytes"`
	Prev      uint64      `json:"prev"`
	Hosts     uint64      `json:"hosts"`
	New       bool        `json:"new"`
	First     int64       `json:"first"`
	Last      int64       `json:"last"`
}

func toNamed(l []store.Named) []namedJSON {
	out := make([]namedJSON, 0, len(l))
	for _, n := range l {
		out = append(out, namedJSON{n.Name, n.Bytes})
	}
	return out
}

func toUploadDays(l []store.UploadDay) []uploadDayJSON {
	out := make([]uploadDayJSON, 0, len(l))
	for _, d := range l {
		out = append(out, uploadDayJSON{ms(d.Day), d.Bytes})
	}
	return out
}

func toUploadDest(d store.UploadDest) uploadDestJSON {
	return uploadDestJSON{Key: d.Key, Org: d.Org, IPs: orEmpty(d.IPs), Countries: orEmpty(d.Countries), Apps: orEmpty(d.Apps), Channels: toNamed(d.Channels), Bytes: d.Bytes, Prev: d.Prev, Hosts: d.Hosts, First: ms(d.First), Last: ms(d.Last)}
}

// uploads dönemde dışarıya veri gönderen cihazları ve hedefleri verir.
func (s *server) uploads(w http.ResponseWriter, r *http.Request) {
	days, from, now, err := s.accountPeriod(r)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	devids := r.URL.Query()["devid"]
	ctx, cancel := s.ctx(r)
	defer cancel()
	rep, err := s.Store.UploadReport(ctx, from, now, devids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	found, err := s.Store.Anomalies(ctx, from, now, devids, anomalyLimit)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	by := map[string][]anomalyJSON{}
	for _, a := range found {
		if slices.Contains(uploadKinds, a.Kind) && (a.Status == anomaly.Open || a.Status == anomaly.Ack) {
			by[a.Entity] = append(by[a.Entity], toAnomaly(a))
		}
	}
	hosts := make([]uploadHostJSON, 0, len(rep.Hosts))
	for _, h := range rep.Hosts {
		j := uploadHostJSON{IP: h.IP, Name: s.Directory.Host(h.IP), Users: orEmpty(h.Users), Devids: orEmpty(h.Devids), Bytes: h.Bytes, Prev: h.Prev, Rcvd: h.Rcvd, Days: h.Days, Dests: h.Dests,
			Channels: toNamed(h.Channels), TopDest: h.TopDest, Last: ms(h.Last), Anomalies: by[h.IP]}
		if j.Anomalies == nil {
			j.Anomalies = []anomalyJSON{}
		}
		hosts = append(hosts, j)
	}
	dests := make([]uploadDestJSON, 0, len(rep.Dests))
	for _, d := range rep.Dests {
		j := toUploadDest(d)
		j.New = d.Key != "" && !d.First.Before(from) && d.First.Sub(rep.Since) >= newDestAge
		dests = append(dests, j)
	}
	// Önceki dönem ancak kayıtlar onu tümüyle kapsıyorsa karşılaştırılır.
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": days, "total": rep.Total, "prev": rep.Prev, "has_prev": !rep.Since.IsZero() && !rep.Since.After(from.Add(-time.Duration(days-1)*day)),
		"host_count": rep.HostCount, "daily": toUploadDays(rep.Days), "channels": toNamed(rep.Channels), "hosts": hosts, "dests": dests}})
}

// uploadIP ip parametresini okur; required değilse boş olabilir.
func uploadIP(r *http.Request, required bool) (string, error) {
	v := strings.TrimSpace(r.URL.Query().Get("ip"))
	if v == "" && !required {
		return "", nil
	}
	a, err := netip.ParseAddr(v)
	if err != nil || a.Zone() != "" {
		return "", &query.Error{Msg: "Geçersiz IP adresi"}
	}
	return a.Unmap().String(), nil
}

// uploadDetail tek cihazın hedeflerini ve günlük gönderimini verir.
func (s *server) uploadDetail(w http.ResponseWriter, r *http.Request) {
	_, from, now, err := s.accountPeriod(r)
	ip := ""
	if err == nil {
		ip, err = uploadIP(r, true)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	d, err := s.Store.UploadDetail(ctx, ip, from, now, r.URL.Query()["devid"])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	dests := make([]uploadDestJSON, 0, len(d.Dests))
	for _, x := range d.Dests {
		dests = append(dests, toUploadDest(x))
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"daily": toUploadDays(d.Days), "dests": dests}})
}

type fileEventJSON struct {
	Ts      int64  `json:"ts"`
	Devid   string `json:"devid"`
	IP      string `json:"ip"`
	Name    string `json:"name"`
	User    string `json:"user"`
	Dst     string `json:"dst"`
	Org     string `json:"org"`
	CC      string `json:"cc"`
	Host    string `json:"host"`
	App     string `json:"app"`
	File    string `json:"file"`
	Type    string `json:"type"`
	Size    uint64 `json:"size"`
	Source  string `json:"source"` // dlp | file-filter | app-ctrl
	Rule    string `json:"rule"`
	Blocked bool   `json:"blocked"`
}

var blockedActions = []string{"block", "blocked", "deny", "drop", "dropped", "reset", "quarantine", "quar-ip", "ban", "ban-ip"}

// uploadFiles dışarıya gönderilen ya da gönderilirken engellenen dosyaların kayıtlarını verir.
func (s *server) uploadFiles(w http.ResponseWriter, r *http.Request) {
	_, from, now, err := s.accountPeriod(r)
	ip := ""
	if err == nil {
		ip, err = uploadIP(r, false)
	}
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.FileEvents(ctx, ip, from, now, r.URL.Query()["devid"], uploadFileRows)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := make([]fileEventJSON, 0, len(list))
	for _, f := range list {
		out = append(out, fileEventJSON{ms(f.Ts), f.Devid, f.IP, s.Directory.Host(f.IP), f.User, f.Dst, f.Org, f.CC, f.Host, f.App, f.File, f.Type, f.Size, f.Subtype, f.Rule, slices.Contains(blockedActions, f.Action)})
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"files": out, "limit": uploadFileRows}})
}
