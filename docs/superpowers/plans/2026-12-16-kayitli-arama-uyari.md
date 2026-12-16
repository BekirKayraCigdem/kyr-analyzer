# Saved searches + alert from search — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Users save Logs searches and reopen them in one click; admins turn a search into an alert rule ("≥ N matching logs in the last W minutes") that fires through the existing Telegram/e-mail channels and the alert feed.

**Architecture:** Saved searches are per-user JSON in the existing `user_prefs` table (key `saved_searches`). Search alert rules live in the existing alerts config file as `search_rules`, edited only through dedicated admin endpoints; the existing alert Evaluator counts matches with `store.Reader.CountLogs` each tick.

**Tech Stack:** Go 1.27 + ClickHouse 26.3; React 19 + TS + TanStack Query + Radix/shadcn-style UI in `web/src/components/ui/` + vitest.

**Spec:** none separate; the user chose this roadmap item ("Saved searches and alert-from-search", item 7) and handed full control ("kontrol sende"). Decisions here are the controller's rulings.

## Global Constraints

- Server-side text (logs, errors, alert titles) in English; UI strings in both `web/src/i18n/en.ts` and `tr.ts`.
- Existing endpoints keep their behavior; `PUT /api/alerts` must keep the stored `search_rules` untouched (ignore any `search_rules` in its body) so the existing Alerts tab cannot wipe them.
- Limits: saved searches per user ≤ 50, name 1–80 chars (trimmed), query ≤ 2000 chars. Search rules ≤ 20, name 1–80, query ≤ 2000, `window_min` 1–1440, `threshold` 1–1,000,000.
- Tests: `make test` (-race), `make test-integration` (then it tears the test stack down), `make web-test`, `make web-npm ARGS="run build"`. Never `make web-build`.
- Subagents never touch the live stack: `docker compose` only with `-f docker-compose.test.yml`; no sudo.

## Review Focus

1. A search rule whose stored query no longer parses (e.g. field renamed) must not break the evaluator for other rules: log a WARN and skip it.
2. CountLogs timeout (`ok=false`) for a rule: skip that rule this tick, keep its firing state (no flap to RESOLVED).
3. Deleting or disabling a rule clears its active alert without sending RESOLVED notifications spam (same as `dropRule` today).
4. Stored rule query must never carry a time range: `from`, `to`, `range`, `limit`, `cursor`, `columns`, `ps` are stripped on save; the evaluator sets `from = now - window`, `to = now`.
5. A non-admin must not see the "Create alert" action and must get 403 from the endpoints.

---

### Task 1: Backend

**Files:**
- Modify: `backend/internal/alerts/config.go`: `type SearchRule struct { ID string \`json:"id"\`; Name string \`json:"name"\`; Query string \`json:"query"\`; WindowMin int \`json:"window_min"\`; Threshold int \`json:"threshold"\`; Enabled bool \`json:"enabled"\` }`; `Config.SearchRules []SearchRule \`json:"search_rules"\``; `Validate` enforces the limits above, unique IDs; `func NormalizeSearchQuery(raw string) (string, error)` strips the keys in Review Focus 4 and rejects queries that `query.Parse` rejects (parse with a fixed `now`). ID = 12 lowercase hex chars from crypto/rand.
- Modify: `backend/internal/alerts/eval.go`: `Source` gains `CountLogs(ctx context.Context, f query.Filter) (uint64, bool, error)`; after the fixed rules, each enabled search rule: build values from its query, set from/to (ms) for the window, `query.Parse`, `CountLogs` (15 s query timeout as today); `count >= threshold` → active key `search:<id>`, title `Search "<name>": <count> logs in <window> min`, detail = the query string. Rules removed/disabled → drop their keys (reuse `dropRule` with id `search:<id>`). Feed `Rule` field = `"search"`.
- Modify: `backend/internal/api/router.go` + new `backend/internal/api/searchrules.go`: admin-only `POST /api/alerts/search-rules` (body `{name, query, window_min, threshold}` → 201 `{"data": SearchRule}` with `enabled: true`), `PATCH /api/alerts/search-rules/{id}` (any subset of `name, window_min, threshold, enabled` → 200 rule; 404 unknown id), `DELETE /api/alerts/search-rules/{id}` (204; 404 unknown). All under `alertsMu`, read-modify-write the FileStore, validate, 400 with the English message on invalid input, 409 when the 21st rule is added. Modify `alertsPut` to keep stored `SearchRules`.
- Saved searches: `GET /api/me/prefs/searches` → `{"data":[{id,name,query,created_at}]}` (empty array if none); `PUT /api/me/prefs/searches` body = whole array (client-generated ids allowed, server validates limits/unique ids) → 200 echo. Stored as JSON in `user_prefs` key `saved_searches` (same store as the overview prefs). Query here is the Logs page URL search string; server only checks length and that it does not start with `?`.
- Tests: config validation/normalize table tests; evaluator tests with a fake Source (fires at threshold, below threshold resolves, timeout keeps state, bad query skipped, removal drops); handler tests (admin vs viewer 403, 409 cap, PUT /api/alerts preserves rules, prefs round-trip and limits).

### Task 2: Web

**Files:** `web/src/features/logs/` (new `SavedSearches.tsx`, `SearchAlertDialog.tsx`, edits in `LogsPage.tsx`/`FilterBar.tsx` toolbar), `web/src/features/settings/AlertsTab.tsx` (new "Search alerts" section), `web/src/api/types.ts`, `web/src/i18n/en.ts`, `tr.ts`, tests next to them.

- Logs toolbar: a "Saved searches" dropdown (list; click navigates to `/logs?<query>`; each item has a delete action; "Save current search…" opens a small dialog asking for a name). The saved query = current URL search minus `ip`, `ps`, `from`, `to` (keep `range` when relative). Uses GET/PUT `/api/me/prefs/searches` (optimistic list update, toast on error).
- Logs toolbar (admin only, `useMe` role): "Create alert" button opens a dialog: name (default = active search text or "Search alert"), window (select: 5, 15, 60, 1440 min), threshold (number ≥ 1). Sends `POST /api/alerts/search-rules` with `query` = the same API params the page uses for `/api/logs` minus `limit`, `cursor`, `columns`. Success toast with a link to Settings › Alerts.
- Settings › Alerts: "Search alerts" section listing rules (name, "≥ threshold in window", enabled switch → PATCH, delete → DELETE with confirm-less undo-free toast as other deletes in the app do, "Open in Logs" link → `/logs?<query>` — query is API-form; map `type`/`f`/`q`/`devid` as the Logs URL understands, falling back to passing through). Empty state text when none.
- Copy (EN / TR): "Saved searches" / "Kayıtlı aramalar"; "Save current search" / "Mevcut aramayı kaydet"; "Create alert" / "Uyarı oluştur"; "Search alerts" / "Arama uyarıları"; "No search alerts yet. Create one from the Logs page." / "Henüz arama uyarısı yok. Log sayfasından oluşturabilirsiniz."; "Fire when at least {n} logs match in {w}" / "{w} içinde en az {n} log eşleşirse uyar".
- Tests: save/list/delete saved search; navigating applies query; Create alert hidden for viewer; dialog posts the right body; Alerts tab lists, toggles, deletes rules; empty state.
