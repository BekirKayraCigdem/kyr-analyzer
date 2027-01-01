import type { TKey } from "../../i18n";
import { logQueryToApiParams, parseLogQuery } from "../../lib/logQuery";
import { parseSub, tabById, tabFields } from "../logs/tabs";

// backend/internal/report AllSections ile aynı sıra ve adlar.
export const SECTIONS = [
  "profile", "summary", "posture", "advice", "trend", "heatmap", "breakdown", "devices", "talkers", "apps", "web", "urls", "users",
  "threats", "ports", "hosts", "exposed", "accounts", "uploads", "anomalies", "bans", "admin", "logs",
] as const;
export type Section = (typeof SECTIONS)[number];
export const ROW_OPTIONS = [50, 100, 250, 500, 1000];

// Cihaz geneline ait bölümler: log süzgecinden etkilenmez, tek kişinin raporuna girmez.
export const PANEL_SECTIONS: readonly Section[] = ["posture", "hosts", "exposed", "accounts", "uploads"];

export type TemplateId = "executive" | "security" | "user" | "web" | "full";
export const TEMPLATES: { id: TemplateId; label: TKey; desc: TKey; sections: Section[] }[] = [
  { id: "executive", label: "rep.tpl.executive", desc: "rep.tpl.executive.desc", sections: ["summary", "posture", "advice", "trend", "breakdown", "devices", "talkers"] },
  { id: "security", label: "rep.tpl.security", desc: "rep.tpl.security.desc", sections: ["summary", "posture", "advice", "trend", "heatmap", "threats", "ports", "hosts", "exposed", "accounts", "uploads", "anomalies", "bans", "admin", "talkers"] },
  { id: "web", label: "rep.tpl.web", desc: "rep.tpl.web.desc", sections: ["web", "urls", "users", "apps"] },
  { id: "user", label: "rep.tpl.user", desc: "rep.tpl.user.desc", sections: ["profile", "summary", "trend", "heatmap", "apps", "web", "urls", "threats"] },
  { id: "full", label: "rep.tpl.full", desc: "rep.tpl.full.desc", sections: SECTIONS.filter((s) => s !== "profile") },
];

export type ReportOptions = { title: string; lang: "tr" | "en"; sections: Section[]; rows: number; who?: string };

export const sameSections = (a: Section[], b: Section[]) => a.length === b.length && a.every((s) => b.includes(s));

// Loglar sayfasının URL durumunu (sekme, süzgeç, arama) ve rapor seçeneklerini API parametrelerine çevirir.
// base küresel süzgeçtir (from/to/devid); zamanlanmış raporda yalnız devid taşır.
export function reportParams(search: URLSearchParams, base: URLSearchParams, o: ReportOptions): URLSearchParams {
  const p = logQueryToApiParams({ ...parseLogQuery(search), cols: [] }, base);
  const tab = tabById(search.get("tab"));
  p.delete("type");
  for (const x of tab.types) p.append("type", x);
  for (const f of tabFields(tab, parseSub(search.get("sub")))) p.append("f", `${f.field}${f.op === "ne" ? "!" : ""}:${f.value}`);
  p.set("sections", SECTIONS.filter((s) => o.sections.includes(s)).join(","));
  p.set("lang", o.lang);
  if (o.sections.includes("logs")) p.set("rows", String(o.rows));
  if (o.who) p.set("who", o.who);
  if (o.title.trim() !== "") p.set("title", o.title.trim());
  return p;
}

export type Schedule = {
  id: string;
  name: string;
  every: "daily" | "weekly" | "monthly";
  hour: number;
  weekday: number;
  day: number;
  query: string;
  to: string[];
  enabled: boolean;
  last_run: number;
  last_try: number;
  last_error: string;
};
export type ScheduleList = { schedules: Schedule[]; email_ready: boolean; timezone: string };
