import type { TKey } from "../../i18n";

// Genel Bakış widget düzeni: tipler, katalog, temizleme ve saf işlemler.
// Sunucudaki doğrulama (backend/internal/prefs/overview.go) ile aynı kuralları izler.

export type WidgetType =
  | "kpis"
  | "events"
  | "top"
  | "actions"
  | "threats"
  | "logtabs"
  | "devices"
  | "system"
  | "recent"
  | "web"
  | "people"
  | "attacks"
  | "map"
  | "timeline"
  | "anoms"
  | "risk"
  | "bans";
export type Width = 4 | 6 | 12;
export type OptValue = string | number;
export type Opts = Record<string, OptValue>;

export interface Widget {
  id: string;
  type: WidgetType;
  w: Width;
  title?: string;
  opts?: Opts;
}

export interface Layout {
  v: 1;
  widgets: Widget[];
}

export const WIDGET_GROUPS = ["general", "security", "users", "system"] as const;
export type WidgetGroup = (typeof WIDGET_GROUPS)[number];

export interface CatalogEntry {
  nameKey: TKey;
  group: WidgetGroup;
  defaultW: Width;
  defaultOpts: Opts;
  optChoices: Record<string, readonly OptValue[]>;
}

const TOP_DIMS = ["srcip", "dstip", "app", "appcat", "srccountry", "dstcountry", "action", "type", "subtype", "devid", "vd"] as const;
const THREAT_KINDS = ["attack", "policy"] as const;
const THREAT_DIMS = ["signature", "srcip", "dstip", "severity", "subtype"] as const;

export const CATALOG: Record<WidgetType, CatalogEntry> = {
  kpis: { nameKey: "ov.cat.kpis", group: "general", defaultW: 12, defaultOpts: {}, optChoices: {} },
  events: { nameKey: "ov.cat.events", group: "general", defaultW: 12, defaultOpts: {}, optChoices: {} },
  top: {
    nameKey: "ov.cat.top", group: "general",
    defaultW: 6,
    defaultOpts: { dim: "srcip", metric: "logs", limit: 10 },
    optChoices: { dim: TOP_DIMS, metric: ["logs", "sessions", "bytes"], limit: [5, 10, 20] },
  },
  actions: { nameKey: "ov.cat.actions", group: "general", defaultW: 6, defaultOpts: {}, optChoices: {} },
  threats: {
    nameKey: "ov.cat.threats", group: "security",
    defaultW: 6,
    defaultOpts: { kind: "attack", dim: "signature", limit: 10 },
    optChoices: { kind: THREAT_KINDS, dim: THREAT_DIMS, limit: [5, 10, 20] },
  },
  logtabs: { nameKey: "ov.cat.logtabs", group: "general", defaultW: 6, defaultOpts: {}, optChoices: {} },
  devices: { nameKey: "ov.cat.devices", group: "system", defaultW: 6, defaultOpts: {}, optChoices: {} },
  system: { nameKey: "ov.cat.system", group: "system", defaultW: 6, defaultOpts: {}, optChoices: {} },
  web: {
    nameKey: "ov.cat.web", group: "users",
    defaultW: 6,
    defaultOpts: { dim: "site", limit: 10 },
    optChoices: { dim: ["site", "who", "cat"], limit: [5, 10, 20] },
  },
  people: { nameKey: "ov.cat.people", group: "users", defaultW: 12, defaultOpts: { kind: "policy", limit: 10 }, optChoices: { kind: THREAT_KINDS, limit: [5, 10, 20] } },
  attacks: { nameKey: "ov.cat.attacks", group: "security", defaultW: 12, defaultOpts: {}, optChoices: {} },
  map: { nameKey: "ov.cat.map", group: "security", defaultW: 12, defaultOpts: {}, optChoices: {} },
  timeline: { nameKey: "ov.cat.timeline", group: "security", defaultW: 12, defaultOpts: { kind: "attack" }, optChoices: { kind: THREAT_KINDS } },
  anoms: { nameKey: "ov.cat.anoms", group: "security", defaultW: 6, defaultOpts: { limit: 5 }, optChoices: { limit: [5, 10, 20] } },
  risk: { nameKey: "ov.cat.risk", group: "security", defaultW: 6, defaultOpts: { limit: 10 }, optChoices: { limit: [5, 10, 20] } },
  bans: { nameKey: "ov.cat.bans", group: "security", defaultW: 6, defaultOpts: { limit: 5 }, optChoices: { limit: [5, 10, 20] } },
  recent: { nameKey: "ov.cat.recent", group: "general", defaultW: 12, defaultOpts: { limit: 10 }, optChoices: { limit: [10, 20] } },
};

export const DEFAULT_LAYOUT: Layout = {
  v: 1,
  widgets: [
    { id: "d1", type: "kpis", w: 12 },
    { id: "d2", type: "events", w: 12 },
    { id: "d3", type: "top", w: 6, title: "Kaynak IP (trafik)", opts: { dim: "srcip", metric: "bytes", limit: 10 } },
    { id: "d4", type: "top", w: 6, title: "Hedef IP (trafik)", opts: { dim: "dstip", metric: "bytes", limit: 10 } },
    { id: "d5", type: "top", w: 6, title: "Uygulama", opts: { dim: "app", metric: "logs", limit: 10 } },
    { id: "d6", type: "top", w: 6, title: "Hedef ülke", opts: { dim: "dstcountry", metric: "logs", limit: 10 } },
    { id: "d7", type: "actions", w: 6 },
  ],
};

