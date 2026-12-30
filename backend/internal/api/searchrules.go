package api

import (
	"net/http"
	"strings"

	"kyr-analyzer/backend/internal/alerts"
)

// searchRuleBody arama kuralı oluşturma gövdesidir.
type searchRuleBody struct {
	Name      string `json:"name"`
	Query     string `json:"query"`
	WindowMin int    `json:"window_min"`
	Threshold int    `json:"threshold"`
}

func (s *server) searchRuleCreate(w http.ResponseWriter, r *http.Request) {
	if !s.alertsReady(w) {
		return
	}
	var body searchRuleBody
	if !decodeJSON(w, r, &body) {
		return
	}
	q, err := alerts.NormalizeSearchQuery(body.Query)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	id, err := alerts.NewSearchRuleID()
	if err != nil {
		s.fail(w, r, err)
		return
	}
	rule := alerts.SearchRule{ID: id, Name: strings.TrimSpace(body.Name), Query: q, WindowMin: body.WindowMin, Threshold: body.Threshold, Enabled: true}
	if err := alerts.ValidateSearchRule(rule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	cfg, err := s.Alerts.Load()
	if err != nil {
		s.Log.Warn("uyarı ayarı okunamadı", "err", err)
		writeError(w, http.StatusInternalServerError, "Alerts config could not be read")
		return
	}
	if len(cfg.SearchRules) >= alerts.MaxSearchRules {
		writeError(w, http.StatusConflict, "at most 20 search rules are allowed")
		return
	}
	note(r).target = rule.Name
	note(r).diff(nil, rule, "id", "name")
	cfg.SearchRules = append(append([]alerts.SearchRule{}, cfg.SearchRules...), rule)
	if !s.saveAlerts(w, cfg) {
		return
	}
	writeJSON(w, http.StatusCreated, envelope{Data: rule})
}

func (s *server) searchRulePatch(w http.ResponseWriter, r *http.Request) {
	if !s.alertsReady(w) {
		return
	}
	var body struct {
		Name      *string `json:"name"`
		WindowMin *int    `json:"window_min"`
		Threshold *int    `json:"threshold"`
		Enabled   *bool   `json:"enabled"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	id := r.PathValue("id")
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	cfg, err := s.Alerts.Load()
	if err != nil {
		s.Log.Warn("uyarı ayarı okunamadı", "err", err)
		writeError(w, http.StatusInternalServerError, "Alerts config could not be read")
		return
	}
	rules := append([]alerts.SearchRule{}, cfg.SearchRules...)
	idx := -1
	for i := range rules {
		if rules[i].ID == id {
			idx = i
		}
	}
	if idx < 0 {
		writeError(w, http.StatusNotFound, "Search rule not found")
		return
	}
	rule := rules[idx]
	if body.Name != nil {
		rule.Name = strings.TrimSpace(*body.Name)
	}
	if body.WindowMin != nil {
		rule.WindowMin = *body.WindowMin
	}
	if body.Threshold != nil {
		rule.Threshold = *body.Threshold
	}
	if body.Enabled != nil {
		rule.Enabled = *body.Enabled
	}
	if err := alerts.ValidateSearchRule(rule); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	note(r).target = rule.Name
	note(r).diff(rules[idx], rule)
	rules[idx] = rule
	cfg.SearchRules = rules
	if !s.saveAlerts(w, cfg) {
		return
	}
	writeJSON(w, http.StatusOK, envelope{Data: rule})
}

func (s *server) searchRuleDelete(w http.ResponseWriter, r *http.Request) {
	if !s.alertsReady(w) {
		return
	}
	id := r.PathValue("id")
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	cfg, err := s.Alerts.Load()
	if err != nil {
		s.Log.Warn("uyarı ayarı okunamadı", "err", err)
		writeError(w, http.StatusInternalServerError, "Alerts config could not be read")
		return
	}
	rules := make([]alerts.SearchRule, 0, len(cfg.SearchRules))
	found := false
	for _, rl := range cfg.SearchRules {
		if rl.ID == id {
			found = true
			note(r).target = rl.Name
			continue
		}
		rules = append(rules, rl)
	}
	if !found {
		writeError(w, http.StatusNotFound, "Search rule not found")
		return
	}
	cfg.SearchRules = rules
	if !s.saveAlerts(w, cfg) {
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// saveAlerts yapılandırmayı doğrulayıp yazar; hata durumunda yanıtı yazar. alertsMu elde olmalı.
func (s *server) saveAlerts(w http.ResponseWriter, cfg alerts.Config) bool {
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return false
	}
	if err := s.Alerts.Save(cfg); err != nil {
		s.Log.Warn("uyarı ayarı yazılamadı", "err", err)
		writeError(w, http.StatusServiceUnavailable, "Alerts unavailable")
		return false
	}
	return true
}
