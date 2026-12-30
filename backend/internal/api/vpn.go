package api

import (
	"net/http"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	vpnRows     = 1000 // yanıttaki en çok oturum
	vpnFailRows = 50
)

type vpnSessionJSON struct {
	Devid    string `json:"devid"`
	Type     string `json:"type"`
	User     string `json:"user"` // siteler arası tünelde boş
	Name     string `json:"name"` // AD'deki adı
	Tunnel   string `json:"tunnel"`
	Remote   string `json:"remote"`
	CC       string `json:"cc"`
	Inner    string `json:"inner"`
	Reason   string `json:"reason"`
	Status   string `json:"status"`
	Start    int64  `json:"start"` // bilinmiyorsa 0
	End      int64  `json:"end"`   // açık oturumda son görülme
	Duration int64  `json:"duration"`
	Bytes    uint64 `json:"bytes"`
}

type vpnFailJSON struct {
	Key   string `json:"key"`
	Name  string `json:"name,omitempty"`
	CC    string `json:"cc,omitempty"`
	Count uint64 `json:"count"`
	Other uint64 `json:"other"`
	Last  int64  `json:"last"`
}

// vpnSessions kullanıcı bağlantılarını ve siteler arası tünelleri verir; açık olanlar önce, sonra en yeniler.
func (s *server) vpnSessions(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	// Olaylar her zaman bugüne kadar okunur: geçmiş bir aralıkta açık görünen oturum sonradan kapanmış olabilir.
	events, truncated, err := s.Store.VPNEvents(ctx, f.From.Add(-store.VPNLookback), now, f.Devids)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list := store.VPNSessions(events, now)
	users := map[string]bool{}
	var out []vpnSessionJSON
	var count, active int
	var bytes uint64
	for _, x := range list {
		first := x.Start
		if first.IsZero() {
			first = x.End
		}
		if !first.Before(f.To) || (x.Status != store.VPNActive && x.End.Before(f.From)) {
			continue
		}
		j := vpnSessionJSON{Devid: x.Devid, Type: strings.ToLower(x.Type), User: x.User, Tunnel: x.Tunnel, Remote: x.Remote, CC: x.CC, Inner: x.Inner,
			Reason: x.Reason, Status: x.Status, End: ms(x.End), Bytes: x.Sent + x.Rcvd}
		if !x.Start.IsZero() {
			end := x.End
			if x.Status == store.VPNActive {
				end = now
			}
			j.Start, j.Duration = ms(x.Start), end.Sub(x.Start).Milliseconds()
		}
		if x.User != "" {
			count++
			bytes += j.Bytes
			users[strings.ToLower(x.User)] = true
			if x.Status == store.VPNActive {
				active++
			}
			if d, ok := s.Directory.User(x.User); ok {
				j.Name = d.Name
			}
		}
		out = append(out, j)
	}
	slices.SortStableFunc(out, func(a, b vpnSessionJSON) int {
		if x, y := a.Status == store.VPNActive, b.Status == store.VPNActive; x != y {
			if x {
				return -1
			}
			return 1
		}
		return int(max(b.Start, b.End) - max(a.Start, a.End))
	})
	total := len(out)
	if out = out[:min(total, vpnRows)]; out == nil {
		out = []vpnSessionJSON{}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{
		"active": active, "count": count, "users": len(users), "bytes": bytes, "sessions": out, "truncated": truncated || total > vpnRows,
	}})
}

// vpnFails başarısız VPN girişlerini kullanıcı adına, adrese ve ülkeye göre verir.
func (s *server) vpnFails(w http.ResponseWriter, r *http.Request) {
	f, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	step := max(query.Step(f, query.Minute), 5*time.Minute)
	t, err := s.Store.VPNFailTotals(ctx, f, step)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	data := map[string]any{"count": t.Count, "users": t.Users, "ips": t.IPs, "from": ms(f.From), "to": ms(f.To), "step": step.Milliseconds()}
	series := make([][2]int64, 0, len(t.Series))
	for _, p := range t.Series {
		series = append(series, [2]int64{ms(p.T), int64(p.Count)})
	}
	data["series"] = series
	for dim, key := range map[string]string{"user": "by_user", "ip": "by_ip", "country": "by_country"} {
		list, err := s.Store.VPNFails(ctx, f, dim, vpnFailRows)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		rows := make([]vpnFailJSON, 0, len(list))
		for _, x := range list {
			j := vpnFailJSON{Key: x.Key, CC: x.CC, Count: x.Count, Other: x.Other, Last: ms(x.Last)}
			if dim == "user" {
				if d, ok := s.Directory.User(x.Key); ok {
					j.Name = d.Name
				}
			}
			rows = append(rows, j)
		}
		data[key] = rows
	}
	writeJSON(w, http.StatusOK, envelope{Data: data})
}
