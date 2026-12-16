# Responsive scaling and storage/compression/archiving — Design

Status: the user's request on 2026-12-16 was two jobs. Do both without stopping, then push to GitHub at the end.
1. "The UI doesn't work correctly everywhere. Make it scale properly at every size, research the best method."
2. "Disk storage, compression, live and old logs. Bring this to the best state with the least space. Check that it works. State how much data is kept on average, without breaking the design. Let me restore the stored data somewhere."

Every choice below is the controller's call.

## Job 1 — Responsive scaling

Research findings (Chrome responsive-design guidance, web.dev fluid type, Tailwind v4 container queries):
- **Component-driven layout with container queries.** Cards, widgets and tables adapt to their own width, not the viewport. In Tailwind v4 this means `@container` on the wrapper and `@sm:` / `@md:` / `@lg:` variants inside.
- **Fluid type.** Use `clamp()` mixing `rem` with `vw` or `cqi`, so 200 % zoom still works. Pure `vw` breaks zoom. For a data-dense UI, keep body text fixed (14 px) and make only headings and KPI numbers fluid.
- **Intrinsic grids.** Use `repeat(auto-fit, minmax(min(100%, X), 1fr))`. Use `minmax(0, 1fr)` and `min-w-0` on flex/grid children so long content can't force overflow.
- **Tables.** Never scroll the page horizontally. A table scrolls inside its own card (`overflow-x-auto`), with a sticky first column on narrow screens. Low-priority columns hide through container queries.

Target widths and expected behaviour:

| Width | Expected behaviour |
|---|---|
| 320 / 375 px | Read plus the main action. Sidebar is a drawer. The topbar collapses its secondary controls (range, device, IP, language, theme) into a "More" menu. StatCards go 2 per row. |
| 768 px | |
| 1024 px | |
| 1280 px | Full layout. |
| 1440 px | |
| 1920 px | |
| 2560 px | Content stays readable (max content width 1920 px, centred), and charts don't stretch absurdly. |
| Zoom 200 % on 1280 px | Behaves like 640 px. |

Deliverables:
1. **Layout tokens:** a `--content-max` token and fluid `--fs-h1` / `--fs-kpi` tokens.
2. **Container-query wrappers:** add them to Card / Panel / DataTableCard / StatTabs / Toolbar.
3. **Topbar overflow:** a "More" menu below `lg`.
4. **Audit of fixed widths:** go through fixed `w-[..px]`, `min-w-[..]`, `whitespace-nowrap` and the like, and fix any that cause overflow.
5. **Overflow guard test:** a vitest test renders every page with mocked data in a 375 px container and asserts that no element in `main` has a computed `width` larger than the container. jsdom has no layout, so the test checks the classes instead: no fixed widths over 320 px without a responsive variant, and every table wrapper has `overflow-x-auto`.
6. **Visual check:** controller.

## Job 2 — Storage, compression, archive, restore

### Measured live state (2026-12-16)
- `kyr.logs`: 210k rows, 7.1 MiB on disk, compression 21× (about 35 B per log).
  - `raw` is 62 % of that (ZSTD(3), 25×).
- **ClickHouse's own system logs use about 1.15 GiB, which is 99 % of the data dir.** The tables are part_log, query_log, processors_profile_log, metric_log, asynchronous_metric_log and query_views_log. They have no TTL.
- `geo_*_stage` tables keep a full copy of the geo data (21 MiB) after import.
- Codec benchmark on a copy of the live data:
  - `raw` ZSTD(3) → ZSTD(9): −20 %; → ZSTD(19): −29 %.
  - `ts` DoubleDelta → Delta + ZSTD: −15 %; with ZSTD(9): −22 %.
  - `sessionid` → Delta: −23 %.
  - Ports: T64 is worse, so keep ZSTD.
- Retention: raw_days = 0 (unlimited), disk cap 52 GB, rollups minute 90 d and hour 730 d.

### Design
1. **System log hygiene.** Use `deploy/clickhouse/config.d/system_logs.xml`:
   - TTL of 3 days on query_log, part_log, metric_log, asynchronous_metric_log, trace_log, text_log and asynchronous_insert_log;
   - disable processors_profile_log, query_views_log, opentelemetry_span_log and session_log.
   - On upgrade, run `ALTER TABLE system.<t> MODIFY TTL` or `TRUNCATE` for the existing big tables. The controller does this once live; docs record it.
   - Expected saving: about 1.1 GiB now, and unbounded growth stopped.
2. **Codecs.** Migration 0015, `ALTER TABLE logs MODIFY COLUMN ... CODEC`:
   - `ts` and `received_at`: `Delta, ZSTD(3)`.
   - `sessionid`: `Delta, ZSTD(3)`.
   - `raw`, `msg`, `extra`, `url`: `ZSTD(6)`.
   - It applies to new parts. Existing parts are converted when they merge.
