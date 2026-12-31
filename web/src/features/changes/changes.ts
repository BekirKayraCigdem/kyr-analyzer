import { apiGet } from "../../api/client";
import type { TKey } from "../../i18n";
import { tr } from "../../i18n/tr";

export type Field = { key: string; old: string; new: string };
export const CATEGORIES = ["policy", "object", "network", "vpn", "admin", "security", "system", "commit", "ui"] as const;
export type Category = (typeof CATEGORIES)[number];
export type Change = {
  id: string; at: number; devid: string; vd: string; user: string; via: string; src: string;
  action: string; category: Category; path: string; obj: string; fields: Field[];
};
export type Totals = { count: number; users: number; policy: number; deleted: number };
export type ChangePage = { rows: Change[]; next: string; totals?: Totals; users?: string[] };
export type ChangeFilter = { user: string; category: string; action: string; q: string; path: string; obj: string };

export const EXPORT_LIMIT = 10_000;
export const ACTIONS = ["add", "edit", "delete"] as const;

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export const actionText = (a: string, t: T): string => (`changes.a.${a}` in tr ? t(`changes.a.${a}` as TKey) : a);

// Palo Alto yolunun sonunda nesne adı zaten vardır; FortiGate'te ayrı gelir.
export const target = (c: Change): string => (!c.obj || c.path.endsWith(` ${c.obj}`) ? c.path : `${c.path} ${c.obj}`);

export function fieldText(f: Field, t: T): string {
  const name = f.key ? `${f.key}: ` : "";
  if (f.new === "***") return name + t("changes.hidden");
  if (!f.old) return name + (f.new || t("changes.empty"));
  return `${name}${f.old} → ${f.new || t("changes.empty")}`;
}

export function fetchChanges(base: URLSearchParams, f: ChangeFilter, before: string, limit: number): Promise<ChangePage> {
  const p = new URLSearchParams(base);
  p.set("limit", String(limit));
  for (const [k, v] of Object.entries(f)) if (v.trim()) p.set(k, v.trim());
  if (before) p.set("before", before);
  return apiGet<{ data: ChangePage }>("/api/changes", p).then((r) => r.data);
}

export async function collectChanges(base: URLSearchParams, f: ChangeFilter): Promise<{ rows: Change[]; more: boolean }> {
  const rows: Change[] = [];
  let before = "";
  do {
    const p = await fetchChanges(base, f, before, 1000);
    rows.push(...p.rows);
    before = p.next;
  } while (before && rows.length < EXPORT_LIMIT);
  return { rows, more: !!before };
}
