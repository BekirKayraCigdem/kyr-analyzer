# Full UI Redesign — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** Bring the security-product look (Elastic/Wazuh/FortiView/Falcon patterns) to every page, standardise on Recharts plus Tremor-style viz blocks, and remove ECharts.

**Architecture:** Shared primitives in `web/src/components/ui/` and viz in `web/src/components/ui/viz/`. Each page is rebuilt on them. Behaviour and the URL contracts stay unchanged.

**Tech Stack:** React 19, TS, Tailwind v4 (no preflight), Radix, Recharts, TanStack Table/Virtual, d3-geo/topojson/world-atlas, react-day-picker, vitest.

**Spec:** `docs/superpowers/specs/2026-12-16-tam-arayuz-design.md` (extends `2026-12-16-dashboard-design.md`; both are binding).

## Global Constraints
- **Severity colours** come verbatim from the spec. They are exported from `web/src/lib/severity.ts` as `SEVERITY = ["critical","high","medium","low","info"]`, with token classes.
- **States.** Every container shows loading (skeleton), empty (with an action) and error (with "Tekrar dene"/"Retry"). Each state has a test.
- **i18n.** All strings use `useT()` with tr/en parity. Server text is English.
- **Behaviour.** No behaviour or URL-contract regressions. Existing tests may change selectors but not the behaviour they assert.
- **Commands:**
  - `make test`, with `export PATH=$PATH:/usr/local/go/bin`.
  - `make web-test`.
  - `make web-npm ARGS="install ..."` and `make web-npm ARGS="run build"`.
  - NEVER run `make web-build`. Never touch the live stack. No sudo.
