# UI Refresh — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development. Steps use checkbox (`- [ ]`) syntax.

**Goal:** a modern look, a full TR/EN interface, Lucide icons and a grouped, collapsible sidebar.

**Architecture:**
- A small in-house i18n layer: `I18nProvider`, `useT()`, `t(key, vars)`, and the dictionaries `tr.ts` and `en.ts`.
- New theme tokens and a rewritten `app.css`.
- A new `Sidebar` with groups.
- All component strings move to the dictionaries.

**Tech Stack:** React 19, TS, Vite, vitest. One new dependency: `lucide-react`.

**Spec:** `docs/superpowers/specs/2026-12-15-arayuz-yenileme-design.md`

## Global Constraints

- The only new npm dependency is `lucide-react`. Install it with `make web-npm ARGS="install lucide-react"` (check the Makefile for the exact syntax) and commit both package.json and the lock file.
- The default language is `tr`. The choice is stored in `localStorage["kyr.lang"]` as `"tr"` or `"en"`, and `document.documentElement.lang` follows it.
- `tr.ts` and `en.ts` must have identical key sets, enforced by a test. Keys are dotted and namespaced by feature, for example `nav.overview` and `logs.tabs.traffic`.
- Tests render in TR by default, so existing Turkish text assertions keep working.
- Backend Go code, messages and tests are NOT changed. For server error messages, the web client uses `translateServerMessage(msg, lang)`. It does an exact match, then a "prefix: detail" match. When nothing matches, the message is shown unchanged.
- Commands:
  - `make web-test`
  - `make web-build`
- Never touch the live stack. No sudo.
- Commit trailer: `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>`.

## Review Focus

1. A string still hardcoded in Turkish (or English) in a component after the extraction. Test: Task 3 and Task 4 each run a grep check for Turkish characters in `.tsx`/`.ts` files outside `i18n/` and tests, and the check must come back empty. Allowed exceptions: proper names and code comments.
2. A missing key in one language. Test: `i18n keys match`.
3. Switching language while a page is open must re-render every visible text with no reload. Test: Task 2 `switching language updates rendered text`.
4. A collapsed sidebar or a mobile drawer must not hide the active page. Keyboard users must be able to open groups. Test: Task 1 sidebar tests.
5. Dates and numbers must follow the chosen locale. Test: Task 2 `format uses locale`.

---

### Task 1: Theme tokens, base styles, Lucide and the grouped sidebar

**Files:**
- `web/package.json` and the lock file (add `lucide-react`)
- `web/src/styles/theme.css` and `web/src/styles/app.css`
- `web/src/components/Sidebar.tsx`, `web/src/components/Layout.tsx`, `web/src/components/TopBar.tsx` (hamburger)
- `web/src/components/sidebar.test.tsx` (new)

**Produces:**
- Sidebar groups, in this order. The Turkish labels are literal and stay inline for now (Task 2 adds i18n).
  - **İzleme**:
    - Genel bakış `/` (LayoutDashboard)
    - Loglar `/logs` (ScrollText). Sub-items are the log tabs from `features/logs/tabs.ts`, which link to `/logs?tab=<id>` and keep the global filter params.
    - Tehditler `/threats` (ShieldAlert)
  - **Ağ**:
    - Cihazlar `/devices` (Router)
    - IP sorgula (Globe). This is a button that focuses the TopBar IP box; reuse useIpCard if that is simpler.
  - **Yönetim**:
    - Ayarlar `/settings` (Settings). Sub-items are Genel, Kullanıcılar and Yedekler, shown only to `yonetici`, as SettingsPage does today. Check whether SettingsPage can take its tab from the URL. If it cannot, add `?tab=` support to SettingsPage.
    - Güncelleme `/update` (RefreshCw)
- Group headers are `button[aria-expanded]` with a chevron. Their open state is stored in `localStorage["kyr.nav.open"]` as JSON. The group of the active route is always open.
- A collapse toggle (PanelLeftClose/PanelLeftOpen) shrinks the sidebar to icons only, with labels in `title` and `aria-label`. That state is stored in `localStorage["kyr.nav.collapsed"]`.
- Below 900 px the sidebar is an off-canvas drawer. A hamburger button (Menu) in the TopBar opens it. A route change or Escape closes it.
- New theme tokens, light and dark: `--bg`, `--surface`, `--surface-2`, `--border`, `--text`, `--text-muted`, `--accent`, `--accent-soft`, `--danger`, `--success`, `--warning`, `--radius: 10px`, `--radius-lg: 14px`, `--shadow-sm`, `--shadow-md`, and the spacing scale `--sp-1..6` (4, 8, 12, 16, 24, 32 px). Keep the old token names working, because other CSS uses them.
- A full restyle of `app.css`:
  - cards (`.box`), tables, buttons (primary, ghost, danger), inputs, tabs, modal, badges, the KPI cards and the topbar;
  - a visible `:focus-visible` ring;
  - 150 ms transitions, switched off under `prefers-reduced-motion`.
  - Keep every class name existing components use. Change looks only, not structure, except in Sidebar, Layout and TopBar.
- Page `h2` headings get an icon. Add a `PageTitle({icon, children})` component in `components/` and use it on every page.

