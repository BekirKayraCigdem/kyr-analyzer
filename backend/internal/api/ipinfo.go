package api

import (
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"sync"
	"time"

	"kyr-analyzer/backend/internal/geoip"
	"kyr-analyzer/backend/internal/store"
)

// countsTTL /api/logs/counts yanıtının önbellek süresidir.
const countsTTL = 60 * time.Second

// countsCache tip sayımlarının tek girişlik önbelleğidir.
type countsCache struct {
	mu      sync.Mutex
	entries map[string]countsEntry // anahtar: sıralı cihaz süzgeci
}

type countsEntry struct {
	at   time.Time
	data []store.TypeCount
}

// maxCountsEntries önbellekteki farklı cihaz süzgeci sınırıdır; dolunca önbellek boşaltılır.
const maxCountsEntries = 64

func msPtr(t *time.Time) *int64 {
	if t == nil {
		return nil
	}
	v := t.UnixMilli()
	return &v
}

func (s *server) ipInfo(w http.ResponseWriter, r *http.Request) {
	ip, err := netip.ParseAddr(r.PathValue("ip"))
	if err != nil || ip.Zone() != "" {
		writeError(w, http.StatusBadRequest, "Geçersiz IP adresi")
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	info, err := s.Store.IPInfo(ctx, ip, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}

	geo := map[string]any{"loaded": false, "version": ""}
	var city *geoip.CityDB
	if s.GeoIP != nil {
		if st, ok := s.GeoIP.Status().Sets[geoip.SetCountry]; ok && st.LoadedAt != nil {
			geo["loaded"], geo["version"] = true, st.Version
		}
		city = s.GeoIP.City() // her istekte alınır, hemen kullanılır; saklanmaz
	}
	var cityName, region string
	if info.Scope == "public" && city != nil {
		if ci, ok := city.Lookup(ip); ok {
			cityName, region = ci.City, ci.Region
		}
	}

	ports := make([]map[string]any, 0, len(info.TopPorts))
	for _, p := range info.TopPorts {
		ports = append(ports, map[string]any{"port": p.Port, "count": p.Count})
	}
	peers := make([]map[string]any, 0, len(info.TopPeers))
	for _, p := range info.TopPeers {
		peers = append(peers, map[string]any{"ip": p.IP, "count": p.Count})
	}
	sn := info.Seen
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{
		"ip": info.IP, "host": s.Directory.Host(info.IP), "scope": info.Scope, "country_code": info.CC, "asn": info.ASN, "org": info.Org,
		"city": cityName, "region": region, "fgt_country": info.FGTCountry,
		"seen": map[string]any{
			"first": msPtr(sn.First), "last": msPtr(sn.Last), "count": sn.Count, "as_src": sn.AsSrc, "as_dst": sn.AsDst,
			"sent_bytes": sn.SentBytes, "rcvd_bytes": sn.RcvdBytes, "allowed": sn.Allowed, "blocked": sn.Blocked,
		},
		"top_ports": ports, "top_peers": peers, "threats": info.Threats, "geo": geo, "intel": s.intelLists(ip),
	}})
}

func (s *server) logCounts(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	devids := slices.Compact(slices.Sorted(slices.Values(r.URL.Query()["devid"])))
	key := strings.Join(devids, "\x00")
	c := &s.counts
	c.mu.Lock()
	defer c.mu.Unlock()
	e, ok := c.entries[key]
	if !ok || now.Sub(e.at) >= countsTTL || now.Before(e.at) {
		ctx, cancel := s.ctx(r)
		defer cancel()
		rows, err := s.Store.TypeCounts(ctx, now, devids)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if c.entries == nil || len(c.entries) >= maxCountsEntries {
			c.entries = map[string]countsEntry{}
		}
		e = countsEntry{at: now, data: rows}
		c.entries[key] = e
	}
	out := make([]map[string]any, 0, len(e.data))
	for _, t := range e.data {
		out = append(out, map[string]any{"type": t.Type, "subtype": t.Subtype, "count": t.Count})
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}
