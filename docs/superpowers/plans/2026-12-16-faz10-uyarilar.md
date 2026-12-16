# Faz 10 Alerts — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Telegram and e-mail alerts for silent devices, collector down, low disk, threat spikes and unknown senders.

**Architecture:**
- New package `backend/internal/alerts`:
  - config file store;
  - Telegram and SMTP notifiers;
  - evaluator loop.
- Admin API in `internal/api/alerts.go`.
- An Alerts tab in Settings in the web app.

**Tech Stack:** Go 1.27 stdlib (net/smtp, net/http), React 19 + TS + vitest.

**Spec:** `docs/superpowers/specs/2026-12-16-faz10-uyarilar-design.md`

## Global Constraints
- Use the stdlib only; no new Go modules.
- Do not touch the collector or ingest code.
- All new server-side text is English.
- Web text goes through i18n (`web/src/i18n/tr.ts` and `en.ts` keep identical keys).
- Secrets never appear in API responses, logs or error texts:
  - redact the bot token and SMTP password from any error string;
  - Telegram URL errors contain the token, so redact them.
- Config file `/data/alerts/config.json`: mode 0600, atomic write (tmp + rename in the same dir). It is configured with `KYR_ALERTS_DIR` (default `/data/alerts`).
- Defaults:

  | Rule | Enabled | Threshold |
  |---|---|---|
  | device_silent | on | 10 |
  | collector_down | on | — |
  | disk_low | on | 7 |
  | threat_spike | off | 100 |
  | unknown_sender | off | — |

  Threshold ranges: device_silent 1–1440, disk_low 1–365, threat_spike 1–1000000.
- Cooldown 60 min; evaluation tick 60 s; threat window 5 min.
- SMTP port default 587; `tls` is one of `starttls` | `tls` | `none`.
- Timeouts: Telegram 10 s, SMTP 15 s.
- Commands:
  - `make test` (with `export PATH=$PATH:/usr/local/go/bin`);
  - `make web-test`;
  - `make web-npm ARGS="run build"`.
  - Never run `make web-build`, never touch the live stack, never sudo.
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus
1. **Secret leakage.** Tests:
   - GET `/api/alerts` never contains the token or password;
   - a Telegram failure error is redacted;
   - a PUT with an empty secret keeps the old one.
2. **Alert storms.** Tests:
   - the cooldown suppresses repeats within 60 min and re-sends after;
   - resolved is sent once;
   - one alert per silent device.
3. **A notifier failure must not stop the evaluator or other channels.** Test: Telegram returns 500 and e-mail still gets sent.
4. **Config file missing or corrupt.** Missing gives the defaults. Corrupt is logged and gives the defaults, and the next save overwrites it. Tests for both.
5. **No regression for viewers.** A viewer gets 403 on all `/api/alerts` routes, and the Alerts tab is hidden. Tests on both the API and the web side.

---

### Task 1: The alerts package (config, notifiers, evaluator)

**Files:** create `backend/internal/alerts/{config.go,notify.go,eval.go}` and their `_test.go` files.

**Produces:**
- `type Config struct`:
  - `Rules map[string]Rule`, where `Rule{Enabled bool; Threshold int}`;
  - `Telegram{Enabled bool; BotToken, ChatID string}`;
  - `Email{Enabled bool; Host string; Port int; Username, Password, From string; To []string; TLS string}`.
- `func Defaults() Config`
- `func (c Config) Validate() error`, with English messages, for example `"device_silent threshold must be 1-1440"`.
- `type FileStore struct{Dir string}` with:
  - `Load() (Config, error)`: a missing file gives `Defaults()` and a nil error; a corrupt file gives `Defaults()` and an error the caller logs;
  - `Save(Config) error`: atomic, 0600.
  - Merge stored rules over the defaults, so a new rule id gets its default.
- `type Notifier interface{ Send(ctx context.Context, text string) error }`
  - `NewTelegram(baseURL, token, chatID string, hc *http.Client)` (baseURL is injectable for tests);
  - `NewEmail(cfg Email)`, which implements STARTTLS, implicit TLS and plain modes; auth only when Username is set;
  - `Redact(err error, secrets ...string) error`.
- `type Source interface`:
  - `Devices(ctx, now) ([]store.DeviceRow, error)`;
  - `System(ctx, now) (store.SystemInfo, error)`;
  - `ThreatCount(ctx, since time.Time) (uint64, error)`;
  - `UnknownSenders(ctx) ([]model.UnknownSender, error)`.
  - Read the existing types in `internal/store` for exact field names. Add `ThreatCount` to `store.Reader` (`SELECT count() FROM logs WHERE type='utm' AND ts >= ?`), with an integration test in the existing style.
- `type Evaluator struct`, built with `NewEvaluator(src Source, load func() Config, notifiers func(Config) []Notifier, now func() time.Time, log *slog.Logger)`.
  - `Tick(ctx)` performs one evaluation.
  - `Run(ctx, every time.Duration, ready func() bool)` loops.
  - It keeps a state map keyed by alert key, and implements the firing, resolved and cooldown semantics from the spec.
  - Message format: `🔴 FIRING · <title>\n<detail>` and `🟢 RESOLVED · <title>`. Titles are English, for example `Device FG100 silent for 12 min`, `Collector is down`, `Disk full in ~5.2 days`, `Threat spike: 340 in 5 min`, `New unknown sender 10.0.0.9`.

