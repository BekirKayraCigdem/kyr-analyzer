package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
)

const (
	savedSearchesKey  = "saved_searches"
	maxSavedSearches  = 50
	maxSavedName      = 80
	maxSavedQuery     = 2000
	maxSavedID        = 64
	maxSavedBodyBytes = 256 << 10
)

// savedSearch kullanıcının kayıtlı Logs araması; Query Logs sayfası URL arama dizesidir.
type savedSearch struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Query     string    `json:"query"`
	CreatedAt time.Time `json:"created_at"`
}

func validateSearches(list []savedSearch, now time.Time) error {
	if len(list) > maxSavedSearches {
		return fmt.Errorf("at most %d saved searches are allowed", maxSavedSearches)
	}
	seen := map[string]bool{}
	for i := range list {
		it := &list[i]
		it.Name = strings.TrimSpace(it.Name)
		if it.ID == "" || utf8.RuneCountInString(it.ID) > maxSavedID {
			return fmt.Errorf("saved search id must be 1-%d characters", maxSavedID)
		}
		if seen[it.ID] {
			return fmt.Errorf("duplicate saved search id %q", it.ID)
		}
		seen[it.ID] = true
		if n := utf8.RuneCountInString(it.Name); n < 1 || n > maxSavedName {
			return fmt.Errorf("saved search name must be 1-%d characters", maxSavedName)
		}
		if utf8.RuneCountInString(it.Query) > maxSavedQuery {
			return fmt.Errorf("saved search query must be at most %d characters", maxSavedQuery)
		}
		if strings.HasPrefix(it.Query, "?") {
			return errors.New("saved search query must not start with '?'")
		}
		if it.CreatedAt.IsZero() {
			it.CreatedAt = now.UTC()
		}
	}
	return nil
}

func (s *server) searchesGet(w http.ResponseWriter, r *http.Request) {
	user, ok := s.prefsUser(w, r)
	if !ok {
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	val, found, err := s.Prefs.Get(ctx, user, savedSearchesKey)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	list := []savedSearch{}
	if found {
		if err := json.Unmarshal([]byte(val), &list); err != nil || list == nil {
			s.Log.Warn("saved searches unreadable, returning empty list", "err", err)
			list = []savedSearch{}
		}
	}
	writeJSON(w, http.StatusOK, envelope{Data: list})
}

func (s *server) searchesPut(w http.ResponseWriter, r *http.Request) {
	user, ok := s.prefsUser(w, r)
	if !ok {
		return
	}
	if !isJSON(r) {
		writeError(w, http.StatusUnsupportedMediaType, "içerik türü application/json olmalı")
		return
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxSavedBodyBytes))
	if err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeError(w, http.StatusRequestEntityTooLarge, "Saved searches body too large")
			return
		}
		writeError(w, http.StatusBadRequest, "geçersiz istek gövdesi")
		return
	}
	var list []savedSearch
	if err := json.Unmarshal(raw, &list); err != nil || list == nil {
		writeError(w, http.StatusBadRequest, "body must be a JSON array of saved searches")
		return
	}
	if err := validateSearches(list, s.Now()); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	out, err := json.Marshal(list)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	ctx, cancel := s.ctx(r)
	defer cancel()
	if err := s.Prefs.Put(ctx, user, savedSearchesKey, string(out)); err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: list})
}
