# Küçük eksikler Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Logs page size kept in the URL, an exact total for any filtered log view, and janitor archive failures visible in Settings › Storage.

**Architecture:** Backend adds `GET /api/logs/count` (same filter params as `/api/logs`, count() with a 5 s cap) and an `archive_failures` column in `collector_stats` that the collector fills from the janitor and `/api/storage` sums over 24 h. Web reads `ps` from the URL, asks `/api/logs/count` for the total, and shows a warning banner in the Storage tab.

**Tech Stack:** Go 1.27 + ClickHouse 26.3; React 19 + TS + TanStack Query + vitest.

**Spec:** none (small change; the user listed these three gaps verbatim: "Logs sayfa boyutu URL'de, filtreli log toplam sayısı, archive_failures UI'da"). Rulings below are the controller's.

## Global Constraints

- Server-side text (logs, errors) in English for new code; UI strings in both `web/src/i18n/en.ts` and `tr.ts`.
- No log loss, no behavior change to existing endpoints' responses except additive fields.
- `make test` (with -race), `make test-integration` (then `docker compose -f docker-compose.test.yml down -v`), `make web-test`, `make web-npm ARGS="run build"` must pass. Never `make web-build`.
- Subagents never touch the live stack: `docker compose` only with `-f docker-compose.test.yml`; no sudo.

## Review Focus

1. `/api/logs/count` on a huge range with a text search must not hang the UI: capped at 5 s, returns `{"data":{"total":null}}` instead of an error on timeout.
2. Invalid `ps` in the URL (e.g. `ps=7`, `ps=abc`) falls back to the default page size and is not echoed into the API call.
3. Old collector_stats rows (before migration 0019) sum as 0 archive failures.
4. Count and page must use the identical filter (same tab types, sub fields, columns irrelevant) or the "1–50 of N" line lies.
5. Changing page size resets to page 1 (existing behavior kept).

---

### Task 1: Backend (count endpoint + archive_failures)

**Files:**
- Create: `backend/migrations/0019_archive_failures.sql` — `ALTER TABLE collector_stats ADD COLUMN IF NOT EXISTS archive_failures UInt64 DEFAULT 0;`
- Modify: `backend/internal/store/system_test.go` (migration list now 19, `got[18] == "0019_archive_failures.sql"`), and every hardcoded `len(applied) != N` in `backend/internal/store/*_test.go` (+1 each).
- Modify: `backend/internal/model/device.go`, `backend/internal/store/clickhouse.go` (insert), `backend/internal/store/system.go` (sum), `backend/cmd/collector/main.go` + `pending.go` (delta of `janitor.ArchiveFailures()` per stats interval, kept across outages like the other counters), `backend/internal/api/json.go` (`archive_failures` in collector stats JSON).
- Modify: `backend/internal/api/storage.go`: add `"archive_failures_24h": <uint64>` at the top level of the `/api/storage` response (sum of `collector_stats.archive_failures` over the last 24 h).
- Modify: `backend/internal/store/logs.go`: `func (r *Reader) CountLogs(ctx context.Context, f query.Filter) (total uint64, ok bool, err error)` — `SELECT count() FROM logs WHERE <buildWhere(f, query.Raw, false)> SETTINGS max_execution_time = 5`; ClickHouse timeout (exception code 159 TIMEOUT_EXCEEDED) → `ok=false, err=nil`.
- Modify: `backend/internal/api/router.go` (interface + `route("GET", "/api/logs/count", hf(s.logCount), authed)` registered BEFORE `/api/logs/{id}`), `backend/internal/api/handlers.go` (`logCount`: parse filter exactly like `logs` handler, ignore limit/cursor/columns; respond `{"data":{"total":N}}` or `{"data":{"total":null}}`).
- Tests: unit tests for handler (fake store: ok, timeout→null, bad filter→400), integration test for `CountLogs` with a filter, integration check that the collector_stats sum includes archive_failures.

### Task 2: Web (ps in URL, filtered total, storage warning)

**Files:**
- Modify: `web/src/features/logs/LogsPage.tsx`: page size from URL `ps` (allowed values = the existing page-size options; anything else → `DEFAULT_PAGE_SIZE`; default size is not written to the URL). Changing size writes `ps` (or deletes it for the default) with `setSearch`, keeps other params.
- Replace the `totalGuess` heuristic with a query: `useQuery(["logs-count", params.toString()], apiGet("/api/logs/count", params))` (same `params` as the page query, without limit/cursor). `total` = `data.total` when a number, else undefined (summary and range line hide the total, as today). Keep `useLogCounts` for the tab badges.
- Modify: `web/src/api/types.ts` (`StorageInfo.archive_failures_24h: number`, `LogCount = { total: number | null }`).
- Modify: `web/src/features/settings/StorageTab.tsx`: when `archive_failures_24h > 0`, a warning banner (existing alert/banner component style in the app) at the top of the tab: EN "Archiving failed {n} times in the last 24 hours. Old partitions are kept until archiving succeeds; check the collector log." TR "Son 24 saatte arşivleme {n} kez başarısız oldu. Arşivleme başarılı olana kadar eski bölümler silinmez; collector günlüğünü kontrol edin."
- i18n keys in `en.ts` and `tr.ts`.
- Tests: logs page reads `ps=100` and sends `limit=100`; `ps=7` → default; filtered view shows "of N" from `/api/logs/count`; `total:null` hides it; Storage tab shows/hides the banner.
