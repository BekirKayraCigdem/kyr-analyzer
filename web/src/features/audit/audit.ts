import { apiGet } from "../../api/client";
import type { TKey } from "../../i18n";
import { tr } from "../../i18n/tr";
import { formatDateTime } from "../../lib/format";
import { kindTitle } from "../anomalies/anomaly";

export type AuditChange = { key: string; old: string; new: string };
export type AuditResult = "ok" | "denied" | "failed";
export type AuditRow = { id: string; at: number; user: string; ip: string; action: string; target: string; result: AuditResult; changes: AuditChange[] };
export type AuditPage = { rows: AuditRow[]; next: string; users: string[] };
export type AuditFilter = { days: number; user: string; category: string; result: string; q: string };

export const CATEGORIES = ["auth", "user", "device", "settings", "security", "report", "system"] as const;
export const DAYS = [1, 7, 30, 90, 365, 730] as const;
export const EXPORT_LIMIT = 10_000;

type T = (key: TKey, vars?: Record<string, string | number>) => string;
const known = (k: string): k is TKey => k in tr;

export const actionText = (a: string, t: T): string => (known(`audit.a.${a}`) ? t(`audit.a.${a}` as TKey) : a);

// Kişi boşsa: adres de yoksa işlem sunucu konsolundandır, varsa giriş yapamayan biridir.
export const who = (r: AuditRow, t: T): string => r.user || t(r.ip ? "audit.unknownUser" : "audit.console");

// Alan adı: önce tam karşılığı (ayarlar sayfasındaki etiket dahil), yoksa parça parça çevrilir.
export function fieldText(key: string, t: T): string {
  for (const k of [`audit.f.${key}`, `settings.def.${key}.label`]) if (known(k)) return t(k);
  return key.split(".").map((p) => {
    for (const k of [`audit.f.${p}`, `alerts.rule.${p}`]) if (known(k)) return t(k);
    return p;
  }).join(" › ");
}

export function valueText(key: string, v: string, t: T): string {
  if (v === "***") return t("audit.hidden");
  if (v === "true" || v === "false") return t(v === "true" ? "audit.on" : "audit.off");
  if (key === "kind") return kindTitle(v, t);
  if (key === "hours" && v === "0") return t("audit.permanent");
  for (const k of [`audit.v.${key}.${v}`, `settings.def.${key}.opt.${v}`]) if (known(k)) return t(k);
  return v;
}

export function changeText(c: AuditChange, t: T): string {
  const name = fieldText(c.key, t);
  const a = valueText(c.key, c.old, t);
  const b = valueText(c.key, c.new, t);
  if (c.new === "***") return `${name}: ${t("audit.changed")}`; // gizli alan: değer yazılmaz
  if (!c.old) return `${name}: ${b || t("audit.empty")}`;
  return `${name}: ${a} → ${b || t("audit.empty")}`;
}

export function fetchAudit(f: AuditFilter, before: string, limit: number): Promise<AuditPage> {
  const now = Date.now();
  const p = new URLSearchParams({ from: String(now - f.days * 86_400_000), to: String(now + 60_000), limit: String(limit) });
  if (f.user) p.set("user", f.user);
  if (f.category) p.set("category", f.category);
  if (f.result) p.set("result", f.result);
  if (f.q.trim()) p.set("q", f.q.trim());
  if (before) p.set("before", before);
  return apiGet<{ data: AuditPage }>("/api/audit", p).then((r) => r.data);
}

// collectAudit süzgece uyan kayıtları CSV için sayfa sayfa toplar; sınıra ulaşırsa more döner.
export async function collectAudit(f: AuditFilter): Promise<{ rows: AuditRow[]; more: boolean }> {
  const rows: AuditRow[] = [];
  let before = "";
  do {
    const p = await fetchAudit(f, before, 1000);
    rows.push(...p.rows);
    before = p.next;
  } while (before && rows.length < EXPORT_LIMIT);
  return { rows, more: !!before };
}

export const csvRow = (r: AuditRow, t: T): Record<string, string> => ({
  [t("audit.col.time")]: formatDateTime(r.at),
  [t("audit.col.user")]: who(r, t),
  [t("audit.col.ip")]: r.ip,
  [t("audit.col.action")]: actionText(r.action, t),
  [t("audit.col.target")]: r.target,
  [t("audit.col.changes")]: r.changes.map((c) => changeText(c, t)).join("; "),
  [t("audit.col.result")]: t(`audit.r.${r.result}`),
});
