# Responsive scaling + storage/archive implementation plan

> **For agentic workers:** REQUIRED SUB-SKILL: superpowers:subagent-driven-development. Steps use `- [ ]`.

**Goal:** Make the UI scale cleanly at every size from 320 to 2560 px and at 200 % zoom. Shrink storage, archive logs before they are deleted, make archives restorable, and show capacity estimates in the UI.

**Architecture:** On the backend, ClickHouse config, migrations and the janitor gain an archive-before-drop step plus pinned restores, and a new storage stats endpoint is added. On the frontend, a Settings › Depolama tab is added, and a responsive pass uses container queries, fluid tokens and a topbar overflow menu.

**Tech stack:** Go 1.27, ClickHouse 26.3 (BACKUP/RESTORE to `Disk('backups', …)`), React 19 + Tailwind v4, vitest.

**Spec:** `docs/superpowers/specs/2026-12-16-olcek-saklama-design.md`

## Global constraints
- Server-side strings (logs, errors) are in English. The UI is TR + EN through i18n keys, and both locales are always updated together.
- No log loss:
  - A partition dropped because of `raw_days` must be archived successfully first.
  - A drop forced by the disk cap may proceed after a failed archive, but it logs at ERROR level and increments `archive_failures`.
  - Today's partition is never archived or dropped.
- Archive path: `Disk('backups','archive/logs-<YYYYMMDD>.zip')`. The archive id is `YYYYMMDD`, validated with `^\d{8}$` before any SQL is built.
- New settings:
  - `retention.archive` (bool, default `true`, module `retention`)
  - `retention.archive_days` (int, default `0` = forever, 0–3650)
  - Labels and help text in TR and EN, following the existing defs pattern.