**Steps:**
- [ ] Write the failing tests:
  - config round-trip, mode 0600, the missing and corrupt cases, and validation bounds;
  - a Telegram httptest server that receives the right chat_id and text;
  - a Telegram 500 whose error does not contain the token;
  - an e-mail test against a fake SMTP server (a minimal net.Listener speaking SMTP) that receives DATA with the text, in plain mode;
  - the evaluator with a fake Source, a fake clock and fake notifiers: firing, cooldown suppression, re-send after 60 min, resolved once, a per-device key, unknown_sender only for a new IP, disabled rules skipped, one notifier failing while the other still receives.
- [ ] Run `make test` and confirm FAIL.
- [ ] Implement.
- [ ] Run `make test` and confirm PASS.
- [ ] Commit `feat(alerts): uyarı kuralları, Telegram/e-posta gönderimi ve değerlendirici`.

### Task 2: API and wiring

**Files:**
- `backend/internal/api/alerts.go` and its test;
- `router.go`;
- `api.Deps`, or the server struct where Settings and GeoIP live: add `Alerts *alerts.FileStore` and `AlertSender func(cfg alerts.Config, channel string) (alerts.Notifier, error)`;
- `backend/internal/config/config.go`: `AlertsDir`, from `KYR_ALERTS_DIR`, default `/data/alerts`;
- `backend/cmd/api/main.go`: build the FileStore, start the `Evaluator.Run` goroutine with the existing `ready.Load` gate and a 60 s tick;
- `docker-compose.yml`: add the api volume `./data/alerts:/data/alerts`;
- `Makefile`: `up` also runs `mkdir -p data/alerts`.

**Produces:** the API from spec §API.
- The GET JSON shape: `{"rules":{"device_silent":{"enabled":true,"threshold":10},...},"telegram":{"enabled":false,"chat_id":"","bot_token_set":false},"email":{"enabled":false,"host":"","port":587,"username":"","from":"","to":[],"tls":"starttls","password_set":false}}`
- PUT takes the same shape. It also accepts `bot_token`/`password`: an empty value keeps the stored one. It accepts `bot_token_clear`/`password_clear` booleans.
- When `Alerts` is nil, the routes return 503 "Alerts unavailable".

**Steps:**
- [ ] Write the failing tests:
  - admin GET returns the defaults;
  - a PUT then GET round-trip with the secret masked (the response body does not contain the token);
  - a PUT with an empty token keeps it;
  - a PUT with an invalid threshold returns 400;
  - a viewer gets 403 on all three routes;
  - the test endpoint, using an injected fake sender, returns 204 on success and 502 with a redacted error on failure;
  - an unknown channel returns 400.
- [ ] Run `make test` and confirm FAIL.
- [ ] Implement.
- [ ] Run `make test` and confirm PASS. Also run `bash tests/install/run.sh` if the compose file or Makefile changes affect it.
- [ ] Commit `feat(api): uyarı ayarları API'si ve değerlendirici bağlantısı`.

### Task 3: The Alerts tab in the web app

**Files:**
- `web/src/features/settings/AlertsTab.tsx` and its test;
- `SettingsPage.tsx`: tab `alerts`, admin only;
- `components/Sidebar.tsx`: an Ayarlar sub-item `?tab=alerts`, admin only;
- `i18n/tr.ts` and `en.ts`.

**Produces:**
- A rules table: name, description, an enabled checkbox, and a threshold number input with its unit (dk/min, gün/days, adet/count). Collector_down and unknown_sender have no threshold.
- A Telegram card: enabled, chat id, and a bot token password input. Its placeholder is "•••• (kayıtlı)" when set. It has a "Kaldır" button that sets clear.
- An E-mail card: enabled, host, port, tls select, username, password (same pattern as the token), from, and to (a comma-separated input).
- Save calls PUT, then shows "Kaydedildi". A server message is shown as-is.
- Each card has a "Test mesajı gönder" button that POSTs the test. The button is disabled while there are unsaved changes, with the hint "Önce kaydedin". It shows success or the error.

**Steps:**
- [ ] Write the failing tests:
  - the tab is hidden for a viewer;
  - it renders the defaults from a mocked GET;
  - editing a threshold and saving sends the right PUT body, with no `bot_token` key when it is left empty;
  - the test button is disabled when the form is dirty;
  - the EN render shows "Alerts" and "Send test message".
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Implement.
- [ ] Run `make web-test` and `make web-npm ARGS="run build"` and confirm PASS.
- [ ] Commit `feat(web): Uyarılar sekmesi`.

### Task 4: Docs and live deploy (controller)
- [ ] README:
  - an "Uyarılar" section: rules, channels, how to create a Telegram bot (BotFather, chat id), Gmail app password notes, and that secrets live in `data/alerts/config.json`, which is not in backups;
  - an API table row.
- [ ] Deploy:
  - `mkdir -p data/alerts`;
  - the usual deploy order;
  - check that GET `/api/alerts` returns the defaults, and that a viewer gets 403 if a viewer account exists;
  - collector has no errors.
- [ ] The user configures the real Telegram/SMTP credentials themselves through the UI. The controller does not enter them.
- [ ] Commit.