**Steps:**
- [ ] Write the failing tests in `sidebar.test.tsx`:
  - the three groups render;
  - clicking a group header toggles `aria-expanded` and hides or shows its items;
  - the active route's group is open even if it was stored as closed;
  - collapsed mode hides the labels but keeps `aria-label`;
  - the Ayarlar sub-items are hidden for izleyici;
  - the log tab links include `tab=traffic`.
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Implement the changes.
- [ ] Run `make web-test` and `make web-build` and confirm PASS. Update any existing test that depended on the old sidebar markup.
- [ ] Commit with the message `feat(web): modern tema, Lucide ikonları ve gruplu kenar menü`.

### Task 2: i18n layer and language switch

**Files:**
- `web/src/i18n/{index.tsx,tr.ts,en.ts,serverMessages.ts,i18n.test.tsx}` (new)
- `web/src/main.tsx` or the app root (add the provider)
- `web/src/lib/format.ts` (locale-aware)
- `web/src/components/TopBar.tsx` (TR/EN switch)
- the login page (TR/EN switch)
- `web/src/test` setup, if a provider wrapper is needed

**Produces:**
- `type Lang = "tr" | "en"`
- `I18nProvider`
- `useT(): { t(key: TKey, vars?: Record<string,string|number>): string; lang: Lang; setLang(l: Lang): void }`
- `TKey` is `keyof typeof tr`, so keys are type-checked.
- `{name}` placeholders are interpolated from `vars`.
- `translateServerMessage(msg: string, lang: Lang): string`
- `format.ts` functions take the locale from a module-level getter that `I18nProvider` sets, so they keep their signatures.
- The switch is a small segmented control with the labels `TR` and `EN`.
- This task moves the Sidebar, TopBar, Layout, login, PageTitle and common component strings to the dictionaries. That covers Box, Modal, DetailDrawer, TimeRangePicker, DevicePicker, ThemeToggle, CollectorStatus and VirtualTable empty states. The feature pages are left for Tasks 3 and 4.
- Add every existing Turkish API error message to `serverMessages.ts` with its English translation. Grep `writeError(` and the `msg`/`Msg` constants in `backend/internal/api`, `prefs` and `geoip` for the Turkish strings.

**Steps:**
- [ ] Write the failing tests:
  - `i18n keys match`: tr and en have the same key set.
  - `switching language updates rendered text`: switching to EN in the TopBar changes the sidebar labels to Monitoring and Overview, and `localStorage["kyr.lang"]` becomes `"en"`.
  - `format uses locale`: 1234567 renders as `1.234.567` in tr and `1,234,567` in en.
  - `translateServerMessage`: an exact match, a prefix match such as "İçe aktarma başarısız: x" giving "Import failed: x", and passthrough when nothing matches.
- [ ] Run `make web-test` and confirm FAIL.
- [ ] Implement the layer.
- [ ] Run `make web-test` and `make web-build` and confirm PASS.
- [ ] Commit with the message `feat(web): TR/EN dil desteği altyapısı`.

### Task 3: Translate the analysis pages

**Scope:**
- `features/overview` (widgets, the edit mode, the CATALOG names in `layout.ts`; keep the CATALOG keys and use the names through `t`)
- `features/logs` (tabs, columns and labels in `lib/logQuery.ts`)
- `features/threats`
- `features/ip` (the IP card; `country.ts` country names use `Intl.DisplayNames` for the active language, with the XL/XR labels in the dictionaries)

**Rules:**
- Every user-visible string goes through `t`.
- Every error shown from the API goes through `translateServerMessage`. Apply it once, where `ApiError` messages are rendered, if there is a central place.

**Steps:**
- [ ] Add the keys in both languages, then replace the strings.
- [ ] Add one EN render test per feature, for example the Overview edit bar shows "Edit" and "Add widget" in EN.
- [ ] Run this grep and confirm it is empty for these folders, apart from allowed exceptions: `grep -rnE '[çğıöşüÇĞİÖŞÜ]' web/src/features/{overview,logs,threats,ip} web/src/lib --include=*.ts --include=*.tsx | grep -v test`
- [ ] Run `make web-test` and `make web-build` and confirm PASS.
- [ ] Commit with the message `feat(web): analiz sayfaları TR/EN`.

### Task 4: Translate the management pages

**Scope:** `features/{devices,settings,users,update,account,login}`, the settings form labels, `app/useMe` ROLE_LABEL, and anything left elsewhere.

- Settings definitions come from the server with Turkish labels. Map them by setting key to dictionary entries, `settings.def.<key>.label` and `.help`, and fall back to the server text.

**Steps:**
- [ ] Do the same steps as Task 3.
- [ ] The grep check must be empty across all of `web/src`, outside `i18n/` and tests. Allowed exceptions are listed in the report.
- [ ] Commit with the message `feat(web): yönetim sayfaları TR/EN`.

### Task 5: Docs and live deploy (controller)

- [ ] README:
  - a "Dil / Language" note;
  - the sidebar groups;
  - the screenshot list, if there is one.
- [ ] Deploy only the web image: `docker compose build web`, then `docker compose up -d --no-deps --force-recreate --wait web`.
- [ ] Check that the page loads in TR and EN.
- [ ] Commit.
