package api

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"time"

	"kyr-analyzer/backend/internal/alerts"
	"kyr-analyzer/backend/internal/audit"
)

// AlertSenderFunc yapılandırmadan ve kanal adından bir bildirici kurar.
type AlertSenderFunc func(cfg alerts.Config, channel string) (alerts.Notifier, error)

type telegramView struct {
	Enabled     bool   `json:"enabled"`
	ChatID      string `json:"chat_id"`
	BotTokenSet bool   `json:"bot_token_set"`
}

type emailView struct {
	Enabled     bool     `json:"enabled"`
	Host        string   `json:"host"`
	Port        int      `json:"port"`
	Username    string   `json:"username"`
	From        string   `json:"from"`
	To          []string `json:"to"`
	TLS         string   `json:"tls"`
	PasswordSet bool     `json:"password_set"`
}

type alertsView struct {
	Rules    map[string]alerts.Rule `json:"rules"`
	Telegram telegramView           `json:"telegram"`
	Email    emailView              `json:"email"`
	// SearchRules salt okunur listedir; düzenleme /api/alerts/search-rules ile yapılır.
	SearchRules []alerts.SearchRule `json:"search_rules"`
	Lang        string              `json:"lang"`
	PanelURL    string              `json:"panel_url"`
}

func viewOf(c alerts.Config) alertsView {
	to := c.Email.To
	if to == nil {
		to = []string{}
	}
	sr := c.SearchRules
	if sr == nil {
		sr = []alerts.SearchRule{}
	}
	return alertsView{
		SearchRules: sr,
		Lang:        c.Lang,
		PanelURL:    c.PanelURL,
		Rules:       c.Rules,
		Telegram:    telegramView{c.Telegram.Enabled, c.Telegram.ChatID, c.Telegram.BotToken != ""},
		Email: emailView{c.Email.Enabled, c.Email.Host, c.Email.Port, c.Email.Username, c.Email.From, to, c.Email.TLS,
			c.Email.Password != ""},
	}
}

// alertsPut gövdesi: GET şekli + gizli alanlar (boş = koru) ve *_clear bayrakları.
type alertsPut struct {
	// Gönderilmeyen dil ve panel adresi değişmez.
	Lang     *string                `json:"lang"`
	PanelURL *string                `json:"panel_url"`
	Rules    map[string]alerts.Rule `json:"rules"`
	Telegram struct {
		Enabled       bool   `json:"enabled"`
		ChatID        string `json:"chat_id"`
		BotToken      string `json:"bot_token"`
		BotTokenClear bool   `json:"bot_token_clear"`
	} `json:"telegram"`
	Email struct {
		Enabled       bool     `json:"enabled"`
		Host          string   `json:"host"`
		Port          int      `json:"port"`
		Username      string   `json:"username"`
		Password      string   `json:"password"`
		PasswordClear bool     `json:"password_clear"`
		From          string   `json:"from"`
		To            []string `json:"to"`
		TLS           string   `json:"tls"`
	} `json:"email"`
}

// alertsReady uyarı deposu yoksa 503 yazar.
func (s *server) alertsReady(w http.ResponseWriter) bool {
	if s.Alerts == nil {
		writeError(w, http.StatusServiceUnavailable, "Alerts unavailable")
		return false
	}
	return true
}

func (s *server) alertsGet(w http.ResponseWriter, r *http.Request) {
	if !s.alertsReady(w) {
		return
	}
	cfg, err := s.Alerts.Load()
	if err != nil {
		s.Log.Warn("uyarı ayarı okunamadı, varsayılanlar gösteriliyor", "err", err)
	}
	writeJSON(w, http.StatusOK, envelope{Data: viewOf(cfg)})
}

