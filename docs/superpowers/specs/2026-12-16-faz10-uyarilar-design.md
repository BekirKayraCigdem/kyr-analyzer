# Faz 10: Alerts (Telegram + e-mail) — Design

Status: the user approved the short design on 2026-12-16 ("onayla başla") and is short on tokens. Details not covered by that design are the controller's calls.

## Intent
Notify the administrator by Telegram and/or e-mail when something needs attention, without touching the ingest path. That means no risk of log loss.

## Rules (evaluated every 60 s in the API process)

| id | Fires when | Default | Threshold |
|---|---|---|---|
| `device_silent` | a device in `Reader.Devices` has gone quiet (its last log is older than threshold minutes). One alert per device. | on | 10 min (1–1440) |
| `collector_down` | `SystemInfo.CollectorAlive == false` | on | — |
| `disk_low` | `SystemInfo.DaysLeft > 0 && DaysLeft < threshold` | on | 7 days (1–365) |
| `threat_spike` | `type='utm'` log count in the last 5 min > threshold | off | 100 (1–1,000,000) |
| `unknown_sender` | a new IP appears in `Reader.UnknownSenders` that was not seen at the previous evaluation | off | — |

- **State:** each alert has a key (rule id plus subject, for example `device_silent:FG100`).
- **Firing:** the first time a condition is true, a "🔴 FIRING" message is sent. While it stays true, the message is not sent again within the cooldown (60 min). After the cooldown it is re-sent.
- **Resolved:** when a firing condition becomes false, one "🟢 RESOLVED" message is sent.
- `unknown_sender` has no resolved message.
- State lives in memory. A restart may re-send an active alert once; this is accepted.
- The evaluator skips a tick when the API is not ready. A query error in one rule is logged at warn and skips only that rule.

## Channels
- **Telegram:** `bot_token` and `chat_id`. Sending is a `POST https://api.telegram.org/bot<token>/sendMessage`, plain text, with a 10 s timeout.
- **E-mail:**
  - Settings: `host`, `port` (default 587), `username`, `password`, `from`, `to` (comma-separated list), `tls` (one of `starttls` | `tls` | `none`, default `starttls`).
  - Sent with `net/smtp`; 15 s timeout.
- Each channel has `enabled`.
- A message goes to every enabled channel. A failure on one channel is logged and does not block the others.

## Storage (secrets must not enter backups)
- The whole alert config, rules plus channels and secrets included, is one JSON file: `/data/alerts/config.json`.
  - Mode is 0600 and the write is atomic (tmp + rename).
  - The file sits on a new bind mount, `./data/alerts:/data/alerts`, on the api service only.
  - `make up` creates `data/alerts`.
- ClickHouse backups do not include the file.
- The API never returns secrets. GET replaces them with `"set": true/false` flags.
- On PUT, an empty or absent secret keeps the stored value, and an explicit `"clear": true` removes it.

## API (admin only; all new server text in English)
- `GET /api/alerts`: rules (id, enabled, threshold) and channels, with secrets masked.
- `PUT /api/alerts`: validates and saves. Responses:
  - `204` on success;
  - `400` with an English message on validation failure;
  - `503 "Alerts unavailable"` if the directory is not writable.
- `POST /api/alerts/test` with body `{"channel":"telegram"|"email"}`: sends "kyr-analyzer test message". Responses:
  - `204` on success;
  - `502` with the error text (secrets redacted) on failure.
- Changes take effect at the next tick, with no restart.

## UI
- A new **Uyarılar / Alerts** tab in Settings, admin only. It also appears as a sidebar sub-item under Ayarlar (`?tab=alerts`).
- It has a rules table (toggle and threshold), Telegram and E-mail cards, a "Test mesajı gönder / Send test message" button per channel, and Save.
- All text goes through i18n, in TR and EN.
- Server English messages are shown as-is in both languages; they are new English text.

## Non-goals
SMS, Slack, an alert history page, per-user recipients, and persisted alert state.

## Constraints
- No new Go dependencies (stdlib only).
- No changes to the collector or ingest.
- Tests use `httptest` servers for Telegram and a fake SMTP. No real network in tests.
- The Telegram base URL and the clock are injectable.
