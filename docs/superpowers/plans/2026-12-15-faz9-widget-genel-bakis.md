# Faz 9: Widget-based Overview — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Turn the fixed Genel Bakış page into a widget board. Each user's layout is stored on the server and survives across browsers.

**Architecture:**
- **Data:** a ClickHouse `user_prefs` table (ReplacingMergeTree) and a `store.PrefStore`.
- **Validation:** a `prefs` package validates the overview layout JSON.
- **API:** `GET/PUT/DELETE /api/me/prefs/overview`.
- **Web:** a pure layout model (`layout.ts`), a widget registry, and an OverviewPage with a 12-column CSS grid and an edit mode. Edit mode supports ↑/↓, native HTML5 drag and drop, width, settings, add, remove, reset, save and cancel.

**Tech Stack:** Go 1.27, ClickHouse 26.3, React 19 + TS + Vite + vitest, @tanstack/react-query. No new dependencies.

**Spec:** `docs/superpowers/specs/2026-12-15-faz9-widget-genel-bakis-design.md`

## Global Constraints

- No new npm or Go dependency.
- All UI copy and API error messages are in Turkish.
- Widget types are exactly `kpis events top actions threats logtabs devices system recent`. Widths are exactly `4, 6, 12`.
- Allowed `opts` per type:
  - `top`:
    - `dim ∈ {srcip,dstip,app,appcat,srccountry,dstcountry,action,type,subtype,devid,vd}`
    - `metric ∈ {logs,sessions,bytes}`
    - `limit ∈ {5,10,20}`
  - `threats`:
    - `dim ∈ {signature,srcip,dstip,severity,subtype}`
    - `limit ∈ {5,10,20}`
  - `recent`: `limit ∈ {10,20}`
  - Every other type: no opts. An empty `{}` or a missing `opts` is fine.
- Layout JSON rules:
  - `{"v":1,"widgets":[{"id","type","w","title"?,"opts"?}]}`
  - body ≤ 16 KiB (16384 bytes); ≤ 30 widgets
  - `id` matches `^[A-Za-z0-9_-]{1,32}$` and is unique; `title` ≤ 60 runes
- Prefs are per session user only. A request cannot name another user.
- A user that has never saved sees the default layout, identical to today:
  - `kpis(12)`
  - `events(12)`
  - `top srcip/bytes/10 (6) "Kaynak IP (trafik)"`
  - `top dstip/bytes/10 (6) "Hedef IP (trafik)"`
  - `top app/logs/10 (6) "Uygulama"`
  - `top dstcountry/logs/10 (6) "Hedef ülke"`
  - `actions(6)`
- Broken or unknown layout data never breaks the page. Unknown widgets are skipped; invalid opts fall back to the type's defaults; an unreadable layout falls back to the default.
- Commands:
  - `export PATH=$PATH:/usr/local/go/bin`
  - `make test`
  - `make test-integration`, then `docker compose -f docker-compose.test.yml down -v` (only one integration run at a time)
  - `make web-test`
  - `make web-build`
- Never touch the live stack. Use docker only with `-f docker-compose.test.yml`. No sudo and no /etc. Task 7 is controller only.
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. **Layout saved by an older or newer build.** Unknown type, extra keys, `w: 5`, missing opts. The page renders the valid widgets, applies defaults where needed and does not crash. Tests: Task 3 `sanitizeLayout drops unknown and repairs opts`, Task 5 `renders saved layout with unknown widget`.
2. **Another user's layout.** A viewer saves a layout and the admin's page is unchanged. A user is deleted and recreated with the same name, and the new user gets the default layout. Tests: Task 1 `TestPrefStore_PerUserAndDelete`, Task 2 `TestPrefsAPI_PerUser`.
3. **Cancel after edits.** After moving, removing or resizing, Vazgeç restores the exact pre-edit layout and sends no request. Test: Task 5 `cancel restores and does not save`.
4. **Save fails** (500, 400, network). Edit mode stays open with the edits intact and an error is shown. Test: Task 5 `save error keeps editing`.
5. **One widget's endpoint fails.** For example `/api/system` returns 500: only that widget shows an error and the others render. Test: Task 4 `widget error is isolated`.

---

## File Structure

**Backend (new)**
- `backend/migrations/0014_user_prefs.sql`
- `backend/internal/store/prefs.go` and `prefs_integration_test.go`
- `backend/internal/prefs/overview.go` and `overview_test.go`: layout validation
- `backend/internal/api/prefs.go` and `prefs_test.go`

**Backend (modified)**
- `backend/internal/api/router.go`: Options.Prefs and routes
- `backend/internal/api/users.go`: delete the user's prefs on user delete
- `backend/cmd/api/main.go`: wiring
- `backend/internal/store/system_test.go`: migration count goes to 14

