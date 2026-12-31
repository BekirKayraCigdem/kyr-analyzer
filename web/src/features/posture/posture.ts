import type { TKey } from "../../i18n";
import { SEVERITY_VAR } from "../../lib/severity";
import { ACCOUNT_KINDS, kindText, kindTitle, UPLOAD_KINDS } from "../anomalies/anomaly";

export type Area = "attack" | "accounts" | "data" | "exposure" | "rules" | "devices";
export type Level = "good" | "fair" | "weak" | "critical";
export type Reason = { area: Area; kind: string; severity: string; count: number; points: number; subjects: { name: string; devid: string }[] };
export type Posture = {
  has_data: boolean; scanning: boolean; score: number; level: Level; critical: boolean;
  areas: { name: Area; max: number; points: number }[];
  reasons: Reason[];
  devices: { devid: string; score: number; level: Level; top: string }[];
  history: Day[];
};
export type Day = { day: string; score: number };

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export const LEVEL_COLOR: Record<Level, string> = { good: "var(--success)", fair: SEVERITY_VAR.medium, weak: SEVERITY_VAR.high, critical: SEVERITY_VAR.critical };
export const LEVEL_VARIANT = { good: "success", fair: "warning", weak: "warning", critical: "danger" } as const;

// Anomali olmayan nedenler; metinleri posture.r.* altındadır.
const OWN = { exposed_high: "/exposed", exposed_medium: "/exposed", rule_broad: "/policies?tab=broad", rule_unused: "/policies", device_silent: "/health" } as const;
type Own = keyof typeof OWN;
const own = (k: string): k is Own => k in OWN;

export const reasonTitle = (k: string, t: T): string => (own(k) ? t(`posture.r.${k}`) : kindTitle(k, t));
export const reasonDo = (k: string, t: T): string => (own(k) ? t(`posture.r.${k}.do`) : kindText(k, "do", t));

// Nedenin inceleneceği sayfa; cihaz seçimi taşınır.
export function reasonLink(k: string, devids: string[], t: T): string {
  const base = own(k) ? OWN[k] : UPLOAD_KINDS.has(k) ? "/uploads" : ACCOUNT_KINDS.has(k) ? "/accounts?tab=suspect" : "/anomalies";
  const [path, search] = base.split("?");
  const p = new URLSearchParams(search);
  if (path === "/anomalies") {
    p.set("range", "7d");
    p.set("q", kindTitle(k, t));
  }
  for (const d of devids) p.append("devid", d);
  const s = p.toString();
  return s ? `${path}?${s}` : path;
}

const DAY = 86_400_000;

// Son `days` gün; kaydı olmayan gün null. Son gün, sunucunun saat dilimi ileride olabileceği için kayıttan alınır.
export function fillHistory(list: Day[], days: number, today: string): { day: string; score: number | null }[] {
  const by = new Map(list.map((d) => [d.day, d.score]));
  const last = list.reduce((a, d) => (d.day > a ? d.day : a), today);
  const end = Date.parse(`${last}T00:00:00Z`);
  return Array.from({ length: days }, (_, i) => new Date(end - (days - 1 - i) * DAY).toISOString().slice(0, 10)).map((day) => ({ day, score: by.get(day) ?? null }));
}

// Yaklaşık bir hafta önceki puana göre fark: en az 5, en çok 10 gün önceki kayıt; yoksa null.
export function weekChange(list: Day[], score: number): number | null {
  if (list.length === 0) return null;
  const end = Date.parse(list[list.length - 1].day);
  const old = list.filter((d) => { const n = (end - Date.parse(d.day)) / DAY; return n >= 5 && n <= 10; });
  if (old.length === 0) return null;
  const near = old.reduce((a, b) => (Math.abs((end - Date.parse(b.day)) / DAY - 7) < Math.abs((end - Date.parse(a.day)) / DAY - 7) ? b : a));
  return score - near.score;
}
