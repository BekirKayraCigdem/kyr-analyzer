package api

import (
	"errors"
	"net/http"
	"net/netip"
	"time"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/query"
)

const intelLimit = 200

// intelLists adresin bulunduğu tehdit listelerinin adlarıdır.
func (s *server) intelLists(ip netip.Addr) []string {
	if s.Intel != nil {
		if m, ok := s.Intel.Set().IP(ip); ok {
			return m.Lists
		}
	}
	return []string{}
}

func (s *server) intelReady(w http.ResponseWriter) bool {
	if s.Intel == nil {
		writeError(w, http.StatusServiceUnavailable, "Threat lists unavailable")
		return false
	}
	return true
}

func (s *server) intelFail(w http.ResponseWriter, r *http.Request, err error) {
	var bad intel.Invalid
	switch {
	case errors.As(err, &bad):
		writeError(w, http.StatusBadRequest, bad.Error())
	case errors.Is(err, intel.ErrNotFound):
		writeError(w, http.StatusNotFound, err.Error())
	case errors.Is(err, intel.ErrFull), errors.Is(err, intel.ErrBusy):
		writeError(w, http.StatusConflict, err.Error())
	default:
		s.fail(w, r, err)
	}
}

func (s *server) intelGet(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	st, err := s.Intel.Status()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: st})
}

func (s *server) intelPut(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	var body struct {
		Enabled *bool           `json:"enabled"`
		Lists   map[string]bool `json:"lists"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Enabled == nil {
		writeError(w, http.StatusBadRequest, "geçersiz istek gövdesi")
		return
	}
	if err := s.Intel.Configure(*body.Enabled, body.Lists); err != nil {
		s.intelFail(w, r, err)
		return
	}
	s.intelGet(w, r)
}

func (s *server) intelAdd(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	var body struct{ Name, URL string }
	if !decodeJSON(w, r, &body) {
		return
	}
	if err := s.Intel.Add(body.Name, body.URL); err != nil {
		s.intelFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) intelRemove(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	if err := s.Intel.Remove(r.PathValue("id")); err != nil {
		s.intelFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) intelUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	if err := s.Intel.Refresh(r.Context()); err != nil {
		s.intelFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, envelope{Data: map[string]bool{"started": true}})
}

type intelMatchJSON struct {
	Value     string   `json:"value"`
	Domain    bool     `json:"domain"`
	Lists     []string `json:"lists"`
	Kind      string   `json:"kind"`
	Out       uint64   `json:"out"`
	OutPassed uint64   `json:"out_passed"`
	In        uint64   `json:"in"`
	InPassed  uint64   `json:"in_passed"`
	Bytes     uint64   `json:"bytes"`
	Last      int64    `json:"last"`
}

// intelMatches seçili aralık ve cihazlarda görülen, listelerdeki adresleri verir. Özet tablolardan okunur;
// aralık dışındaki süzgeçler uygulanmaz. Yeni inen bir liste geçmiş kayıtlarda da aranmış olur.
func (s *server) intelMatches(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	now := s.Now()
	p, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := query.Filter{From: p.From, To: p.To, Devids: p.Devids}
	src := query.Hour
	if f.To.Sub(f.From) > query.HourTopMax {
		src = query.Day
	}
	f = query.Snap(f, src)
	items := []intelMatchJSON{}
	var contacted, contactedPassed, inbound, inboundPassed int
	if set := s.Intel.Set(); !set.Empty() {
		var host func(string) bool
		if set.HasDomains() {
			host = func(h string) bool { _, ok := set.Host(h); return ok }
		}
		ctx, cancel := s.ctx(r)
		defer cancel()
		list, err := s.Store.IntelSeen(ctx, f, src, set.Nets(), host)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		for _, x := range list {
			if x.Out > 0 {
				contacted++
			}
			if x.OutPassed > 0 {
				contactedPassed++
			}
			if x.In > 0 {
				inbound++
			}
			if x.InPassed > 0 {
				inboundPassed++
			}
			if len(items) >= intelLimit {
				continue
			}
			var m intel.Match
			if x.Domain {
				m, _ = set.Host(x.Value)
			} else if a, err := netip.ParseAddr(x.Value); err == nil {
				m, _ = set.IP(a)
			}
			items = append(items, intelMatchJSON{x.Value, x.Domain, m.Lists, m.Kind, x.Out, x.OutPassed, x.In, x.InPassed, x.Bytes, ms(x.Last)})
		}
	}
	writeJSON(w, http.StatusOK, analytic(f, src, time.Duration(0), map[string]any{"items": items, "contacted": contacted, "contacted_passed": contactedPassed, "inbound": inbound, "inbound_passed": inboundPassed}))
}
