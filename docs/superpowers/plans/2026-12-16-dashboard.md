# New Layout + Dashboard — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** a Linear/Vercel/Datadog-style dark layout and a Dashboard with real data:
- KPI cards;
- a 24h/7d/30d chart with a live alert feed beside it;
- a devices table with a drawer.

**Architecture:**
- Tailwind v4 without preflight.
- shadcn-style primitives in `components/ui`.
- Recharts for the chart, TanStack Table for the table.
- A new alerts feed endpoint backed by the in-memory evaluator ring buffer.

**Tech Stack:** Go 1.27; React 19, TS, Vite 8, vitest.

**Spec:** `docs/superpowers/specs/2026-12-16-dashboard-design.md` (it holds the token values and interaction rules; binding).

## Global Constraints
- Token values must be taken verbatim from the spec's token table.
- Dark is the default theme.
- Tailwind is imported as `@import "tailwindcss/theme" layer(theme); @import "tailwindcss/utilities" layer(utilities);`, with NO preflight.
- Every container has loading (skeleton), empty (with an action) and error (with "Tekrar dene"/"Retry") states, each with a test.
- All new strings go through `useT()`, with tr/en parity.
- Server text is English.
- Numbers use `tabular-nums`. IPs, IDs and log text use the mono font.
- Motion is 150–200 ms and is switched off under reduced motion.
- Commands:
  - `make test`, after `export PATH=$PATH:/usr/local/go/bin`;
  - `make web-test`;
  - `make web-npm ARGS="..."`, e.g. `ARGS="install x"` or `ARGS="run build"`.
  - NEVER run `make web-build`. Never touch the live stack. No sudo.
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus
1. **Old pages must not break visually.** No preflight. Old `.box`/`button` CSS still applies. The tests for the old pages still pass.
2. **Keyboard.** Test cases:
   - Cmd/Ctrl+K opens the palette, and Esc closes it with focus returned to the trigger;
   - in the table, ↑/↓ moves and Enter opens the drawer;
   - Esc closes the drawer with focus returned to the row.
3. **Block a device:**
   - a confirm dialog that names the device;
   - an optimistic row update;
   - rollback and an error toast on failure;
   - an Undo toast.

   Tests cover success, failure and undo.
4. **Viewer role.** Tests: no block actions, no bulk bar, and the alert-feed settings link is hidden.
5. **Empty vs. no results.**
   - With zero devices, the empty state shows and offers the "Cihazlar" page link for admins.
   - When a filter matches nothing, the no-results state shows with "Filtreyi temizle".

   Tests for both.

---

### Task 1: Backend alerts feed

**Files:**
- `backend/internal/alerts/eval.go` (+ test)
- `backend/internal/api/alerts.go` (+ test)
- `router.go`
- the API options: add `AlertFeed func() alerts.Feed`, or pass the evaluator

**Produces:**
- `type FeedEvent struct{Key, Rule, Title, State string; At time.Time}`, where State is `firing` or `resolved`.
- `type Feed struct{Active []FeedEvent; Events []FeedEvent}`.
- `func (e *Evaluator) Feed() Feed`:
  - mutex-safe;
  - Events are newest first, capped at 100;
  - Active holds the currently firing keys, each with the title and time of its first firing.
- Record an event only when a FIRING or RESOLVED message was actually decided. Suppressed repeats are not recorded.
- `GET /api/alerts/feed` is open to any authenticated role. It returns `{"data":{"active":[{"key","rule","title","state","at"}],"events":[...]}}`, with `at` in RFC3339.
- If no evaluator is wired, it returns `{"data":{"active":[],"events":[]}}`.
- `main.go` passes the evaluator.

**Steps:**
- [ ] Write the failing tests:
  - firing, then resolved, produces two events newest first, and active is empty after the resolve;
  - the cap is 100;
  - a viewer can GET the feed;
  - no auth returns 401;
  - JSON shape.
- [ ] Run `make test` and confirm FAIL.
- [ ] Implement.
- [ ] Run `make test` and confirm PASS.
- [ ] Commit `feat(alerts): uyarı akışı (feed) uç noktası`.

### Task 2: UI foundation (Tailwind, primitives, tokens, fonts)

**Files:**
- `web/package.json` and the lockfile;
- `web/vite.config.ts` (the `@tailwindcss/vite` plugin);
- `web/src/styles/tailwind.css` (new; the import line from Global Constraints plus `@theme` tokens mapped to CSS vars);
- `web/src/styles/theme.css`: set the dark/light token values from the spec, keeping the old var names as aliases, and make dark the default in `theme-init.js` when nothing is stored;
- `web/src/lib/cn.ts`;
- `web/src/components/ui/{button,badge,card,skeleton,dropdown-menu,dialog,sheet,command,tooltip,segmented,toaster}.tsx`;
- `web/src/components/ui/states.tsx`: `<LoadingState/>`, `<EmptyState icon title body action/>`, `<ErrorState message onRetry/>`;
- `ui.test.tsx`.

