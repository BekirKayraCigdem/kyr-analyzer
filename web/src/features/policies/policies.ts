import type { TKey } from "../../i18n";
import { formatInt } from "../../lib/format";

export type Finding = "unused" | "broad" | "low";
export type Policy = {
  devid: string; vd: string; key: string; id: number; name: string; finding: Finding | "";
  sessions: number; blocked: number; bytes: number; days: number; srcs: number; dsts: number; ports: number;
  services: string[]; srcifs: string[]; dstifs: string[];
  first: number; last: number; idle: number; done: number; done_by: string;
};
export type PolicyDevice = { devid: string; since: number; last: number; days: number };
export type Policies = { days: number; devices: PolicyDevice[]; policies: Policy[] };

export const PERIODS = [30, 60, 90, 180, 365] as const;
export const TABS = ["unused", "broad", "low", "all", "done"] as const;
export type Tab = (typeof TABS)[number];
const DAY = 86_400_000;
export const USAGE_DAYS = 7;

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export const inTab = (p: Policy, tab: Tab): boolean => (tab === "all" ? true : tab === "done" ? p.done > 0 : p.finding === tab && !p.done);

export const policyTitle = (p: Policy, t: T): string => p.name || t("policies.noName", { id: p.key });

export function matches(p: Policy, q: string, device: string): boolean {
  const n = q.trim().toLowerCase();
  return n === "" || String(p.id) === n || [p.name, p.key, device, ...p.services].some((v) => v.toLowerCase().includes(n));
}

// En önemli olan üstte: en uzun süredir duran, en çok porta açılan, en az kullanılan; kalanlar oturuma göre.
export function sortFor(list: Policy[], tab: Tab): Policy[] {
  const by: Record<Tab, (a: Policy, b: Policy) => number> = {
    unused: (a, b) => b.idle - a.idle,
    broad: (a, b) => b.ports - a.ports,
    low: (a, b) => a.sessions - b.sessions,
    all: (a, b) => b.sessions - a.sessions,
    done: (a, b) => b.done - a.done,
  };
  return [...list].sort((a, b) => by[tab](a, b) || a.id - b.id || a.key.localeCompare(b.key));
}

export function why(p: Policy, t: T): string {
  if (p.finding === "unused") return t("policies.why.unused", { n: formatInt(p.idle) });
  if (p.finding === "broad") return t("policies.why.broad", { dsts: formatInt(p.dsts), ports: formatInt(p.ports) });
  if (p.finding === "low") return t("policies.why.low", { n: formatInt(p.sessions), days: formatInt(p.days) });
  if (p.sessions === 0) return t("policies.why.securityOnly");
  return p.blocked === p.sessions ? t("policies.why.blocks") : "";
}

// Kuralın son bir yıldaki değişiklikleri. Palo Alto'da nesne adı yolun içindedir, metin olarak aranır.
export function changesParams(p: Policy, now: number): URLSearchParams {
  const q = new URLSearchParams({ from: String(now - 365 * DAY), to: String(now), devid: p.devid });
  if (!p.id) q.set("q", p.name);
  else {
    q.set("path", p.key.includes(":") ? `firewall.${p.key.split(":")[0]}` : "firewall.policy");
    q.set("obj", String(p.id));
  }
  return q;
}

// Kuralın son kullanıldığı haftanın ham logları. Palo Alto'da numara yoktur, ad süzülür.
export function usageParams(p: Policy): URLSearchParams {
  const q = new URLSearchParams({ from: String(p.last - USAGE_DAYS * DAY), to: String(p.last + 1000), devid: p.devid });
  q.append("f", p.id ? `policyid:${p.id}` : `policyname:${p.name}`);
  return q;
}
