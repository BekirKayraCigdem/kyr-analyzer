# Full UI redesign: the security-product look across every page (design)

Status: on 2026-12-16 the user reviewed the Dashboard and said: "You could make the GUI better, but you seem to have focused only on the dashboard. Spread this across the whole project. Look at the visuals of other cybersecurity products. Pick suitable JavaScript libraries and go ahead with them."

The user is short on tokens. Every choice below is the controller's call. Everything in `2026-12-16-dashboard-design.md` (tokens, UI/UX Behaves rules) stays binding and is extended here.

## Reference products and what we take from them
Elastic Security / Kibana Discover, Wazuh, Splunk, CrowdStrike Falcon, Sumo Logic Cloud SIEM and FortiAnalyzer (FortiView). The patterns we adopt:
- **Dark SOC theme.** Colour is reserved for severity and state, so it stands out. The palette is colour-blind-safe, and colour is never the only signal: an icon or text goes with it.
- **Severity scale used everywhere:** critical `#DC2626` (dark `#F87171`), high `#EA580C` (`#FB923C`), medium `#D97706` (`#FBBF24`), low `#2563EB` (`#60A5FA`), info `#71717A` (`#A1A1AA`). Badges show the dot, the text and a tinted background.
- **Discover-style log explorer** (Kibana):
  - a histogram over the table; brushing a span on it narrows the time range;
  - a left facet panel showing a field's top values with counts, where click means include and alt-click means exclude;
  - a dense virtualized table;
  - a row flyout with Table and JSON tabs.
- **FortiView / Falcon threat view:**
  - a strip of severity KPIs;
  - a world map of threat sources (bubble size is the count);
  - ranked bar lists for signatures, sources and targets;
  - a timeline stacked by severity.
- **Status trackers** (uptime bars), one per device, for the last 24 hours.
- **Ranked bar lists** (Tremor BarList) instead of plain top-N tables, used everywhere.

## Libraries (chosen)

| Need | Library | Why |
|---|---|---|
| Charts (time series, bars, donut, sparkline) | **Recharts** (already in) | One chart lib. **ECharts is removed** completely, which shrinks the bundle by about 500 kB |
| Dashboard viz blocks: BarList, Tracker, CategoryBar, SparkArea, Donut, ProgressCircle | **Tremor Raw** (copy-paste, Apache-2.0) adapted into `components/ui/viz/` | Built for Tailwind v4, Radix and Recharts. It matches our stack, and copying it adds no runtime dependency |
| World map | **d3-geo** + **topojson-client** + **world-atlas** (110m) | Small, maintained, ISC/BSD; renders SVG we fully style |
| Tables | **TanStack Table** + **TanStack Virtual** (already in) | Logs, threats, devices, users |
| Primitives | **Radix**: tabs, select, switch, checkbox, popover, label, scroll-area, tooltip, dialog, dropdown (some already in) | shadcn structure, accessible |
| Date range | **react-day-picker** (shadcn Calendar) | The custom range in the TimeRangePicker |
| Palette, toasts, icons | cmdk, sonner, lucide-react (already in) | |

## Pages
1. **Shell:** done in the previous round. Keep it, and polish it to the new primitives.
2. **Logs (`/logs`):**
   - Discover layout: a histogram with brush-to-zoom; the facet sidebar (collapsible, about 260 px, with the fields srcip, dstip, action, app, srccountry, devid, subtype and level); tabs as pill segments; the query bar with field chips; the virtualized table with badges and mono columns; a flyout with Table/JSON tabs and "Filtrele / Hariç tut" (filter in / filter out) on each field.
   - **The existing URL contract, cursor paging, column picker, filters and IP links must keep working.**
3. **Threats (`/threats`):** the severity KPI strip, a world map of sources, a timeline stacked by severity, BarLists for top signatures, sources and targets, and a recent threats table that opens a flyout.
4. **Devices (`/devices`):** a header summary showing online, silent and blocked counts with a CategoryBar; device rows each with a 24 h Tracker (hourly buckets from the timeseries grouped by devid if the API supports it, otherwise per-device sparklines from the existing data); unknown senders as a callout card; dialogs on the new Dialog.
5. **IP card:** a Sheet flyout with a mini map pin, country, ASN, first and last seen, top peers as a BarList, and action links.
6. **Settings, Users, Update, Alerts, Backups:**
   - Settings sections become cards with a left sub-nav, using the shadcn form controls (Input, Select, Switch with labels, help text, inline validation).
   - Users is a TanStack table with role badges and a row menu.
   - Update is a release card with a commit timeline.
7. **Login:** a split screen with a brand panel (logo, product line, subtle grid pattern, no gradient) and the form card. The language switch stays.
8. **Özel panel (`/panel`):** the widgets are re-skinned on Card, BarList and Recharts. The edit mode keeps its behaviour.
9. **Removal:** the legacy `Box`, `Modal`, `DetailDrawer`, `Chart` (ECharts), `VirtualTable` styling and most of `app.css` are replaced. ECharts is uninstalled.

## Rules
- Every container has loading (skeleton), empty (with an action) and error (with retry) states.
- Messages are announced in a live region. Keyboard paths work. Focus returns after a flyout or dialog closes.
- i18n TR/EN parity. Server text is in English.
- 1280, 1024 and 375 px layouts work, with no page-level horizontal scroll.
- Existing behaviour is not regressed: tests may change markup queries but must keep asserting the same behaviour.