// Varsayılan düzenin Türkçe başlıkları (kayıtlı düzenlere de girmiş olabilir): etkin dilde gösterilir.
const DEFAULT_TITLE_KEYS: Record<string, TKey> = {
  "Kaynak IP (trafik)": "ov.def.srcTraffic",
  "Hedef IP (trafik)": "ov.def.dstTraffic",
  Uygulama: "ov.def.app",
  "Hedef ülke": "ov.def.dstCountry",
};
export function localizeTitle(title: string | undefined, t: (k: TKey) => string): string | undefined {
  if (title === undefined) return undefined;
  const k = DEFAULT_TITLE_KEYS[title];
  return k ? t(k) : title;
}

export const MAX_WIDGETS = 30;
const MAX_TITLE_RUNES = 60;
const ID_RE = /^[A-Za-z0-9_-]{1,32}$/;
const WIDTHS: readonly number[] = [4, 6, 12];

function isType(t: unknown): t is WidgetType {
  return typeof t === "string" && Object.prototype.hasOwnProperty.call(CATALOG, t);
}

function sanitizeOpts(type: WidgetType, raw: unknown, fallback: Opts = CATALOG[type].defaultOpts): Opts | undefined {
  const cat = CATALOG[type];
  const keys = Object.keys(cat.defaultOpts);
  if (keys.length === 0) return undefined;
  const src = raw && typeof raw === "object" && !Array.isArray(raw) ? (raw as Record<string, unknown>) : {};
  const out: Opts = {};
  for (const k of keys) {
    const v = src[k];
    out[k] = cat.optChoices[k].includes(v as OptValue) ? (v as OptValue) : (fallback[k] ?? cat.defaultOpts[k]);
  }
  return out;
}

// Boşlukları kırpar, 60 rune'a keser; boşsa undefined.
function cleanTitle(raw: unknown): string | undefined {
  if (typeof raw !== "string") return undefined;
  const t = [...raw.trim()].slice(0, MAX_TITLE_RUNES).join("");
  return t === "" ? undefined : t;
}

function cloneDefault(): Layout {
  return {
    v: 1,
    widgets: DEFAULT_LAYOUT.widgets.map((w) => ({ ...w, opts: w.opts && { ...w.opts } })),
  };
}

export function sanitizeLayout(raw: unknown): Layout {
  if (!raw || typeof raw !== "object") return cloneDefault();
  const r = raw as { v?: unknown; widgets?: unknown };
  if (r.v !== 1 || !Array.isArray(r.widgets)) return cloneDefault();
  const seen = new Set<string>();
  const widgets: Widget[] = [];
  for (const item of r.widgets) {
    if (!item || typeof item !== "object") continue;
    const x = item as Record<string, unknown>;
    if (typeof x.id !== "string" || !ID_RE.test(x.id) || seen.has(x.id) || !isType(x.type)) continue;
    seen.add(x.id);
    const w: Widget = {
      id: x.id,
      type: x.type,
      w: WIDTHS.includes(x.w as number) ? (x.w as Width) : CATALOG[x.type].defaultW,
    };
    const title = cleanTitle(x.title);
    if (title !== undefined) w.title = title;
    const opts = sanitizeOpts(x.type, x.opts);
    if (opts) w.opts = opts;
    widgets.push(w);
    if (widgets.length === MAX_WIDGETS) break;
  }
  return widgets.length === 0 ? cloneDefault() : { v: 1, widgets };
}

export function moveWidget(l: Layout, id: string, delta: -1 | 1): Layout {
  const i = l.widgets.findIndex((w) => w.id === id);
  const j = i + delta;
  if (i < 0 || j < 0 || j >= l.widgets.length) return { ...l, widgets: [...l.widgets] };
  const widgets = [...l.widgets];
  [widgets[i], widgets[j]] = [widgets[j], widgets[i]];
  return { ...l, widgets };
}

// index: öğe çıkarıldıktan sonraki listedeki hedef konum (aralığa kırpılır).
export function moveWidgetTo(l: Layout, id: string, index: number): Layout {
  const i = l.widgets.findIndex((w) => w.id === id);
  if (i < 0) return { ...l, widgets: [...l.widgets] };
  const widgets = [...l.widgets];
  const [item] = widgets.splice(i, 1);
  widgets.splice(Math.max(0, Math.min(index, widgets.length)), 0, item);
  return { ...l, widgets };
}

export function resizeWidget(l: Layout, id: string, w: Width): Layout {
  return { ...l, widgets: l.widgets.map((x) => (x.id === id ? { ...x, w } : x)) };
}

export function removeWidget(l: Layout, id: string): Layout {
  return { ...l, widgets: l.widgets.filter((x) => x.id !== id) };
}

export function canAdd(l: Layout): boolean {
  return l.widgets.length < MAX_WIDGETS;
}

export function addWidget(l: Layout, type: WidgetType): Layout {
  if (!canAdd(l)) return l;
  const used = new Set(l.widgets.map((w) => w.id));
  let n = l.widgets.length + 1;
  while (used.has(`w${n.toString(36)}`)) n++;
  const cat = CATALOG[type];
  const widget: Widget = { id: `w${n.toString(36)}`, type, w: cat.defaultW };
  if (Object.keys(cat.defaultOpts).length > 0) widget.opts = { ...cat.defaultOpts };
  return { ...l, widgets: [...l.widgets, widget] };
}

export function updateWidget(l: Layout, id: string, patch: { title?: string; opts?: Opts }): Layout {
  return {
    ...l,
    widgets: l.widgets.map((x) => {
      if (x.id !== id) return x;
      const next: Widget = { ...x };
      if (patch.title !== undefined) {
        const title = cleanTitle(patch.title);
        if (title === undefined) delete next.title;
        else next.title = title;
      }
      if (patch.opts !== undefined) {
        const opts = sanitizeOpts(x.type, patch.opts, x.opts);
        if (opts) next.opts = opts;
      }
      return next;
    }),
  };
}
