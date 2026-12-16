package api

import (
	"context"
	"errors"
	"net/http"
	"time"

	"kyr-analyzer/backend/internal/retention"
)

const (
	defaultKeepDays = 7
	maxKeepDays     = 30
	// Restore büyük bir günlük partition için uzun sürebilir.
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
		writeError(w, http.StatusConflict, "partition is already active in logs; nothing to restore")
	case errors.Is(err, retention.ErrPinned):
		writeError(w, http.StatusConflict, "archive is restored and pinned; release it first")
	case errors.Is(err, retention.ErrUnsupported):
		writeError(w, http.StatusNotImplemented, "archive deletion is not supported")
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
	w.WriteHeader(http.StatusNoContent)
}

func contextTimeout(r *http.Request, d time.Duration) (context.Context, context.CancelFunc) {
	return context.WithTimeout(r.Context(), d)
}