**Web (new)**, all under `web/src/features/overview/`:
- `layout.ts` and `layout.test.ts`
- `useOverviewLayout.ts`
- `widgets/registry.tsx`
- `widgets/{ThreatsWidget,LogTabsWidget,DevicesWidget,SystemWidget,RecentWidget}.tsx`
- `widgets/widgets.test.tsx`
- `EditBar.tsx`, `WidgetFrame.tsx`, `WidgetSettings.tsx`, `AddWidget.tsx`

**Web (modified)**
- `OverviewPage.tsx`
- `TopList.tsx`: gains `limit` and the `sessions` metric
- `overview.test.tsx`
- `web/src/styles/app.css`

---

### Task 1: user_prefs table and PrefStore

**Files:**
- Create: `backend/migrations/0014_user_prefs.sql`, `backend/internal/store/prefs.go`, `backend/internal/store/prefs_integration_test.go`
- Modify: `backend/internal/store/system_test.go` (13 → 14 migrations, list adds `0014_user_prefs.sql`)

**Interfaces:**
- Produces the table, exactly as in the spec:
  ```sql
  user_prefs(username String, key LowCardinality(String), value String, deleted UInt8, updated_at DateTime64(3,'UTC'))
  ENGINE ReplacingMergeTree(updated_at) ORDER BY (username, key)
  ```
- `type PrefStore struct`; `func NewPrefStore(conn driver.Conn) *PrefStore`
- `func (s *PrefStore) Get(ctx context.Context, username, key string) (value string, found bool, err error)`: FINAL read with `deleted = 0`.
- `func (s *PrefStore) Put(ctx context.Context, username, key, value string) error`
- `func (s *PrefStore) Delete(ctx context.Context, username, key string) error`: writes a tombstone `deleted = 1`.
- `func (s *PrefStore) DeleteUser(ctx context.Context, username string) error`: tombstones every live key of that user.
- `updated_at` is `time.Now()` at write. Writes are serialised with a mutex so two writes in the same ms don't tie. If the previous `updated_at` ≥ now, use previous + 1 ms; the users store has the same concern, so check how it handles it and mirror that.

- [ ] **Step 1: Failing integration tests.** Write `TestPrefStore_PerUserAndDelete` with these steps:
  1. Put `a/overview="A1"` and `b/overview="B1"`.
  2. Get a → `"A1", true`.
  3. Put a again with `"A2"`; Get → `"A2"`.
  4. Delete a; Get a → `"", false`; Get b → `"B1", true`.
  5. Put a with `"A3"`, then DeleteUser a; Get → `false`.
  6. Put a with `"A4"` (recreate); Get → `"A4", true`.

  Also write `TestPrefStore_Missing`: Get on an unknown user returns `"", false, nil`.
- [ ] **Step 2:** Run `make test-integration` and confirm the new tests FAIL to compile or run.
- [ ] **Step 3:** Implement the migration and the store, then update system_test.go.
- [ ] **Step 4:** Run `make test` and `make test-integration` and confirm both PASS. Then run `docker compose -f docker-compose.test.yml down -v`.
- [ ] **Step 5:** Commit `feat(store): kullanıcı tercihleri tablosu (user_prefs)`.

### Task 2: layout validation and the /api/me/prefs/overview endpoints

**Files:**
- Create: `backend/internal/prefs/overview.go`, `backend/internal/prefs/overview_test.go`, `backend/internal/api/prefs.go`, `backend/internal/api/prefs_test.go`
- Modify: `backend/internal/api/router.go`, `backend/internal/api/users.go`, `backend/cmd/api/main.go`

**Interfaces:**
- Consumes PrefStore from Task 1.
- `package prefs`:
  - `const MaxBytes = 16384`
  - `const MaxWidgets = 30`
  - `func ValidateOverview(raw []byte) error`. It returns a `*ValidationError{Msg string}` whose Msg is Turkish. It rejects:
    - invalid JSON;
    - unknown top-level keys;
    - `v != 1`;
    - more than 30 widgets;
    - a bad or duplicate id;
    - an unknown type;
    - `w` not in {4, 6, 12};
    - a title longer than 60 runes;
    - opts keys or values not allowed for the type (Global Constraints).
  - Unknown keys inside a widget object are rejected too.
- api:
  - `type PrefsStore interface { Get(ctx, username, key string) (string, bool, error); Put(ctx, username, key, value string) error; Delete(ctx, username, key string) error; DeleteUser(ctx, username string) error }`
  - `Options.Prefs PrefsStore`
