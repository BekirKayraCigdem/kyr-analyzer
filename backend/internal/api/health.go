package api

import (
	"net/http"
	"slices"
	"time"

	"kyr-analyzer/backend/internal/query"
	"kyr-analyzer/backend/internal/store"
)

const (
	healthGap     = 10 * time.Minute // bundan kısa sessizlik kesinti sayılmaz (FortiGate perf-stats 5 dk'da bir gelir)
	healthGapRows = 50
	perfStep      = 5 * time.Minute
)

type gapJSON struct {
	From int64 `json:"from"`
	To   int64 `json:"to"`
	Open bool  `json:"open"` // sürüyor
}

type deviceHealthJSON struct {
	Points   [][2]int64 `json:"points"` // [zaman, log]
	Errors   uint64     `json:"errors"`
	Silent   int64      `json:"silent"` // toplam sessiz süre (ms)
	GapCount int        `json:"gap_count"`
	Gaps     []gapJSON  `json:"gaps"` // en yeni önce, en çok healthGapRows
}

type perfJSON struct {
	At       int64        `json:"at"`
	CPU      float64      `json:"cpu"`
	Mem      float64      `json:"mem"`
	Sessions float64      `json:"sessions"`
	Boot     int64        `json:"boot"`   // son açılış zamanı; bilinmiyorsa 0
	Points   [][5]float64 `json:"points"` // [zaman, işlemci ort., işlemci en yüksek, bellek, oturum]
}

// deviceGaps cihazın aralıktaki sessiz dönemleridir (eskiden yeniye). Cihaz ilk kez görülmeden önceki
// süre kesinti değildir; sp nil ise cihaz aralıkta hiç log göndermemiştir.
func deviceGaps(d store.DeviceRow, sp *store.DeviceSpan, from, to, now time.Time, gap time.Duration) []gapJSON {
	if d.Status == "blocked" || d.FirstSeen.Unix() <= 0 {
		return nil
	}
	if to.After(now) {
		to = now
	}
	if d.FirstSeen.After(from) {
		from = d.FirstSeen
	}
	var out []gapJSON
	add := func(a, b time.Time) {
		if b.Sub(a) >= gap {
			out = append(out, gapJSON{From: ms(a), To: ms(b), Open: b.Equal(now)})
		}
	}
	if sp == nil {
		add(from, to)
		return out
	}
	add(from, sp.First)
	for _, g := range sp.Gaps {
		add(g[0], g[1])
	}
	add(sp.Last, to)
	return out
}

// devicesHealth cihaz başına log akışını, sessiz dönemleri ve sistem hatalarını verir.
func (s *server) devicesHealth(w http.ResponseWriter, r *http.Request) {
	now := s.Now()
	f, err := query.Parse(r.URL.Query(), now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	src, gap := query.ChooseSeries(f, now), healthGap
	if src == query.Raw {
		src = query.Minute
	}
	if src == query.Hour {
		gap = time.Hour
	}
	f = query.Snap(f, src)
	step := query.Step(f, src)
	ctx, cancel := s.ctx(r)
	defer cancel()
	devs, err := s.Store.Devices(ctx, now)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	flow, err := s.Store.DeviceFlow(ctx, f, src, step)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	spans, err := s.Store.DeviceSpans(ctx, f, src, gap)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	byDev := map[string]*store.DeviceSpan{}
	for i := range spans {
		byDev[spans[i].Devid] = &spans[i]
	}
	out := map[string]*deviceHealthJSON{}
	for _, d := range devs {
		if len(f.Devids) > 0 && !slices.Contains(f.Devids, d.Devid) {
			continue
		}
		h := &deviceHealthJSON{Points: [][2]int64{}, Gaps: []gapJSON{}}
		for _, g := range deviceGaps(d, byDev[d.Devid], f.From, f.To, now, gap) {
			h.Silent += g.To - g.From
			h.Gaps = append(h.Gaps, g)
		}
		h.GapCount = len(h.Gaps)
		slices.Reverse(h.Gaps)
		h.Gaps = h.Gaps[:min(len(h.Gaps), healthGapRows)]
		out[d.Devid] = h
	}
	for _, p := range flow {
		if h := out[p.Devid]; h != nil {
			h.Points = append(h.Points, [2]int64{ms(p.T), int64(p.Logs)})
			h.Errors += p.Errors
		}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{
		"from": ms(f.From), "to": ms(f.To), "step": step.Milliseconds(), "min_gap": gap.Milliseconds(), "devices": out,
	}})
}

// devicesPerf cihazların gönderdiği işlemci, bellek ve oturum bilgisidir; ham loglardan okunduğu için ayrı istenir.
func (s *server) devicesPerf(w http.ResponseWriter, r *http.Request) {
	f, err := query.Parse(r.URL.Query(), s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	step := max(query.Step(f, query.Minute), perfStep)
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.DevicePerf(ctx, f, step)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	out := map[string]*perfJSON{}
	for _, p := range list {
		d := out[p.Devid]
		if d == nil {
			d = &perfJSON{}
			out[p.Devid] = d
		}
		// Kovalar zaman sıralı: son kova en güncel değeri taşır.
		d.At, d.CPU, d.Mem, d.Sessions, d.Boot = ms(p.LastAt), p.LastCPU, p.LastMem, p.LastSess, 0
		if p.Uptime > 0 {
			d.Boot = ms(p.LastAt) - int64(p.Uptime)*1000
		}
		d.Points = append(d.Points, [5]float64{float64(ms(p.T)), p.CPU, p.CPUMax, p.Mem, p.Sessions})
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"step": step.Milliseconds(), "devices": out}})
}

const coverageDays = 7

// coverage cihazların son bir haftada hangi log türlerini gönderdiğini verir.
func (s *server) coverage(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := s.ctx(r)
	defer cancel()
	list, err := s.Store.Coverage(ctx, s.Now().Add(-coverageDays*24*time.Hour))
	if err != nil {
		s.fail(w, r, err)
		return
	}
	type seen struct {
		Count uint64 `json:"count"`
		Last  int64  `json:"last"`
	}
	out := map[string]map[string]seen{}
	for _, c := range list {
		if out[c.Devid] == nil {
			out[c.Devid] = map[string]seen{}
		}
		out[c.Devid][c.Family] = seen{c.Count, ms(c.Last)}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"days": coverageDays, "devices": out}})
}
