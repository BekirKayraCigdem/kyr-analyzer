# UI refresh: modern look, TR/EN language support, grouped sidebar — Design

Status: the user asked for this on 2026-12-15 and said "start; I'm short on tokens". Their requests:
- a modern, stylish, up-to-date interface;
- full Turkish and English interface;
- free icons, or original icons that fit the subject;
- a sidebar split into collapsible groups;
- server-side text in English from now on.

Faz 10 (alerts) is on hold. Every choice below is the controller's call.

## Goals
1. **Language:** the whole interface switches between TR and EN.
   - Every UI string moves to `web/src/i18n/{tr,en}.ts`. The default is TR.
   - The choice is saved in `localStorage` (`kyr.lang`) and sets `<html lang>`.
   - A TR/EN switch sits in the top bar and on the login page.
   - Numbers and dates are formatted for the chosen locale (`tr-TR` / `en-GB`: 24-hour clock, day-first dates).
2. **Server messages:**
   - New server text is written in English. Existing Turkish API messages are not changed, so backend tests stay as they are.
   - The web client shows a server error message as-is in TR. In EN it translates it through a `serverMessages` table (exact match, then prefix match for "message: detail" forms). Anything the table does not cover is shown as it came.
3. **Icons:** `lucide-react`, ISC licensed and free. They appear in the menu, page headings, buttons and empty/error states.
4. **Sidebar:**
   - Groups, each collapsible:
     - **İzleme / Monitoring:** Genel bakış, Loglar (sub-items are the log tabs), Tehditler.
     - **Ağ / Network:** Cihazlar, IP sorgula (opens the IP card).
     - **Yönetim / Administration:** Ayarlar (sub-items Genel, Kullanıcılar, Yedekler; only the items the role may see), Güncelleme.
   - The open/closed state of each group is kept in localStorage. The active page's group opens automatically.
   - The sidebar can be shrunk to icons only. Below 900 px it becomes a drawer opened with a hamburger button.
5. **Modern look:**
   - New design tokens for light and dark themes:
     - surface layers;
     - an 8 px spacing scale;
     - 10–12 px corner radii;
     - soft shadows;
     - an accent colour, with success/warning/danger.
   - Font: the system font stack (`Inter` is used if the device already has it; no web font is downloaded).
   - Cards, tables, buttons, inputs, tabs, modals and badges all get the same look.
   - Focus rings are clearly visible.
   - Transitions are 150 ms, and are switched off under `prefers-reduced-motion`.

## Non-goals
- Changing backend messages or tests.
- New pages or features.
- A per-user language setting kept on the server. localStorage is enough.

## Constraints
- The only new dependency is `lucide-react`. Use named imports (tree-shaken).
- Existing tests keep working.
  - Tests render in TR by default. Text assertions that look for Turkish copy stay valid.
  - Tests that need a role or label update are updated.
- Every string key must exist in both languages. A test checks that `tr` and `en` have the same keys.
- Accessibility does not drop:
  - menu groups are `button[aria-expanded]`;
  - icon-only buttons carry an `aria-label` in the active language.