- Routes, all for authenticated users of any role:
  - `GET /api/me/prefs/overview` → `200 {"data": <stored JSON as raw message>}`, or `{"data": null}`.
  - `PUT /api/me/prefs/overview`:
    - body over 16384 bytes → `413` `"Düzen çok büyük"`;
    - invalid → `400` with the ValidationError Msg;
    - success → `204`.
  - `DELETE /api/me/prefs/overview` → `204`.
  - The username always comes from `auth.FromContext`.
  - If `Prefs` is nil → `503` `"Tercihler kullanılamıyor"`.
- `usersDelete`: after `Users.DeleteUser` succeeds, call `Prefs.DeleteUser(name)` when Prefs is not nil. On error, log a warning and do not fail the request, because the user is already deleted.
- main.go: `Prefs: store.NewPrefStore(wconn)`. The writer conn's 5 s and 64 MiB limits are fine for this.

- [ ] **Step 1: Failing unit tests.**
  - `TestValidateOverview` is a table test:
    - the default layout (the Global Constraints list written as JSON) is valid;
    - `{"v":2,...}` gives an error;
    - 31 widgets gives an error;
    - a duplicate id gives an error;
    - an id of `"a b"` gives an error;
    - `type:"x"` gives an error;
    - `w:5` gives an error;
    - a 61-rune title gives an error;
    - `top` with `dim:"raw"` gives an error;
    - `top` with `limit:7` gives an error;
    - `kpis` with `opts:{"dim":"srcip"}` gives an error;
    - `recent` with `limit:20` is valid;
    - `threats` with `dim:"signature"` is valid;
    - an extra widget key `"x":1` gives an error.
  - API tests in `prefs_test.go`, using the existing fake-store patterns from api_test.go:
    - `TestPrefsAPI_RoundTrip`: PUT valid → 204, GET returns the same JSON, DELETE → 204, GET → `null`.
    - `TestPrefsAPI_PerUser`: viewer and admin sessions keep separate data.
    - `TestPrefsAPI_Invalid`: 400 with a Turkish message.
    - `TestPrefsAPI_TooLarge`: 413.
    - `TestPrefsAPI_Unauthenticated`: 401.
    - `TestUsersDelete_DropsPrefs`: deleting a user calls `Prefs.DeleteUser` with that name.
- [ ] **Step 2:** Run `make test` and confirm the new tests FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make test` (and `make test-integration` if the store wiring is touched) and confirm they PASS.
- [ ] **Step 5:** Commit `feat(api): Genel Bakış düzeni için kullanıcı tercihi uçları`.

### Task 3: web layout model and hook

**Files:**
- Create: `web/src/features/overview/layout.ts`, `web/src/features/overview/layout.test.ts`, `web/src/features/overview/useOverviewLayout.ts`
- Modify: `web/src/api/types.ts` if shared types belong there

**Interfaces:**
- Types:
  - `type WidgetType = "kpis"|"events"|"top"|"actions"|"threats"|"logtabs"|"devices"|"system"|"recent"`
  - `type Width = 4|6|12`
  - `interface Widget { id: string; type: WidgetType; w: Width; title?: string; opts?: Record<string, string|number> }`
  - `interface Layout { v: 1; widgets: Widget[] }`
- `CATALOG: Record<WidgetType, { name: string; defaultW: Width; defaultOpts: Record<string,string|number>; optChoices: Record<string, readonly (string|number)[]> }>`
  - The names are Turkish, from the spec §4 "Ad" column: Özet kartları, Olay grafiği, En çok listesi, Aksiyon dağılımı, Tehditler, Log kategorileri, Cihazlar, Sistem durumu, Son loglar.
  - Default opts: top `{dim:"srcip",metric:"logs",limit:10}`; threats `{dim:"signature",limit:10}`; recent `{limit:10}`.
- `DEFAULT_LAYOUT: Layout`, exactly as in Global Constraints. Ids are `"d1".."d7"`.
- `sanitizeLayout(raw: unknown): Layout`:
  - It drops unknown types and widgets with a bad id.
  - It dedupes ids by keeping the first.
  - It coerces `w` to the type's defaultW when invalid.
  - It replaces each invalid opt value with the default, and drops unknown opt keys.
  - It returns `DEFAULT_LAYOUT` when raw is not `{v:1, widgets: []}`-shaped, or when no widget survives.
- Pure operations, each returning a new Layout:
  - `moveWidget(l, id, delta: -1|1)`
  - `moveWidgetTo(l, id, index)`
  - `resizeWidget(l, id, w)`
  - `removeWidget(l, id)`
  - `addWidget(l, type): Layout` appends with a new unique id, defaultW and defaultOpts.
  - `updateWidget(l, id, patch: {title?, opts?})`
- `useOverviewLayout(): { layout: Layout; saved: boolean; isLoading: boolean; save(l): Promise<void>; reset(): Promise<void> }`:
  - It uses react-query key `["prefs","overview"]` with `apiGet`, `apiPut` and `apiDelete` on `/api/me/prefs/overview`.
  - While loading or on error it returns `DEFAULT_LAYOUT`.
  - The data is passed through `sanitizeLayout`.
  - `save` and `reset` invalidate the query.

- [ ] **Step 1: Failing tests in `layout.test.ts`:**
  - `sanitizeLayout drops unknown and repairs opts`: input with an unknown type, `w:5`, `top` with `dim:"raw"`, and an extra opt key → the unknown widget is gone, `w` equals the default, `dim` equals `"srcip"`, and the extra key is gone.
  - `sanitizeLayout falls back to default` for `null`, `"x"`, `{v:2}`, and `{v:1,widgets:[]}`.
  - `move/resize/remove/add/update` behave as named and do not mutate the input.
  - `addWidget generates unique id` after removals.
  - `DEFAULT_LAYOUT matches today's page`: types and order are `kpis, events, top×4, actions`, and the titles and opts are as listed.
