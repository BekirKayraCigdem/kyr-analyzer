package api

import (
	"errors"
	"net/http"
	"net/netip"
	"slices"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/intel"
	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	intelLimit = 200
	// Bağlanan cihazlar ham loglardan okunur; daha uzun aralıkta son bu kadarına bakılır.
	intelContactMax = 7 * 24 * time.Hour
)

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

// intelFields işlem kaydında karşılaştırılan ayardır: genel anahtar ve adıyla her liste.
func (s *server) intelFields() map[string]any {
	st, err := s.Intel.Status()
	if err != nil {
		return nil
	}
	lists := map[string]bool{}
	for _, l := range st.Lists {
		lists[l.Name] = l.Enabled
	}
	return map[string]any{"enabled": st.Enabled, "lists": lists}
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
	was := s.intelFields()
	if err := s.Intel.Configure(*body.Enabled, body.Lists); err != nil {
		s.intelFail(w, r, err)
		return
	}
	note(r).diff(was, s.intelFields())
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
	note(r).target = strings.TrimSpace(body.Name)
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
	if st, err := s.Intel.Status(); err == nil {
		for _, l := range st.Lists {
			if l.ID == r.PathValue("id") {
				note(r).target = l.Name
			}
		}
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
		ctx, cancel := s.ctx(r)
		defer cancel()
		list, err := s.Store.IntelSeen(ctx, f, src, set.Nets(), intelHost(set))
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
			m := intelMatch(set, x.Value, x.Domain)
			items = append(items, intelMatchJSON{x.Value, x.Domain, m.Lists, m.Kind, x.Out, x.OutPassed, x.In, x.InPassed, x.Bytes, ms(x.Last)})
		}
	}
	writeJSON(w, http.StatusOK, analytic(f, src, time.Duration(0), map[string]any{"items": items, "contacted": contacted, "contacted_passed": contactedPassed, "inbound": inbound, "inbound_passed": inboundPassed}))
}

func intelHost(set *intel.Set) func(string) bool {
	if !set.HasDomains() {
		return nil
	}
	return func(h string) bool { _, ok := set.Host(h); return ok }
}

func intelMatch(set *intel.Set, value string, domain bool) (m intel.Match) {
	if domain {
		m, _ = set.Host(value)
	} else if a, err := netip.ParseAddr(value); err == nil {
		m, _ = set.IP(a)
	}
	return m
}

type intelContactJSON struct {
	Devid    string   `json:"devid"`
	Host     string   `json:"host"`
	User     string   `json:"user"`
	Value    string   `json:"value"`
	Domain   bool     `json:"domain"`
	Lists    []string `json:"lists"`
	Kind     string   `json:"kind"`
	Sessions uint64   `json:"sessions"`
	Passed   uint64   `json:"passed"`
	Weak     bool     `json:"weak"`
	Services string   `json:"services"`
	Last     int64    `json:"last"`
}

type intelSessions struct {
	Sessions uint64 `json:"sessions"`
	Passed   uint64 `json:"passed"`
}

// intelContacts listedeki adreslere bağlanan yerel cihazları oturum sayısıyla verir. seen, değer başına
// toplamdır. Aralık intelContactMax'tan uzunsa sonu alınır ve clipped döner.
func (s *server) intelContacts(w http.ResponseWriter, r *http.Request) {
	if !s.intelReady(w) {
		return
	}
	p, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	f := query.Filter{From: p.From, To: p.To, Devids: p.Devids}
	clipped := f.To.Sub(f.From) > intelContactMax
	if clipped {
		f.From = f.To.Add(-intelContactMax)
	}
	items, seen := []intelContactJSON{}, map[string]intelSessions{}
	total, weak := 0, 0
	if set := s.Intel.Set(); !set.Empty() {
		ctx, cancel := s.ctx(r)
		defer cancel()
		list, err := s.Store.IntelContacts(ctx, f, set.Nets(), intelHost(set), false)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		// Gerçek bağlantılar önce; yalnız saat eşitleme ve ping olanlar sona. Sıra kendi içinde korunur.
		slices.SortStableFunc(list, func(a, b store.IntelContact) int {
			switch {
			case a.Weak() == b.Weak():
				return 0
			case b.Weak():
				return -1
			}
			return 1
		})
		total = len(list)
		for _, c := range list {
			v := seen[c.Value]
			seen[c.Value] = intelSessions{v.Sessions + c.Sessions, v.Passed + c.Passed}
			if c.Weak() {
				weak++
			}
			if len(items) >= intelLimit {
				continue
			}
			m := intelMatch(set, c.Value, c.Domain)
			items = append(items, intelContactJSON{c.Devid, c.Host, c.User, c.Value, c.Domain, m.Lists, m.Kind, c.Sessions, c.Passed, c.Weak(), c.Services, ms(c.Last)})
		}
	}
	writeJSON(w, http.StatusOK, analytic(f, query.Raw, 0, map[string]any{"items": items, "total": total, "weak": weak, "clipped": clipped, "seen": seen}))
}
