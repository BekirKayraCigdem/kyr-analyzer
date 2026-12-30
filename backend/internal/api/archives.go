package api

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"time"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/retention"
)

const (
	defaultKeepDays = 7
	maxKeepDays     = 30
	// Restore büyük bir günlük partition için uzun sürebilir (arşivleyici bağlamı istekten ayırır).
	restoreTimeout = 10 * time.Minute
)

// archiveID yol parametresini doğrular; geçersizse 400 yazar. SQL kurulmadan önce çağrılır.
func (s *server) archiveID(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.Archives == nil {
		writeError(w, http.StatusServiceUnavailable, "archives are unavailable")
		return "", false
	}
	id := r.PathValue("id")
	if !retention.ValidID(id) {
		writeError(w, http.StatusBadRequest, "invalid archive id: expected YYYYMMDD")
		return "", false
	}
	return id, true
}

func (s *server) archivesList(w http.ResponseWriter, r *http.Request) {
	if s.Archives == nil {
		writeError(w, http.StatusServiceUnavailable, "archives are unavailable")
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	l, err := s.Archives.List(ctx)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if l == nil {
		l = []retention.ArchiveInfo{}
	}
	writeJSON(w, http.StatusOK, envelope{Data: l})
}

func (s *server) archiveFail(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, retention.ErrBadID):
		writeError(w, http.StatusBadRequest, "invalid archive id: expected YYYYMMDD")
	case errors.Is(err, retention.ErrNotFound):
		writeError(w, http.StatusNotFound, "archive not found")
	case errors.Is(err, retention.ErrActive):
		writeError(w, http.StatusConflict, "partition is active in logs")
	case errors.Is(err, retention.ErrRestoring):
		writeError(w, http.StatusConflict, "a restore of this day is already in progress")
	case errors.Is(err, retention.ErrPinned):
		writeError(w, http.StatusConflict, "archive is restored and pinned; release it first")
	default:
		s.fail(w, r, err)
	}
}

func (s *server) archiveRestore(w http.ResponseWriter, r *http.Request) {
	id, ok := s.archiveID(w, r)
	if !ok {
		return
	}
	keep := defaultKeepDays
	var body struct {
		KeepDays *int `json:"keep_days"`
	}
	if r.ContentLength != 0 {
		if !decodeJSON(w, r, &body) {
			return
		}
		if body.KeepDays != nil {
			keep = *body.KeepDays
		}
	}
	if keep < 1 || keep > maxKeepDays {
		writeError(w, http.StatusBadRequest, "keep_days must be between 1 and 30")
		return
	}
	note(r).set("keep_days", strconv.Itoa(keep))
	_ = http.NewResponseController(w).SetWriteDeadline(time.Now().Add(restoreTimeout + 10*time.Second))
	ctx, cancel := contextTimeout(r, restoreTimeout)
	defer cancel()
	until := s.Now().UTC().Add(time.Duration(keep) * 24 * time.Hour)
	if err := s.Archives.RestorePinned(ctx, id, until); err != nil {
		s.archiveFail(w, r, err)
		return
	}
	writeJSON(w, http.StatusAccepted, envelope{Data: map[string]any{"id": id, "keep_until": until}})
}

func (s *server) archiveRelease(w http.ResponseWriter, r *http.Request) {
	id, ok := s.archiveID(w, r)
	if !ok {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Archives.Release(ctx, id); err != nil {
		s.archiveFail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) archiveDelete(w http.ResponseWriter, r *http.Request) {
	id, ok := s.archiveID(w, r)
	if !ok {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Archives.Delete(ctx, id); err != nil {
		s.archiveFail(w, r, err)
		return
	}
	// The row is marked deleted (hidden from the list). The files are removed by the host agent's
	// archive-prune job; if it cannot be requested now, the files stay until the job next runs.
	data := map[string]any{"pending": true}
	if s.Agent != nil {
		u, _ := auth.FromContext(r.Context())
		switch job, err := s.Agent.Request("archive-prune", u.Username); {
		case err == nil:
			data = map[string]any{"pending": false, "job": job}
		default:
			s.Log.Warn("archive-prune job could not be requested; files are removed on the next prune run", "archive", id, "err", err)
		}
	}
	writeJSON(w, http.StatusAccepted, envelope{Data: data})
}

func contextTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}