- [ ] **Step 2:** Run `make web-test` and confirm FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make web-test` and confirm PASS.
- [ ] **Step 5:** Commit `feat(web): Genel Bakış düzen modeli`.

### Task 4: widget components and registry

**Files:**
- Create: `web/src/features/overview/widgets/registry.tsx` and `widgets/{ThreatsWidget,LogTabsWidget,DevicesWidget,SystemWidget,RecentWidget}.tsx`, `widgets/widgets.test.tsx`
- Modify: `web/src/features/overview/TopList.tsx` (add props `limit` and the metric `"sessions"`; keep the current testIds)

**Interfaces:**
- Consumes Task 3's `Widget` and `CATALOG`.
- `renderWidget(w: Widget): ReactNode` in registry.tsx. It maps each type to its component and passes `title ?? CATALOG[type].name` and opts.
  - `kpis` → `KpiCards`
  - `events` → `EventsChart`
  - `top` → `TopList`
  - `actions` → `ActionBreakdown`
- Every widget uses `useOverviewQuery`, so it gets the shared range, devices and the 60 s tick, and renders inside `Box` so it has its own error and empty state.
- `ThreatsWidget({title, dim, limit})` reads `/api/threats/top`. IP keys are rendered with `IpLink`.
- `LogTabsWidget({title})`:
  - It reads `/api/logs/counts`.
  - It maps counts onto the Faz 8 tabs using the tab definitions in `web/src/features/logs/tabs.ts`. Reuse its matching; do not duplicate the conditions.
  - Each row is a link to `/logs?tab=<id>`. Check the query-param name LogsPage uses for tabs.
- `DevicesWidget({title})` reads `/api/devices`. It shows the total, active, silent and blocked counts using the same "sessiz" rule the Devices page uses (reuse its helper), then up to 5 devices by last_seen.
- `SystemWidget({title})` reads `/api/system`. It shows:
  - disk used and the cap, and `days_left`;
  - collector alive (Çalışıyor / Durdu);
  - `last_1h`, `filtered_1h` and `rejected_1h`;
  - `geoip_version`.
- `RecentWidget({title, limit})`:
  - It reads `/api/logs` with the page range and `limit`, and columns `ts,devid,type,srcip,dstip,action,msg`.
  - IPs are rendered with IpLink.
  - A row click navigates to `/logs?id=<id>`. Check how LogsPage opens a single log by URL, and use that param.

- [ ] **Step 1: Failing tests in `widgets.test.tsx`**, using a fetch mock:
  - each new widget renders its title and its key values from mocked data;
  - LogTabs rows link to the right tab;
  - `widget error is isolated`: render the registry for `[system, kpis]` with `/api/system` returning 500 → the system box shows the error and the KPI values are present;
  - `top with sessions metric` formats a count.
- [ ] **Step 2:** Run `make web-test` and confirm FAIL.
- [ ] **Step 3:** Implement. Add styles to app.css using the existing variables.
- [ ] **Step 4:** Run `make web-test` and `make web-build` and confirm both PASS.
- [ ] **Step 5:** Commit `feat(web): Genel Bakış widget'ları`.

### Task 5: OverviewPage grid and edit mode

**Files:**
- Create: `web/src/features/overview/{EditBar,WidgetFrame,WidgetSettings,AddWidget}.tsx`
- Modify: `web/src/features/overview/OverviewPage.tsx`, `web/src/features/overview/overview.test.tsx`, `web/src/styles/app.css`

