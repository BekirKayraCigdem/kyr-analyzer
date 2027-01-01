package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"reflect"
	"strings"
	"testing"
	"time"

	"kyr-analyzer/backend/internal/alerts"
)

type fakeSender struct {
	err      error
	channel  string
	gotToken string
}

func (f *fakeSender) Send(_ context.Context, _ string) error { return f.err }

func withAlerts(t *testing.T, e *env, fs *fakeSender) {
	t.Helper()
	e.alerts = &alerts.FileStore{Dir: t.TempDir()}
	e.sender = func(cfg alerts.Config, channel string) (alerts.Notifier, error) {
		fs.channel, fs.gotToken = channel, cfg.Telegram.BotToken
		if channel != "telegram" && channel != "email" {
			return nil, errors.New("unknown channel")
		}
		return fs, nil
	}
	e.rebuild()
}

func TestAlertsGetDefaults(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	w := e.do("GET", "/api/alerts", "", "", e.login(t))
	if w.Code != 200 {
		t.Fatalf("code %d %s", w.Code, w.Body)
	}
	b := w.Body.String()
	for _, want := range []string{`"device_silent":{"enabled":true,"threshold":10}`, `"bot_token_set":false`, `"password_set":false`, `"tls":"starttls"`, `"to":[]`} {
		if !strings.Contains(b, want) {
			t.Errorf("%s yok: %s", want, b)
		}
	}
}

func TestAlertsPutRoundTripMasksSecret(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	body := `{"rules":{"device_silent":{"enabled":true,"threshold":5}},"telegram":{"enabled":true,"chat_id":"42","bot_token":"SEKRET-TOKEN"},"email":{"port":587,"tls":"starttls","to":[]}}`
	if w := e.do("PUT", "/api/alerts", "application/json", body, ck); w.Code != 204 {
		t.Fatalf("put %d %s", w.Code, w.Body)
	}
	w := e.do("GET", "/api/alerts", "", "", ck)
	if strings.Contains(w.Body.String(), "SEKRET-TOKEN") {
		t.Fatalf("sır sızdı: %s", w.Body)
	}
	if !strings.Contains(w.Body.String(), `"bot_token_set":true`) || !strings.Contains(w.Body.String(), `"threshold":5`) {
		t.Fatalf("beklenen alan yok: %s", w.Body)
	}
}

func TestAlertsPutEmptyTokenKeepsAndClearRemoves(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	put := func(tg string) int {
		return e.do("PUT", "/api/alerts", "application/json", `{"telegram":`+tg+`}`, ck).Code
	}
	if c := put(`{"enabled":true,"chat_id":"1","bot_token":"T1"}`); c != 204 {
		t.Fatal(c)
	}
	if c := put(`{"enabled":true,"chat_id":"2","bot_token":""}`); c != 204 {
		t.Fatal(c)
	}
	cfg, _ := e.alerts.Load()
	if cfg.Telegram.BotToken != "T1" || cfg.Telegram.ChatID != "2" {
		t.Fatalf("token korunmadı: %+v", cfg.Telegram)
	}
	if c := put(`{"enabled":false,"chat_id":"2","bot_token_clear":true}`); c != 204 {
		t.Fatal(c)
	}
	cfg, _ = e.alerts.Load()
	if cfg.Telegram.BotToken != "" {
		t.Fatalf("token silinmedi: %+v", cfg.Telegram)
	}
}

func TestAlertsPutInvalid(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	w := e.do("PUT", "/api/alerts", "application/json", `{"rules":{"device_silent":{"enabled":true,"threshold":0}}}`, e.login(t))
	if w.Code != 400 || !strings.Contains(w.Body.String(), "threshold") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
}

func TestAlertsViewerForbidden(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.loginAs(t, "izle", "dogru")
	for _, c := range [][2]string{{"GET", "/api/alerts"}, {"PUT", "/api/alerts"}, {"POST", "/api/alerts/test"}} {
		if w := e.do(c[0], c[1], "application/json", `{}`, ck); w.Code != http.StatusForbidden {
			t.Errorf("%s %s = %d", c[0], c[1], w.Code)
		}
	}
}

func TestAlertsUnavailable(t *testing.T) {
	e := newEnv(t)
	ck := e.login(t)
	for _, c := range [][2]string{{"GET", "/api/alerts"}, {"PUT", "/api/alerts"}, {"POST", "/api/alerts/test"}} {
		w := e.do(c[0], c[1], "application/json", `{"channel":"telegram"}`, ck)
		if w.Code != 503 || !strings.Contains(w.Body.String(), "Alerts unavailable") {
			t.Errorf("%s %s = %d %s", c[0], c[1], w.Code, w.Body)
		}
	}
}

