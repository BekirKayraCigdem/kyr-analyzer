package api

import (
	"net/http"
	"slices"

	"kyr-analyzer/backend/internal/posture"
	"kyr-analyzer/backend/internal/query"
)

type postureSubjectJSON struct {
	Name  string `json:"name"`
	Devid string `json:"devid"`
}

type postureReasonJSON struct {
	Area     string               `json:"area"`
	Kind     string               `json:"kind"`
	Severity string               `json:"severity"`
	Count    int                  `json:"count"`
	Points   float64              `json:"points"`
	Subjects []postureSubjectJSON `json:"subjects"`
}

type postureAreaJSON struct {
	Name   string  `json:"name"`
	Max    float64 `json:"max"`
	Points float64 `json:"points"`
}

type postureDeviceJSON struct {
	Devid string `json:"devid"`
	Score int    `json:"score"`
	Level string `json:"level"`
	Top   string `json:"top"` // en çok puan düşüren neden; yoksa boş
}

type postureDayJSON struct {
	Day   string `json:"day"`
	Score int    `json:"score"`
}

type postureJSON struct {
	HasData  bool                `json:"has_data"`
	Scanning bool                `json:"scanning"` // anomali taraması açık
	Score    int                 `json:"score"`
	Level    string              `json:"level"`
	Critical bool                `json:"critical"`
	Areas    []postureAreaJSON   `json:"areas"`
	Reasons  []postureReasonJSON `json:"reasons"`
	Devices  []postureDeviceJSON `json:"devices"`
	History  []postureDayJSON    `json:"history"` // birden çok cihaz seçiliyse boş: yalnız toplam ve tek cihaz puanı saklanır
}

// postureGet güvenlik durumunu, puanı düşüren nedenleri ve günlük geçmişi verir.
func (s *server) postureGet(w http.ResponseWriter, r *http.Request) {
	days := 30
	switch r.URL.Query().Get("days") {
	case "", "30":
	case "90":
		days = 90
	default:
		s.fail(w, r, &query.Error{Msg: "days must be 30 or 90"})
		return
	}
	if s.Posture == nil {
		writeError(w, http.StatusServiceUnavailable, "Security score unavailable")
		return
	}
	devids := r.URL.Query()["devid"]
	ctx, cancel := s.ctx(r)
	defer cancel()
	in, err := s.Posture.Load(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	p := posture.Compute(in, devids)
	out := postureJSON{HasData: p.HasData, Scanning: s.Anomalies != nil && s.Anomalies.Status(ctx).Enabled, Score: p.Score, Level: p.Level, Critical: p.Critical,
		Areas: []postureAreaJSON{}, Reasons: []postureReasonJSON{}, Devices: []postureDeviceJSON{}, History: []postureDayJSON{}}
	for _, a := range p.Areas {
		out.Areas = append(out.Areas, postureAreaJSON{a.Name, a.Max, a.Points})
	}
	for _, x := range p.Reasons {
		j := postureReasonJSON{x.Area, x.Kind, x.Severity, x.Count, x.Points, []postureSubjectJSON{}}
		for _, y := range x.Subjects {
			j.Subjects = append(j.Subjects, postureSubjectJSON{y.Name, y.Devid})
		}
		out.Reasons = append(out.Reasons, j)
	}
	for _, d := range in.Devices {
		if len(devids) > 0 && !slices.Contains(devids, d.Devid) {
			continue
		}
		x := posture.Compute(in, []string{d.Devid})
		if !x.HasData {
			continue
		}
		j := postureDeviceJSON{Devid: d.Devid, Score: x.Score, Level: x.Level}
		if len(x.Reasons) > 0 {
			j.Top = x.Reasons[0].Kind
		}
		out.Devices = append(out.Devices, j)
	}
	slices.SortStableFunc(out.Devices, func(a, b postureDeviceJSON) int { return a.Score - b.Score })
	if len(devids) < 2 {
		dev := ""
		if len(devids) == 1 {
			dev = devids[0]
		}
		list, err := s.Posture.History(ctx, dev, days)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		today := s.Posture.Today()
		for _, d := range list {
			if d.Day != today || !p.HasData {
				out.History = append(out.History, postureDayJSON{d.Day, d.Score})
			}
		}
		if p.HasData { // saklanan puan yarım saate kadar eski olabilir
			out.History = append(out.History, postureDayJSON{today, p.Score})
		}
	}
	writeJSON(w, http.StatusOK, envelope{Data: out})
}
