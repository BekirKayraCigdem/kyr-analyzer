package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"kyr-analyzer/backend/internal/auth"
	"kyr-analyzer/backend/internal/prefs"
	"kyr-analyzer/backend/internal/store"
)

// PrefsStore kullanıcı tercihi okuma/yazma bağımlılığıdır; *store.PrefStore uygular.
type PrefsStore interface {
	Get(ctx context.Context, username, key string) (string, bool, error)
	Put(ctx context.Context, username, key, value string) error
	Delete(ctx context.Context, username, key string) error
	DeleteUser(ctx context.Context, username string) error
}

var _ PrefsStore = (*store.PrefStore)(nil)

const overviewKey = "overview"

// prefsUser oturum kullanıcısını döndürür; tercih deposu yoksa 503 yazıp false verir.
// Kullanıcı adı her zaman oturumdan gelir, istek başka kullanıcıyı adlandıramaz.
func (s *server) prefsUser(w http.ResponseWriter, r *http.Request) (string, bool) {
	if s.Prefs == nil {
		writeError(w, http.StatusServiceUnavailable, "Tercihler kullanılamıyor")
		return "", false
	}
	u, ok := auth.FromContext(r.Context())
	if !ok {
		writeError(w, http.StatusUnauthorized, "oturum gerekli")
		return "", false
	}
	return u.Username, true
}

func (s *server) overviewGet(w http.ResponseWriter, r *http.Request) {
	user, ok := s.prefsUser(w, r)
	if !ok {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	val, found, err := s.Prefs.Get(ctx, user, overviewKey)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if !found {
		writeJSON(w, http.StatusOK, envelope{Data: nil})
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: json.RawMessage(val)})
}

func (s *server) overviewPut(w http.ResponseWriter, r *http.Request) {
	user, ok := s.prefsUser(w, r)
	if !ok {
		return
	}
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "içerik türü application/json olmalı")
		return
	}
	body, err := io.ReadAll(http.MaxBytesReader(w, r.Body, prefs.MaxBytes))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "Düzen çok büyük")
			return
		}
		writeError(w, http.StatusBadRequest, "geçersiz istek gövdesi")
		return
	}
	if err := prefs.ValidateOverview(body); err != nil {
		var ve *prefs.ValidationError
		if errors.As(err, &ve) {
			writeError(w, http.StatusBadRequest, ve.Msg)
			return
		}
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Prefs.Put(ctx, user, overviewKey, string(body)); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) overviewDelete(w http.ResponseWriter, r *http.Request) {
	user, ok := s.prefsUser(w, r)
	if !ok {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Prefs.Delete(ctx, user, overviewKey); err != nil {
		s.fail(w, r, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}