func TestAlertsTestEndpoint(t *testing.T) {
	e := newEnv(t)
	fs := &fakeSender{}
	withAlerts(t, e, fs)
	ck := e.login(t)
	if err := e.alerts.Save(func() alerts.Config { c := alerts.Defaults(); c.Telegram.BotToken = "TOK123"; return c }()); err != nil {
		t.Fatal(err)
	}
	if w := e.do("POST", "/api/alerts/test", "application/json", `{"channel":"telegram"}`, ck); w.Code != 204 {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if fs.gotToken != "TOK123" {
		t.Errorf("token iletilmedi: %q", fs.gotToken)
	}
	fs.err = errors.New("boom TOK123 failed")
	w := e.do("POST", "/api/alerts/test", "application/json", `{"channel":"telegram"}`, ck)
	if w.Code != 502 || strings.Contains(w.Body.String(), "TOK123") || !strings.Contains(w.Body.String(), "boom") {
		t.Fatalf("%d %s", w.Code, w.Body)
	}
	if w := e.do("POST", "/api/alerts/test", "application/json", `{"channel":"sms"}`, ck); w.Code != 400 {
		t.Errorf("sms = %d", w.Code)
	}
}

func TestAlertsFeedViewerAndShape(t *testing.T) {
	e := newEnv(t)
	at := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	ev := alerts.FeedEvent{Key: "collector_down", Rule: "collector_down", Title: "Collector is down", State: "firing", At: at}
	e.feed = func() alerts.Feed { return alerts.Feed{Active: []alerts.FeedEvent{ev}, Events: []alerts.FeedEvent{ev}} }
	e.rebuild()
	w := e.do("GET", "/api/alerts/feed", "", "", e.loginAs(t, "izle", "dogru"))
	if w.Code != http.StatusOK {
		t.Fatalf("viewer feed = %d", w.Code)
	}
	var got struct {
		Data struct {
			Active []map[string]string `json:"active"`
			Events []map[string]string `json:"events"`
		} `json:"data"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	want := map[string]string{"key": "collector_down", "rule": "collector_down", "title": "Collector is down", "state": "firing", "at": "2026-12-16T12:00:00Z"}
	if len(got.Data.Active) != 1 || len(got.Data.Events) != 1 || !reflect.DeepEqual(got.Data.Active[0], want) || !reflect.DeepEqual(got.Data.Events[0], want) {
		t.Fatalf("shape: %s", w.Body.String())
	}
}

func TestAlertsFeedUnauthenticated(t *testing.T) {
	e := newEnv(t)
	if w := e.do("GET", "/api/alerts/feed", "", "", nil); w.Code != http.StatusUnauthorized {
		t.Fatalf("code = %d", w.Code)
	}
}

func TestAlertsFeedNoEvaluatorIsEmpty(t *testing.T) {
	e := newEnv(t)
	w := e.do("GET", "/api/alerts/feed", "", "", e.login(t))
	if w.Code != 200 || strings.TrimSpace(w.Body.String()) != `{"data":{"active":[],"events":[]}}` {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
}

func TestAlertsLangAndPanelURL(t *testing.T) {
	e := newEnv(t)
	withAlerts(t, e, &fakeSender{})
	ck := e.login(t)
	put := func(b string) int { return e.do("PUT", "/api/alerts", "application/json", b, ck).Code }
	if c := put(`{"lang":"tr","panel_url":" http://10.0.0.5/ ","rules":{"incident":{"enabled":true,"threshold":4}}}`); c != 204 {
		t.Fatal(c)
	}
	if c := put(`{"rules":{}}`); c != 204 { // eski istemci: dil ve adres korunur
		t.Fatal(c)
	}
	if b := e.do("GET", "/api/alerts", "", "", ck).Body.String(); !strings.Contains(b, `"lang":"tr","panel_url":"http://10.0.0.5"`) {
		t.Error(b)
	}
	for _, b := range []string{`{"lang":"de"}`, `{"panel_url":"ftp://x"}`, `{"rules":{"incident":{"enabled":true,"threshold":5}}}`} {
		if c := put(b); c != 400 {
			t.Errorf("%s: %d", b, c)
		}
	}
}
