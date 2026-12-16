# New layout and Dashboard (Linear / Vercel / Datadog style) — Design

Status: the user pasted a design brief on 2026-12-16 and chose "apply to kyr-analyzer", with real data instead of mock data. Scope is limited to the **main layout and the Dashboard page**; other pages only inherit the new tokens and frame. The UI/UX Behaves rules (states, feedback, keyboard, accessibility, language) are binding. Every choice not stated in the brief is the controller's call. The user is short on tokens.

## Who uses it
A network or security admin, at a desk, desktop first, watching FortiGate traffic. They are interrupted often by alerts. There are two roles:
- `yonetici` (admin) can block a device.
- `izleyici` (viewer) can only read.

The app is TR/EN, and every new string goes through i18n.

## Design tokens (dark is the default and primary theme; light is kept)

| Token | Dark | Light |
|---|---|---|
| bg | `#09090B` | `#FAFAFA` |
| surface (cards) | `#111113` | `#FFFFFF` |
| surface-2 (hover/raised) | `#18181B` | `#F4F4F5` |
| border | `rgba(255,255,255,0.10)` | `rgba(0,0,0,0.10)` |
| text | `#FAFAFA` | `#09090B` |
| text-muted | `#A1A1AA` | `#52525B` |
| accent | `#3B82F6` (text on accent `#FFFFFF`, contrast ≥4.5) | `#2563EB` |
| success / warning / danger | `#22C55E` / `#F59E0B` / `#EF4444` (as 15% alpha backgrounds with full-colour text for badges) | `#16A34A` / `#D97706` / `#DC2626` |

- No heavy shadows and no gradients. Layers are separated by tone and a 1 px border.
- Radius 8 px for controls, 12 px for cards.
- Spacing scale 4/8/12/16/24/32 px.
- Fonts: Geist Sans for text, Geist Mono for IPs, log text, IDs and serials. Both are self-hosted through `@fontsource`; no CDN. All numbers use `tabular-nums`.
- Motion is 150–200 ms ease-out on colour, opacity and transform only. Under `prefers-reduced-motion` it is off.
- Focus: a 2 px accent `focus-visible` ring with a 2 px offset.

## Interaction rules (UI/UX Behaves)
1. **Every container has states:** `loading` (skeleton with the final shape, no spinner over an area), `empty` (says why and offers an action), `error` (says what failed, with a "Tekrar dene / Retry" button), and `ready`.
2. **Feedback where the user acts:**
   - Blocking or unblocking a device needs a confirm dialog that names the device and the consequence. The button label is verb + noun, e.g. "Cihazı engelle" / "Block device". There is no "Are you sure?".
   - The row updates optimistically and rolls back on error.
   - A toast reports the result; for block/unblock it offers "Geri al / Undo" for 5 s.
   - Messages are announced in a live region.
3. **Keyboard:**
   - `Cmd/Ctrl+K` opens the command palette: go to a page, look up an IP, jump to a device, switch theme or language.
   - Table rows move with ↑/↓, Enter opens the drawer, and the row menu key opens the actions.
   - Esc closes a palette, dialog or drawer, and focus returns to the trigger.
4. **Filtering and sorting** keep the table's own state. The empty state for no results is distinct from "no data", and the no-results state offers "Filtreyi temizle / Clear filter".
5. **Language:** sentence case and no stuttering. Labels use the admins' terms (Cihaz, Engellendi, Sessiz).
6. **Responsive:**
   - 1280 px: full layout.
   - 1024 px: the alert feed moves below the chart.
   - Below 900 px: the sidebar becomes a drawer, the KPIs go 2×2, and the table hides its low-priority columns. There is never horizontal page scroll.

## Layout
- **Sidebar:** the existing groups and collapse behaviour stay, restyled to the tokens. The active item gets surface-2 and an accent bar.
- **Topbar, left to right:**
  1. a breadcrumb (group › page);
  2. a search trigger showing "Ara… ⌘K";
  3. the existing time range, device picker and collector status;
  4. a notifications bell with a count of active alerts. Its popover lists the active alerts and recent alert events, and holds a "Tümünü gör / View all" link to the Dashboard feed.
  5. language, theme and the user menu.

## Dashboard (`/`)
1. **Four KPI cards** for the global time range:
   - Toplam log / Total logs, with a delta against the previous period if available, otherwise none;
   - Engellenen / Blocked;
   - Tehdit / Threats;
   - Aktif cihaz / Active devices ("n / total").
   - Each card has a mini status colour and a tooltip.
2. **Main chart** (Recharts area chart) of events over time, with a local segmented control `24s / 7g / 30g` (`24h / 7d / 30d`). The control is independent of the global range, defaults to 24 h, and the choice lives in the URL `?chart=`.
   - Series: allowed, blocked and threat.
   - The tooltip shows the exact time and values in tabular-nums.
3. **Live alert feed** (right column) from the new `GET /api/alerts/feed`:
   - Active alerts first, with a severity badge.
   - Then the last 50 events (fired/resolved), with relative time and refresh every 30 s.
   - Empty: "Etkin uyarı yok" plus a link to Ayarlar › Uyarılar for admins.
4. **Devices table** (TanStack Table):
   - Columns: status badge (Çevrimiçi/Sessiz/Engelli), name, devid (mono), IP (mono), transport, last log (relative), logs in range.
   - Supports search, a status filter, sorting, row selection with a bulk "Engelle/Engeli kaldır" action (admin only), and 10/25/50 rows per page.
   - The row action menu has: Detayları aç, Logları göster (`/logs?devid=`) and Engelle/Engeli kaldır (admin only).
   - The detail drawer (slide-over from the right) shows the device fields, its traffic for the last 24 h, and quick links.

The old customisable widget Overview (Faz 9) moves to `/panel` as "Özel panel / Custom board" in the İzleme group. Saved layouts keep working.

## Backend addition
- The `alerts.Evaluator` keeps a ring buffer of the last 100 events, each `{key, rule, title, state: firing|resolved, at}`, plus the active set.
- `GET /api/alerts/feed` (any authenticated role) returns `{"data":{"active":[...],"events":[...]}}`, newest first.
- Data lives in memory, is empty after a restart, and contains no secrets.

## Non-goals
- Restyling every other page's inner components. They inherit the tokens and frame only.
- Replacing ECharts on other pages.
- Mock data.

## Constraints
- Tailwind v4 is loaded without preflight (theme + utilities only), so existing CSS keeps working.
- shadcn/ui-style components live in `web/src/components/ui/`, using Radix primitives, `cmdk`, `sonner`, `class-variance-authority`, `clsx` and `tailwind-merge`.
- New deps: tailwindcss, @tailwindcss/vite, recharts, @tanstack/react-table, the Radix packages needed, cmdk, sonner, cva, clsx, tailwind-merge, @fontsource-variable/geist and @fontsource-variable/geist-mono.
- Existing tests keep passing.
- i18n keys stay in parity.