- Restore keeps the partition for `keep_days` (1–30, default 7). Pins are stored in `restored_partitions`, and the janitor never drops a pinned partition before `keep_until`.
- Every container has loading, empty (with an action), error (with Retry) and ready states. Confirm dialogs name the object. Buttons are verb + noun. Toasts are used.
- Commands: `make test`, `make test-integration` (afterwards run `docker compose -f docker-compose.test.yml down -v`), `make web-test`, `make web-npm ARGS="run build"`.
- Subagents never touch the live stack: no sudo, no `docker compose` without `-f docker-compose.test.yml`, and no git checkout/reset/stash.
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`

## Review focus
1. A partition that is restored and then pinned is not re-archived over its own archive, and it is not dropped early by the cap pass.
2. A restore when the partition still exists returns 409, so rows are not duplicated.
3. A failed archive under `raw_days` blocks the drop and the error surfaces; the janitor keeps running.
4. Estimates with less than one day of data, or zero logs, show "not enough data" rather than NaN or Infinity.
5. At 375 px, no page scrolls horizontally; wide tables scroll inside their card.

---

### Task 1: Storage hygiene — system logs, codecs, cold recompression, geo stage

**Files:**
- `deploy/clickhouse/config.d/system_logs.xml` (new)
- `backend/migrations/0015_logs_codecs.sql` (new)
- the geo import code that fills `geo_*_stage` (find it with `grep -rn geo_country_stage backend`)
- integration tests next to existing store/migration tests
- `docs/backup.md` or the README storage section

- [ ] **system_logs.xml.** Use the standard `<clickhouse>` override:
  - Give `query_log`, `part_log`, `metric_log`, `asynchronous_metric_log`, `trace_log`, `text_log`, `asynchronous_insert_log` and `error_log` the setting `<ttl>event_date + INTERVAL 3 DAY DELETE</ttl>`.
  - Disable `processors_profile_log`, `query_views_log`, `opentelemetry_span_log`, `session_log` and `query_thread_log` with `remove="1"`.
  - Check that the test ClickHouse (`docker-compose.test.yml`) mounts the same config.d. If it does not, mount it there as well, so the integration test proves the config parses.
- [ ] **Migration 0015.** One `ALTER TABLE logs MODIFY COLUMN` per column. Follow how earlier migrations hold multiple statements.

  | Columns | Codec |
  |---|---|
  | `ts`, `received_at` | `CODEC(Delta, ZSTD(3))` |
  | `sessionid` | `CODEC(Delta, ZSTD(3))` |
  | `raw`, `msg`, `url`, `extra` | `CODEC(ZSTD(6))` |

  Then `ALTER TABLE logs MODIFY TTL toDateTime(ts) + INTERVAL 2 DAY RECOMPRESS CODEC(ZSTD(19))`.
  - The migration must be idempotent if it is re-run.
  - **Integration test:**
    1. Insert rows with `ts` 3 days old.
    2. Run `OPTIMIZE TABLE logs FINAL`.
    3. Assert that `system.parts` for that partition shows `default_compression_codec` containing `ZSTD(19)`, or the equivalent recompression evidence.
    4. If RECOMPRESS turns out not to work on 26.3, drop it. Record the reason in the report and in the spec's decision line.
  - **Conflict check:** `settings/apply.go` `applyCodec` rewrites codecs when `compression.level` changes. Read it and make sure it neither reverts the Delta codecs on ts/sessionid nor removes the table TTL.
    - The level applies to the ZSTD part only. Keep `Delta` as the prefix where 0015 sets it.
    - Text columns (`raw`/`msg`/`url`/`extra`) take `max(level, 6)`.
    - Add a unit test for this.
  - **`applyTTL`:** if the retention settings re-issue `MODIFY TTL` on `logs`, the RECOMPRESS clause must be preserved. Check the code and test it.
- [ ] **Geo stage cleanup.** `TRUNCATE TABLE` both stage tables after a successful swap or import, and once at api startup. Ignore "table missing". Add a test.
- [ ] **Docs.** One-off cleanup of existing system tables, for README upgrade notes:

  ```sql
  TRUNCATE TABLE system.processors_profile_log; TRUNCATE TABLE system.query_views_log;
  ```

  Also list the `ALTER TABLE system.X MODIFY TTL …` lines for the others.
- [ ] **Run and commit.** Run `make test` and `make test-integration`, then commit.

### Task 2: Archive before drop, pinned restore, archives API

**Files:**
- `backend/internal/retention/janitor.go` (+ tests)
- `backend/internal/retention/archive.go` (new)
- `backend/migrations/0016_restored_partitions.sql`
- `backend/internal/settings/defs.go`
- `backend/internal/api` (new handlers + routes + tests)
- README API table

**Interfaces it produces:**
- `retention.Archiver` interface:
  - `Archive(ctx, id string) error`
  - `Restore(ctx, id string) error`
  - `List(ctx) ([]ArchiveInfo, error)`
  - `Delete(ctx, id string) error`
- `ArchiveInfo{ID string; Day string /*YYYY-MM-DD*/; Bytes int64; CreatedAt time.Time; Restored bool; KeepUntil *time.Time}`
- HTTP routes (all admin; JSON envelope `{"data": …}` like existing handlers):

  | Route | Returns |
  |---|---|
  | `GET /api/archives` | 200 `{"data":[ArchiveInfo…]}`, newest first. JSON keys: `id`, `day`, `bytes`, `created_at`, `restored`, `keep_until` |
  | `POST /api/archives/{id}/restore`, body `{"keep_days":7}` | 202. 409 if the partition is active. 404 if there is no archive. 400 on a bad id or a `keep_days` outside 1–30 |
  | `POST /api/archives/{id}/release` | 204 |
  | `DELETE /api/archives/{id}` | 204. 409 if it is currently restored and pinned |

- [ ] **Migration 0016.** Create `restored_partitions (partition String, restored_at DateTime, keep_until DateTime, deleted UInt8) ENGINE = ReplacingMergeTree(restored_at) ORDER BY partition`. Read it with `FINAL`, and treat a row as active when `deleted = 0`.
- [ ] **CH archiver.**
  - **Archive:**
    - Run `BACKUP TABLE <db>.logs PARTITIONS '<id>' TO Disk('backups','archive/logs-<id>.zip')`.
    - If the file already exists, treat it as success and skip, so a restored partition is never re-archived.
    - Detect existence with `List()`, or by catching the "already exists" error. To find the files, use `system.backups` filtered by `name LIKE '%archive/logs-%'` and `status = 'BACKUP_CREATED'`, or `Disk` file listing through the existing `make backups` approach, whichever the existing BackupsTab handler uses. **Read `BackupsTab` and its API handler first and reuse that file-listing method.**
  - **Restore:** `RESTORE TABLE <db>.logs PARTITIONS '<id>' FROM Disk('backups','archive/logs-<id>.zip') SETTINGS allow_non_empty_tables=1`, then insert the pin row.
  - **Release:** insert a row with `deleted = 1`.
  - **Delete:** remove the zip through the same mechanism the existing backup deletion uses (if any). If no mechanism exists, `DELETE` returns 501, and this is noted in the report.
- [ ] **Janitor.** Add the fields `Archiver Archiver`, `ArchiveOn func(ctx) (bool, error)`, `ArchiveDays func(ctx) (int64, error)` and `Pinned func(ctx) (map[string]time.Time, error)`.
  - **Before every drop:**
    - If the partition is pinned and `now < keep_until`, skip it.
    - If the pin has expired, drop it **without** archiving, because the archive already exists.
    - Otherwise, if archiving is on, call `Archive`.
      - `retentionPass`: an archive error → stop the pass and return the error, with no drop.
      - `capPass`: an archive error → log at ERROR, increment `archiveFailures`, and drop anyway.
  - **Archive pruning** (runs after the passes): when `ArchiveDays > 0`, delete archives whose day is older than now − N days.
  - **Unit tests** with fakes cover all branches: pinned skip, expired pin, archive fail under raw, archive fail under cap, and archive off.
  - **Integration test:**
    1. Insert rows on 3 old days.
    2. Set `raw_days` so that 2 of them expire.
    3. RunOnce → archives exist and the partitions are gone.
    4. Restore one → the row count equals the original.
    5. RunOnce again → the restored partition survives (pinned).
    6. Release, then RunOnce → it is gone again, and the archive file still exists.
- [ ] **Wiring.** Wire the new fields in the api/janitor setup where `NewJanitor` is constructed. Expose `ArchiveFailures()` next to `Drops()` if a metrics endpoint shows drops.
- [ ] **Tests.** Handler tests cover status codes and id validation (`../etc`, `2026121` → 400).
- [ ] **Run and commit.** Run `make test` and `make test-integration`, then commit.

### Task 3: Storage stats API

**Files:**
- `backend/internal/api` (handler + test)
- a small query helper, in the store package or alongside it

**Interface it produces:** `GET /api/storage` (any authed role) returns 200:

```json
{"data":{
 "groups":[{"key":"logs","bytes":N},{"key":"rollups","bytes":N},{"key":"geo","bytes":N},{"key":"archive","bytes":N},{"key":"system","bytes":N},{"key":"other","bytes":N}],
 "logs":{"rows":N,"compressed":N,"uncompressed":N,"ratio":F,"bytes_per_log":F,"oldest":"RFC3339|null","newest":"RFC3339|null"},
 "rate":{"days":F,"logs_per_day":F,"bytes_per_day":F},
 "disk":{"free":N,"total":N,"cap":N},
 "estimate":{"raw_days_fit":F|null,"logs_fit":F|null,"archive_bytes_per_day":F|null}
}}
```

Field rules:
- **Groups:**
  - `logs` is `kyr.logs`.
  - `rollups` is every `kyr` table whose name ends in `_1m`, `_1h` or `_1d`.
  - `geo` is `geo_%`.
  - `archive` is the total bytes of the archive files.
  - `system` is the `system` database.
  - `other` is the rest of `kyr`.
- **Rate:**
  - Uses the last 7 full days, or fewer if there is less data. `days` is the actual span covered.
  - If the span is under 1 day, rate fields are 0 and `estimate` fields are null.
- **`raw_days_fit`:** `(min(cap, used + free) − non-log bytes) / bytes_per_day`. Use the cap and disk-free values from the existing DiskStatus source: find it and reuse it.
- **`archive_bytes_per_day`:** observed archive bytes per day archived. Null if there are no archives.

- [ ] **Test.** Handler test with a fake source: verify the null estimates on empty data, and the ratio math.
- [ ] **Integration test.** The query against real ClickHouse returns non-negative values.
- [ ] **Docs, run, commit.** Add the README API row. Run `make test` and `make test-integration`, then commit.

### Task 4: Settings › Depolama tab (UI)

**Files:**
- `web/src/features/settings/StorageTab.tsx` (+ `.test.tsx`)
- `SettingsPage.tsx` (tab registration; `?tab=storage`)
- sidebar sub-item if the sidebar lists settings tabs
- `web/src/lib/api` client functions
- i18n `tr.ts` / `en.ts`

**Interfaces it consumes:** Task 2 routes and the Task 3 `/api/storage` shape.

- [ ] **Layout.** Use the existing card components (PageHeader is already on the page; use StatCard/StatTabs, `ui/viz/CategoryBar`, DataTableCard, TableFooter, Dialog, sonner toasts). Read `BackupsTab.tsx` and `DiskStatus.tsx` first and match them. From top to bottom:
  1. **Summary sentence (i18n with params).** TR: "Ortalama günde {logs} log geliyor ve {bytes} yer kaplıyor; mevcut sınırla yaklaşık {days} gün ham log saklanabilir." EN equivalent. If the estimate is null, use "Tahmin için en az bir günlük veri gerekiyor." Numbers use the app's existing formatters (`bin`/`MB`).
  2. **StatCards:**
     - Sıkıştırma oranı, e.g. "21×"
     - Log başına
     - Günlük log
     - Tahmini saklama, e.g. "≈ 120 gün"
  3. **"Disk kullanımı" card.** A CategoryBar plus a legend over the groups.
     - Labels: Ham loglar / Özetler / Coğrafi veri / Arşiv / Sistem / Diğer
     - Severity-neutral colours from the chart palette in use.
  4. **"Arşiv" DataTableCard.**
     - Columns: Gün, Boyut, Oluşturulma, Durum (badge: "Arşivde" / "Geri yüklendi · {date}'e kadar").
     - Row actions:
       - **"Geri yükle":** a dialog that names the day, with a number input for days 1–30 (default 7). On submit, show a toast with the result and refetch.
       - **"Arşive geri gönder":** for restored rows; calls release.
       - **"Sil":** a confirm dialog naming the day that states it cannot be undone.
     - 409 → an inline toast: "Bu gün zaten veritabanında" / "This day is already in the database".
     - Empty state: "Henüz arşiv yok. Saklama süresi dolan günler silinmeden önce buraya arşivlenir." plus a link button "Saklama ayarlarına git" that opens the general tab.
- [ ] **Roles.** Admin only for the archive card. The stats are visible to all roles.
- [ ] **Tests.** Loading/empty/error/ready for both cards; the restore dialog validates keep_days 1–30; the 409 toast; the delete confirm names the day; the null-estimate sentence; EN rendering.
- [ ] **Run and commit.** Run `make web-test` and `make web-npm ARGS="run build"`, then commit.

### Task 5: Responsive pass

**Files:**
- `web/src/styles/tailwind.css` (tokens)
- layout/topbar components in `web/src/components/`
- `ui/` card primitives (page-header, stat-card, data-table-card, toolbar, card)
- every page under `web/src/features/*` whose markup needs fixing
- new `web/src/responsive.test.tsx`

- [ ] **Tokens.**
  - `--content-max: 1920px`; the main content wrapper gets `mx-auto w-full max-w-[var(--content-max)]`.
  - `--fs-h1: clamp(1.25rem, 1rem + 0.8vw, 1.75rem)`
  - `--fs-kpi: clamp(1.25rem, 0.9rem + 1.2cqi, 2rem)`, used by StatCard values with `@container` on the card.
  - Body text stays at 14 px.
- [ ] **Container queries.** Card, StatCard, DataTableCard, Toolbar and the Dashboard/Özel panel widget wrappers get the `@container` class. Inside them, use `@sm:`/`@md:`/`@lg:` variants instead of viewport `sm:`/`md:` where the layout depends on the card width (stat grids, toolbar wrapping, chart legends).
  - StatTabs/StatCard grid: `grid-cols-[repeat(auto-fit,minmax(min(100%,150px),1fr))]`.
  - Toolbars use `flex-wrap`.
- [ ] **Topbar.** Below `lg` (1024 px), the date range, device, IP search, language and theme controls move into a "Daha fazla" / "More" dropdown (icon button, `aria-label`).
  - Below `md`, the search button shows only its icon.
  - Nothing in the topbar wraps onto two lines at 375 px.
- [ ] **Tables.** Every table wrapper has `overflow-x-auto`.
  - The first column is `sticky left-0 bg-surface` on wide tables: Logs, Devices, Users and Archive.
  - Low-priority columns get `hidden @lg:table-cell`, chosen per table: Logs keeps time/device/action/src/dst/msg; Devices keeps name/status/last seen.
- [ ] **Fixed-width audit.** Run `grep -rnE 'w-\[[0-9]{3,}px\]|min-w-\[[0-9]{3,}px\]|w-(72|80|96)\b' web/src`. Each hit gets `max-w-full` or a responsive variant, or a justification in the report.
  - The Sheet/drawer is full width below `sm`.
  - Dialogs: `w-[min(100vw-2rem,…)]`.
  - Charts are wrapped in Recharts `ResponsiveContainer` with `min-w-0` parents. Flex/grid children that hold charts or tables get `min-w-0`.
- [ ] **Login page.** The card is centred and fluid at 320 px.
- [ ] **Test.** `responsive.test.tsx` statically scans the source of `web/src/**/*.tsx`, excluding tests, and asserts three things:
  1. No `w-[Npx]` or `min-w-[Npx]` with N > 320 appears without a breakpoint or container prefix on the same element.
  2. Every `<table` occurs inside a file that also has `overflow-x-auto`.
  3. No raw `w-4`, `w-6` or `w-12` is built from a template literal.

  Use simple regexes over the file text, and keep an allow-list with comments for justified exceptions.
- [ ] **Run and commit.** Run `make web-test` and `make web-npm ARGS="run build"`, then commit.

### Task 6 (controller): Live apply and verification
1. Deploy (collector → conntrack → api → web).
2. Apply the one-off system-log cleanup.
3. Re-measure the sizes.
4. Archive/restore smoke test on a real old partition with `retention.archive` on. Do not lower `raw_days` on the live system; use a manual `BACKUP`/`RESTORE` of one day through the API on a pinned copy instead.
5. Check in the browser at 375, 1024, 1440 and 2560 px.
6. Push.