- **Commit trailer:** `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus
1. **Logs regressions.** Tests for cursor paging, column picker, filters, `ip=` and `tab=` URL params, and row detail must still pass. Facet click adds the filter, and alt-click adds an exclusion.
2. **Histogram brush.** It sets `from`/`to` in the URL. Test it.
3. **World map with missing or unknown countries** (XL/XR/empty) must not crash; those countries are listed separately. Test it.
4. **No ECharts left.** `grep -r echarts web/src` must be empty and the package must be uninstalled. Report the bundle size before and after.
5. **Settings save and validation** still work with the new form controls, including keyboard and labels. Test it.

---

### Task 1: Design-system extension

**Files:**
- `components/ui/{input,select,switch,checkbox,tabs,popover,label,textarea,table,calendar,scroll-area}.tsx`
- `components/ui/viz/{BarList,Tracker,CategoryBar,SparkArea,Donut,ProgressCircle,WorldMap}.tsx`
- `lib/severity.ts`
- `components/SeverityBadge.tsx`
- `TimeRangePicker.tsx`: custom range through a Popover plus Calendar (react-day-picker)
- tests

**Produces:**
- Tremor-style APIs:
  - `BarList({data:{name,value,href?,onClick?}[], valueFormatter})`
  - `Tracker({data:{tooltip,color}[]})`
  - `CategoryBar({values, colors})`
- `WorldMap({data:{cc:string,value:number}[], onSelect?})`: d3-geo equalEarth projection over world-atlas 110m, with bubbles at country centroids sized by value. Unknown codes go to a list below the map.

**Steps:**
- [ ] Write the failing tests:
  - BarList sorts and links;
  - Tracker tooltips;
  - WorldMap renders paths and puts XL into the unknown list;
  - the TimeRangePicker custom range sets `from`/`to`;
  - Switch is keyboard-toggleable with its label.
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Install d3-geo, topojson-client, world-atlas, @types/d3-geo, @types/topojson-client, react-day-picker and the needed Radix packages.
- [ ] Implement.
- [ ] Run `make web-test` and `make web-npm ARGS="run build"` and confirm PASS.
- [ ] Commit with the message `feat(web): görsel bileşen seti — BarList, Tracker, dünya haritası, form bileşenleri`.

### Task 2: Logs page (Discover layout)

**Files:** `features/logs/*` and tests.

**Produces:** spec §Pages 2. Behaviour is preserved.

**Steps:**
- [ ] Write the failing tests:
  - a facet click adds the filter and alt-click adds an exclusion;
  - the histogram brush sets `from`/`to`;
  - the flyout JSON tab shows the raw fields;
  - the existing tests are kept.
- [ ] Run and confirm FAIL.
- [ ] Implement.
- [ ] Run and confirm PASS.
- [ ] Commit with the message `feat(web): Log Gezgini — histogram, alan paneli, akış paneli`.

### Task 3: Threats page and IP card

**Files:** `features/threats/*`, `features/ip/*` and tests.

**Produces:**
- spec §Pages 3 and 5;
- the timeline uses `/api/stats/timeseries` with type/subtype or level grouping, whichever the API supports;
- the map uses `srccountry` top values from the existing stats endpoint.

**Steps:**
- [ ] Write the failing tests for each container's states, plus a map click that filters.
- [ ] Run and confirm FAIL.
- [ ] Implement.
- [ ] Run and confirm PASS.
- [ ] Commit with the message `feat(web): Tehditler — harita, önem zaman çizelgesi; IP kartı akış paneli`.

### Task 4: Devices page

**Files:** `features/devices/*` and tests.

**Produces:** spec §Pages 4. Check `backend/internal/store` Timeseries for `group=devid` support. If it is missing, add `devid` as an allowed group with a test (Go). That is the only backend change allowed.

**Steps:**
- [ ] Write the failing tests:
  - the summary CategoryBar counts;
  - the Tracker renders 24 buckets;
  - the dialogs still work.
- [ ] Run and confirm FAIL.
- [ ] Implement.
- [ ] Run and confirm PASS.
- [ ] Commit with the message `feat(web): Cihazlar — durum özeti ve 24 saatlik izleyici`.

### Task 5: Settings, users, update, login, Özel panel, and ECharts removal

**Files:**
- `features/{settings,users,update,login,account,overview}/*`
- `components/{Box,Modal,DetailDrawer,Chart,VirtualTable}.tsx`: replace or remove
- `styles/app.css`: trim it to what is still used
- `package.json`: uninstall echarts

**Produces:** spec §Pages 6–9.

**Steps:**
- [ ] Write the failing tests:
  - the settings sub-nav moves focus to its section;
  - the login split layout renders the language switch;
  - the Özel panel widgets render on the new viz.
- [ ] Run and confirm FAIL.
- [ ] Implement.
- [ ] Run and confirm PASS. `grep -r echarts web/src` must be empty. Report the bundle size before and after.
- [ ] Commit with the message `feat(web): yönetim sayfaları ve giriş yeni tasarımda; ECharts kaldırıldı`.

### Task 5b: Consistency pass to the user's reference screenshot

The user supplied a reference: `docs/superpowers/specs/assets/2026-12-16-reference-logs.webp`, the Log Explorer they want. They asked for everything to be "tidy and MODERN". Analysis of the reference (stack: shadcn/ui + Radix + Tailwind + Lucide + TanStack Table + small Recharts/Tremor sparklines):

- **Page header.** A Lucide icon, an `h1` of about 24 px semibold, and one muted summary sentence with live numbers, e.g. "Son 1 saat içinde 33.474 log kaydı listeleniyor".
- **Tab cards.** The log categories render as a row of equal-width KPI cards. Each card has an icon, a label, a delta pill (green or red dot plus the value), a large `tabular-nums` count and a sparkline. The selected card gets an accent border and ring. These cards replace pill tabs on Logs.
- **Toolbar card.** A single bordered card holds the field select, the operator select, the value input, the primary "+ Ekle" button and the free-text search on the left. "Sütunlar", "Yenile" and "Dışa Aktar" sit on the right as outline buttons with icons.
- **Table card.** One bordered card with rounded corners. Headers are uppercase, 11–12 px, muted, with a ChevronsUpDown sort icon. Rows are about 52 px with hairline separators. Status cells use small outline badges (level) and red dot badges (deny). Message text is coloured by outcome.
- **Footer.** It shows "1-50 / 33.474 log gösteriliyor" on the left, Previous/Next with page numbers in the middle, and a "50 / sayfa" select on the right.
  - Cursor paging stays. Show page numbers only if they can be computed honestly from the total and the page size, with sequential navigation; otherwise show Previous/Next plus the current page number.
- **Topbar.**
  - Breadcrumb; the search with a `Ctrl + K` kbd hint; range, device and IP lookup as outline buttons.
  - On the right, a green "collector çalışıyor" pill, the bell with a red count badge, the TR/EN segmented control, the theme button and an avatar with the user name.
- **Sidebar.**
  - Group labels are uppercase and small.
  - The active item has a filled surface with an accent left bar. Sub-items are indented with a dot for the active one.
  - The bottom holds a user avatar and the collapse arrow.
- **Apply the same header + KPI/tab cards + toolbar card + table card + footer pattern** to Logs, Threats, Devices, Dashboard, Users and Özel panel. That makes every page look like one product.
- **Export.** "Dışa Aktar" exports the current filtered result as CSV:
  - use a backend export endpoint if one exists;
  - otherwise export client-side up to 10,000 rows by paging, with a progress toast.

**Steps:**
- [ ] Write failing tests:
  - the tab cards show counts and the selected state;
  - CSV export produces a header row plus rows;
  - the footer text and the page-size select.
- [ ] Run and confirm FAIL.
- [ ] Implement.
- [ ] Run and confirm PASS.
- [ ] Commit `feat(web): tüm sayfalarda tutarlı modern düzen (referans tasarım)`.

### Task 6: Controller — final review, docs, deploy