**Produces:**
- shadcn-style components using cva, Radix and the token classes.
- `toast` from sonner, with `<Toaster/>` mounted in Layout and `richColors` off, so toasts use the token styling.
- The Geist fonts are imported once in `main.tsx`.
- Utility classes `.num` (tabular-nums) and `.mono` (Geist Mono).

**Steps:**
- [ ] Write the failing tests:
  - Button variants render;
  - ErrorState calls onRetry;
  - Dialog closes on Esc and returns focus;
  - Sheet closes on Esc;
  - the Command palette filters items.
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Install the deps with `make web-npm ARGS="install ..."`.
- [ ] Implement.
- [ ] Run `make web-test` and `make web-npm ARGS="run build"` and confirm PASS. All old tests stay green.
- [ ] Commit `feat(web): Tailwind, shadcn tarzı bileşenler, Geist ve yeni tasarım token'ları`.

### Task 3: Layout (sidebar restyle, topbar with breadcrumb, Cmd+K and notifications)

**Files:**
- `components/Sidebar.tsx`, `components/Layout.tsx`, `components/TopBar.tsx`;
- new `components/CommandPalette.tsx`, `components/Breadcrumb.tsx`, `components/NotificationsBell.tsx`;
- `app/router.tsx`: add `/panel` → the old OverviewPage, and set `/` → DashboardPage. DashboardPage is a stub until Task 4;
- the i18n files;
- tests.

**Produces:**
- The palette opens on Cmd+K or Ctrl+K and from the trigger button. Its groups:
  - pages;
  - "IP sorgula: <query>" when the query is a valid IP; it uses the existing `useIpCard`;
  - devices, from the devices query, which navigate to `/logs?devid=`;
  - actions: toggle theme, switch language.
- The bell shows the active-alert count from `/api/alerts/feed` (refetched every 30 s). Its popover lists the active alerts and the last 5 events, with loading, empty and error states.
- The breadcrumb comes from the route: group › page.
- Sidebar İzleme gets an "Özel panel" item at `/panel`.

**Steps:**
- [ ] Write the failing tests:
  - Ctrl+K opens the palette, typing filters it, Enter navigates, and Esc closes it with focus restored;
  - an IP query shows the IP lookup item;
  - the bell shows the count from a mocked feed, plus its empty and error states;
  - the breadcrumb text for `/devices`;
  - `/panel` renders the old Overview.
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Implement.
- [ ] Run `make web-test` and the build, and confirm PASS.
- [ ] Commit `feat(web): yeni yerleşim — breadcrumb, Cmd+K komut paleti, bildirimler`.

### Task 4: Dashboard page

**Files:**
- `web/src/features/dashboard/{DashboardPage,KpiRow,MainChart,AlertFeed,DevicesTable,DeviceDrawer,BlockDialog}.tsx`, with tests;
- the i18n files.

Reuse the existing API endpoints and query hooks. Read `features/overview` (KPIs and timeseries) and `features/devices` (list and block/unblock). Do not add backend endpoints other than the feed.

**Produces:**
- Everything in spec §Dashboard.
- `?chart=24h|7d|30d` is kept in the URL.
- For the device data, use the devices endpoint. Add the per-device log count in range only if an existing endpoint provides it; otherwise drop that column and record it in the report.
- Block and unblock use the existing device PATCH API, with an optimistic `setQueryData`, rollback on error, and a sonner toast with an Undo action that calls the reverse PATCH.

**Steps:**
- [ ] Write the failing tests:
  - the KPI, chart, feed and table each show loading, empty and error-with-retry states;
  - the chart toggle updates the URL and the query;
  - search and status filtering;
  - no results with "Filtreyi temizle";
  - sorting by last log;
  - row keyboard navigation and the drawer opening and closing with focus restored;
  - the block dialog: success (optimistic, plus toast), failure (rollback, plus error toast) and Undo;
  - the viewer sees no block actions;
  - an EN render.
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Implement.
- [ ] Run `make web-test` and the build, and confirm PASS.
- [ ] Commit `feat(web): Dashboard — KPI, grafik, uyarı akışı, cihaz tablosu`.

### Task 5: Controller — final review, docs, deploy
- Run the final review on opus and one fix wave.
- Update the README (Dashboard, Özel panel, Cmd+K).
- Deploy api and web.
- Verify `/api/alerts/feed` and the page loading live.