func (s *server) alertsPut(w http.ResponseWriter, r *http.Request) {
	if !s.alertsReady(w) {
		return
	}
	var body alertsPut
	if !decodeJSON(w, r, &body) {
		return
	}
	s.alertsMu.Lock()
	defer s.alertsMu.Unlock()
	cur, err := s.Alerts.Load()
	if err != nil {
		s.Log.Warn("uyarı ayarı okunamadı, varsayılanlardan devam", "err", err)
	}
	cfg := alerts.Defaults()
	cfg.SearchRules = cur.SearchRules // gövdedeki search_rules yok sayılır
	cfg.Lang, cfg.PanelURL = cur.Lang, cur.PanelURL
	if body.Lang != nil {
		cfg.Lang = *body.Lang
	}
	if body.PanelURL != nil {
		cfg.PanelURL = strings.TrimRight(strings.TrimSpace(*body.PanelURL), "/")
	}
	for id, rl := range body.Rules {
		cfg.Rules[id] = rl
	}
	// Gövdede bulunmayan bilinmeyen kural kimliği Validate'te reddedilir (cfg.Rules'a eklendi).
	cfg.Telegram = alerts.Telegram{Enabled: body.Telegram.Enabled, ChatID: body.Telegram.ChatID, BotToken: cur.Telegram.BotToken}
	if body.Telegram.BotToken != "" {
		cfg.Telegram.BotToken = body.Telegram.BotToken
	}
	if body.Telegram.BotTokenClear {
		cfg.Telegram.BotToken = ""
	}
	e := body.Email
	cfg.Email = alerts.Email{Enabled: e.Enabled, Host: e.Host, Port: e.Port, Username: e.Username, Password: cur.Email.Password,
		From: e.From, To: e.To, TLS: e.TLS}
	if cfg.Email.Port == 0 {
		cfg.Email.Port = 587
	}
	if cfg.Email.TLS == "" {
		cfg.Email.TLS = "starttls"
	}
	if e.Password != "" {
		cfg.Email.Password = e.Password
	}
	if e.PasswordClear {
		cfg.Email.Password = ""
	}
	if err := cfg.Validate(); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	n := note(r)
	n.diff(viewOf(cur), viewOf(cfg))
	// İlk kez girilen gizli değer zaten *_set alanında görünür.
	if body.Telegram.BotToken != "" && cur.Telegram.BotToken != "" {
		n.set("telegram.bot_token", audit.Hidden)
	}
	if e.Password != "" && cur.Email.Password != "" {
		n.set("email.password", audit.Hidden)
	}
	if err := s.Alerts.Save(cfg); err != nil {
		s.Log.Warn("uyarı ayarı yazılamadı", "err", err)
		writeError(w, http.StatusServiceUnavailable, "Alerts unavailable")
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *server) alertsTest(w http.ResponseWriter, r *http.Request) {
	if !s.alertsReady(w) {
		return
	}
	var body struct {
		Channel string `json:"channel"`
	}
	if !decodeJSON(w, r, &body) {
		return
	}
	if body.Channel != "telegram" && body.Channel != "email" {
		writeError(w, http.StatusBadRequest, "unknown channel")
		return
	}
	note(r).target = body.Channel
	cfg, err := s.Alerts.Load()
	if err != nil {
		s.Log.Warn("uyarı ayarı okunamadı", "err", err)
	}
	if s.AlertSender == nil {
		writeError(w, http.StatusServiceUnavailable, "Alerts unavailable")
		return
	}
	n, err := s.AlertSender(cfg, body.Channel)
	if err != nil {
		writeError(w, http.StatusBadRequest, alerts.Redact(err, secretsOf(cfg)...).Error())
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	text := "kyr-analyzer test message"
	if cfg.Lang == "tr" {
		text = "kyr-analyzer deneme mesajı"
	}
	if err := n.Send(ctx, text); err != nil {
		rerr := alerts.Redact(err, secretsOf(cfg)...)
		msg := rerr.Error()
		if errors.Is(rerr, context.Canceled) {
			msg = "request canceled"
		}
		writeError(w, http.StatusBadGateway, msg)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func secretsOf(c alerts.Config) []string {
	return []string{c.Telegram.BotToken, c.Email.Password}
}

// alertsFeed etkin uyarıları ve son olayları döndürür (her kimliği doğrulanmış rol).
func (s *server) alertsFeed(w http.ResponseWriter, r *http.Request) {
	f := alerts.Feed{}
	if s.AlertFeed != nil {
		f = s.AlertFeed()
	}
	if f.Active == nil {
		f.Active = []alerts.FeedEvent{}
	}
	if f.Events == nil {
		f.Events = []alerts.FeedEvent{}
	}
	writeJSON(w, http.StatusOK, envelope{Data: f})
}