3. **Hot/cold tiering by TTL RECOMPRESS.** `TTL toDateTime(ts) + INTERVAL 2 DAY RECOMPRESS CODEC(ZSTD(19))`. Parts older than 2 days are recompressed in the background, so ingest stays fast and cold data shrinks by a further ~25–30 %.
   - The implementer MUST verify on ClickHouse 26.3, in an integration test, that RECOMPRESS works together with per-column codecs. If it doesn't, apply cold recompression by `ALTER TABLE logs MODIFY COLUMN raw CODEC(ZSTD(19))` once all parts are older; in that case, document the decision.
   - **Decision (verified 2026-12-16):** RECOMPRESS works on ClickHouse 26.3 together with per-column codecs (integration test `TestLogs_ColdRecompress`: a 3-day-old partition shows `ZSTD(19)` after `OPTIMIZE FINAL`). The fallback is not needed. The table TTL is RECOMPRESS only (no DELETE clause, which would delete without archiving); `retention.raw_days` is enforced by the janitor, which archives before dropping.
   - The existing `compression.level` setting keeps controlling the hot codec level.
4. **Geo stage cleanup.** `TRUNCATE` the stage tables after a successful import, and once at startup.
5. **Archive before delete.** New setting `retention.archive` (bool, default **true**).
   - Before the janitor drops a `logs` partition for either reason (raw_days or the disk cap), it runs `BACKUP TABLE kyr.logs PARTITIONS '<id>' TO Disk('backups','archive/logs-<id>.zip')`. It drops the partition only after the backup succeeds.
   - If the backup fails, it does not drop under raw_days (ERROR log, counted in `archive_failures`). A backup whose file already exists but has no `archives` row is never trusted (it may be truncated): it is an error until the file is removed.
   - Disk-cap pressure does not archive: archiving moves bytes on the same volume and frees nothing.
   - Archives are native ClickHouse backups. They keep the already compressed parts, so there is no re-encoding cost.
   - New setting `retention.archive_days` (0 = keep forever, default 0). Archives older than that are deleted, oldest first. Archives live on the same volume as the data, so the cap counts DB bytes + spool + non-deleted archive bytes. When over the cap the janitor first marks the oldest deletable archive deleted (restored/pinned archives and archives whose partition is still active in `logs` are skipped; its bytes count as freed immediately; the host agent removes the file). Only when no archive can be deleted does it drop the oldest live partition WITHOUT archiving (ERROR log). The janitor re-requests the `archive-prune` job every pass while any deleted-but-not-purged row exists (`archives.deleted=1`; the prune job sets `deleted=2` when the file is gone).
6. **Restore.**
   - `POST /api/archives/{id}/restore` (admin) runs `RESTORE TABLE kyr.logs PARTITIONS '<id>' FROM Disk('backups','archive/logs-<id>.zip') SETTINGS allow_non_empty_tables=1`.
   - Materialized views do not fire on RESTORE, so there is no rollup double-count.
   - The partition is recorded in a new table `restored_partitions(partition, restored_at, keep_until, deleted)` (migration 0016). The janitor skips pinned partitions until `keep_until`; the default is 7 days, and the user can choose 1–30.
   - `POST /api/archives/{id}/release` drops the partition immediately (only if its archive exists and the day is older than today), then removes the pin. An expired pin never causes a drop without an archive: the janitor re-archives first (idempotent) and clears the pin after the drop.
   - Restores are serialized per id in the API process (409 "restore in progress") and run detached from the request context, so a client/proxy disconnect does not leave a half-restored, unpinned day. RESTORE uses `allow_different_table_def=1` so archives stay restorable after codec/schema changes.
   - Restoring an archive that is already active returns 409.
   - `GET /api/archives` (admin) lists `{id, day, bytes, created_at, restored, keep_until}`.
   - `DELETE /api/archives/{id}` (admin) deletes the archive, with a confirm in the UI. It is refused (409) while the day is pinned or still active in `logs`.
7. **Capacity and average.** `GET /api/storage` (any role) returns:
   - per-group bytes on disk: raw logs, rollups, geo, archive, system logs;
   - compression ratio, bytes per log, and average logs/day and bytes/day over the last 7 days;
   - disk free and the cap;
   - **estimates:** days of raw logs that fit within the cap/free space at the current rate; archive bytes per day; and "with N GB you keep ≈ X days / Y million logs".
   - Settings > General keeps its disk card. Add a **"Depolama"** card group in the existing card style, with:
     - a CategoryBar for the breakdown;
     - StatCards for ratio, bytes/log, logs/day and estimated days;
     - one sentence, e.g. "Ortalama günde 35 bin log, 1,2 MB yer kaplıyor; mevcut sınırla ≈ 120 gün ham log saklanır";
     - an **Arşiv** table card listing archives, with Geri yükle / Arşive gönder / Sil actions and a confirm dialog, using optimistic UI and toasts.
   - Sidebar: Yönetim › Ayarlar › Depolama sub-item (`?tab=storage`).
8. **Verification.** The integration tests cover:
   - archive then drop then restore, with the row count equal before and after;
   - the janitor skipping pinned partitions;
   - the codec migration applied;
   - RECOMPRESS.

   The controller re-measures live before and after.

## Non-goals
- S3/object-storage tiering.
- Parquet export. A native backup is exact and cheaper; Parquet can come later.
- Changing the ORDER BY or the partitioning.