**Interfaces:**
- Consumes Tasks 3 and 4.
- The page:
  - `UdpWarning` stays on top.
  - The header has `<h2>Genel Bakış</h2>` and a `Düzenle` button.
  - The grid is `display:grid; grid-template-columns: repeat(12, 1fr)` and each widget spans `w`. Below 900 px every widget spans 12.
- Edit mode:
  - It works on a local draft copy of the layout.
  - Each `WidgetFrame` has a drag handle (`draggable`, native DnD calling `moveWidgetTo`) and these buttons:

    | Button | aria-label |
    |---|---|
    | ↑ | `Yukarı taşı` |
    | ↓ | `Aşağı taşı` |
    | width select | `Genişlik`, options `Dar`=4, `Orta`=6, `Geniş`=12 |
    | ⚙ | `Ayarlar` |
    | ✕ | `Kaldır` |

  - ⚙ opens `WidgetSettings` in a Modal: a `Başlık` text input (max 60) plus one select per opt from `CATALOG[type].optChoices`. It has Turkish labels: Boyut, Metrik, Satır sayısı. Choice labels are human Turkish for metric (Log sayısı, Oturum, Bayt) and dim (Kaynak IP, Hedef IP, Uygulama, Uygulama kategorisi, Kaynak ülke, Hedef ülke, Aksiyon, Tür, Alt tür, Cihaz, VDOM, İmza, Önem).
  - `EditBar`:
    - `Widget ekle` opens `AddWidget`, which lists the CATALOG names; a click calls `addWidget`.
    - `Varsayılana dön` asks for confirmation with the text `Düzen varsayılana dönsün mü?`, then calls `reset()` and exits edit mode.
    - `Vazgeç` discards the draft and sends no request.
    - `Kaydet` calls `save(draft)`. On success it exits edit mode. On error it stays in edit mode and shows `Düzen kaydedilemedi: <message>`.
- Outside edit mode no edit controls render.

- [ ] **Step 1: Failing tests in `overview.test.tsx`.** Keep the existing tests, which must still pass with the default layout. Add:
  - `default layout when no saved prefs`: GET returns `{"data":null}` → the existing testIds `top-srcip`, `top-dstip`, `top-app` and `top-dstcountry` and the kpis are present.
  - `renders saved layout with unknown widget`: GET returns a layout `[system, {type:"x"}, top dstip]` → system and top-dstip render, with no crash.
  - `edit: move, resize, remove then save sends PUT with new layout`: assert the PUT body.
  - `cancel restores and does not save`: after edits, Vazgeç → the DOM order matches the original and no PUT is sent.
  - `save error keeps editing`: PUT returns 500 → `Düzen kaydedilemedi` is shown and the edit controls are still visible.
  - `reset sends DELETE after confirm`.
  - `add widget appends from catalog`.
  - `settings change top dim`: ⚙ → Boyut = Uygulama → the draft widget opts.dim is `"app"`.
  - `viewer can edit and save`: in an izleyici session the Düzenle button is visible and the PUT is sent.
- [ ] **Step 2:** Run `make web-test` and confirm FAIL.
- [ ] **Step 3:** Implement.
- [ ] **Step 4:** Run `make web-test` and `make web-build` and confirm both PASS.
- [ ] **Step 5:** Commit `feat(web): Genel Bakış düzenleme modu ve kullanıcı düzeni`.

### Task 6: Documentation

- [ ] **Step 1:** In README:
  - Add a "Genel Bakış" section covering the widget catalog, the edit mode, the fact that the layout is per user and stored on the server, and that the default layout equals today's page.
  - Add the three routes to the API table, with roles and status codes checked against the code.
  - Add an upgrade note: migration 0014 is applied automatically.
  - Note in docs/backup.md that `user_prefs` is included in the backup.
- [ ] **Step 2:** Use grep to verify that every `route(` in router.go appears in the README API table, and paste the output into the report.
- [ ] **Step 3:** Commit `docs: Faz 9 widget Genel Bakış`.

### Task 7: Live deploy and verification (controller only)

- [ ] Deploy in order: build, collector, conntrack, api, web. Check migration 0014.
- [ ] Without a saved layout, the page looks the same as before.
- [ ] As admin, add System, Log kategorileri and Son loglar, change a width and a top dim, save, and reload: the layout persists. `GET /api/me/prefs/overview` returns it.
- [ ] Varsayılana dön restores the default layout.
- [ ] Log flow is uninterrupted and the collector shows no errors.
- [ ] Update the README verification table and commit.
