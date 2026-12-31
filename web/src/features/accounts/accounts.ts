import type { TKey } from "../../i18n";
import type { Anomaly } from "../anomalies/anomaly";

export type Kind = "vpn" | "admin";
export type Account = {
  user: string; name: string; kinds: Kind[]; devids: string[]; countries: string[]; ok: number; days: number; srcs: number;
  fail: number; fail_srcs: number; last: number; last_src: string; last_cc: string; score: number; anomalies: Anomaly[];
};
export type Accounts = { days: number; accounts: Account[] };
export type Login = { devid: string; kind: Kind; src: string; cc: string; ok: number; fail: number; at: number };
export type Logins = { logins: Login[]; hours: number[]; limit: number };

export const TABS = ["all", "suspect", "abroad", "tried", "admin"] as const;
export type Tab = (typeof TABS)[number];

// Birden çok ülke tek başına kötü değildir; ayrı sekmede gösterilir, puana girmez.
export const inTab = (a: Account, tab: Tab): boolean =>
  tab === "all" || (tab === "suspect" ? a.anomalies.length > 0 : tab === "abroad" ? a.countries.length > 1 : tab === "tried" ? a.fail > 0 : a.kinds.includes("admin"));

export function matches(a: Account, q: string, extra: string[]): boolean {
  const n = q.trim().toLowerCase();
  return n === "" || [a.user, a.name, a.last_src, ...extra].some((v) => v.toLowerCase().includes(n));
}

export type Level = "high" | "medium" | "low" | "none";
export const levelOf = (score: number): Level => (score >= 60 ? "high" : score >= 30 ? "medium" : score > 0 ? "low" : "none");
export const levelKey = (l: Level): TKey => `accounts.level.${l}`;

export function accountLogs(user: string, days: number, now: number): string {
  const p = new URLSearchParams({ from: String(now - days * 86_400_000), to: String(now), q: user });
  return `/logs?${p.toString()}`;
}
