package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/report"
)

// reportTimeout HTTP WriteTimeout'tan (60 sn) kısadır: istemci kopan bağlantı değil JSON hata görür.
const reportTimeout = 50 * time.Second

func (s *server) reportsReady(w http.ResponseWriter) bool {
	if s.Reports == nil {
		writeError(w, http.StatusServiceUnavailable, "Reports unavailable")
		return false
	}
	return true
}

// reportFail bilinen rapor hatalarını duruma eşler.
func (s *server) reportFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, report.ErrBusy):
		writeError(w, http.StatusTooManyRequests, report.ErrBusy.Error())
	case errors.Is(err, report.ErrNoSchedule):
		writeError(w, http.StatusNotFound, report.ErrNoSchedule.Error())
	case errors.Is(err, report.ErrFull):
		writeError(w, http.StatusConflict, report.ErrFull.Error())
	case errors.Is(err, report.ErrNoEmail):
		writeError(w, http.StatusBadRequest, report.ErrNoEmail.Error())
	default:
		s.fail(w, r, err)
	}
}

func (s *server) reportPDF(w http.ResponseWriter, r *http.Request) {
	if !s.reportsReady(w) {
		return
	}
	q := r.URL.Query()
	sp, err := report.ParseSpec(q, s.Now())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	u, _ := auth.FromContext(r.Context())
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	b, err := s.Reports.Build(ctx, sp, u.Username, false)
	if err != nil {
		s.reportFail(w, r, err)
		return
	}
	disp := "inline"
	if q.Get("download") == "1" {
		disp = "attachment"
	}
	w.Header().Set("Content-Type", "application/pdf")
	w.Header().Set("Content-Disposition", disp+`; filename="`+s.Reports.FileName(sp)+`"`)
	w.Header().Set("Content-Length", strconv.Itoa(len(b)))
	_, _ = w.Write(b)
}

func (s *server) schedulesList(w http.ResponseWriter, r *http.Request) {
	if !s.reportsReady(w) {
		return
	}
	list, err := s.Reports.List()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	email := false
	if s.Alerts != nil {
		if c, err := s.Alerts.Load(); err == nil {
			email = c.Email.Enabled && c.Email.Host != ""
		}
	}
	writeJSON(w, http.StatusOK, envelope{Data: map[string]any{"schedules": list, "email_ready": email, "timezone": s.Reports.Loc.String()}})
}

// decodeSchedule gövdeyi okur ve doğrular.
func decodeSchedule(w http.ResponseWriter, r *http.Request) (report.Schedule, bool) {
	var x report.Schedule
	if !decodeJSON(w, r, &x) {
		return x, false
	}
	if err := x.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return x, false
	}
	return x, true
}

func (s *server) scheduleCreate(w http.ResponseWriter, r *http.Request) {
	if !s.reportsReady(w) {
		return
	}
	x, ok := decodeSchedule(w, r)
	if !ok {
		return
	}
	u, _ := auth.FromContext(r.Context())
	x, err := s.Reports.Create(x, u.Username)
	if err != nil {
		s.reportFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusCreated, envelope{Data: x})
}

func (s *server) scheduleUpdate(w http.ResponseWriter, r *http.Request) {
	if !s.reportsReady(w) {
		return
	}
	x, ok := decodeSchedule(w, r)
	if !ok {
		return
	}
	x.ID = r.PathValue("id")
	x, err := s.Reports.Update(x)
	if err != nil {
		s.reportFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: x})
}

func (s *server) scheduleDelete(w http.ResponseWriter, r *http.Request) {
	if !s.reportsReady(w) {
		return
	}
	if err := s.Reports.Delete(r.PathValue("id")); err != nil {
		s.reportFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// scheduleSend planı beklemeden şimdi gönderir (deneme). Posta hatası gizli bilgisiz iletilir.
func (s *server) scheduleSend(w http.ResponseWriter, r *http.Request) {
	if !s.reportsReady(w) {
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), reportTimeout)
	defer cancel()
	err := s.Reports.Send(ctx, r.PathValue("id"), s.Now())
	switch {
	case err == nil:
		w.WriteHeader(http.StatusNoContent)
	case errors.Is(err, report.ErrMail):
		writeError(w, http.StatusBadGateway, err.Error())
	default:
		s.reportFail(w, r, err)
	}
}
