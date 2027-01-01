import type { TKey } from "../../i18n";
import { kindTitle } from "../anomalies/anomaly";
import { typeKey, type Incident } from "../incidents/incident";

export type Level = "high" | "medium" | "low";
export type Reason = { type: "incident" | "anomaly" | "exposed" | "threats"; key: string; severity: string; count: number; points: number; past: boolean };
export type Service = { port: number; proto: string; ports: number; service: string; risk: Level; answered: boolean; last: number };
export type Finding = { kind: string; severity: string; status: string; count: number; last: number };
export type RiskHost = {
  ip: string; name: string; users: string[]; devids: string[]; score: number; level: Level; reasons: Reason[]; incidents: Incident[]; anomalies: Finding[]; services: Service[];
  attacks: number; passed: number; handled: number; sent: number; prev: number; last: number;
};
export type RiskHosts = { days: number; hosts: RiskHost[]; total: number; counts: { high: number; medium: number; incident: number; exposed: number }; has_prev: boolean };

export const TABS = ["all", "high", "medium", "incident", "exposed"] as const;
export type Tab = (typeof TABS)[number];
export const PAGE = 100;

export const inTab = (h: RiskHost, tab: Tab): boolean =>
  tab === "all" || (tab === "incident" ? h.incidents.length > 0 : tab === "exposed" ? h.services.length > 0 : h.level === tab);

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export function reasonText(r: Reason, h: RiskHost, t: T): string {
  switch (r.type) {
    case "incident": {
      const x = h.incidents.find((i) => i.id === r.key);
      return x ? `${t("inc.title", { n: x.number })}: ${t(typeKey(x.type))}` : t("hostrisk.by.incident");
    }
    case "anomaly":
      return `${kindTitle(r.key, t)}${r.count > 1 ? ` (${r.count})` : ""}${r.past ? ` · ${t("hostrisk.past")}` : ""}`;
    case "exposed":
      return t("hostrisk.by.exposed", { n: r.count });
  }
  return t(r.key === "passed" ? "hostrisk.by.passed" : "hostrisk.by.threats", { n: r.count });
}

export function matches(h: RiskHost, q: string, extra: string[]): boolean {
  const n = q.trim().toLowerCase();
  return n === "" || [h.ip, h.name, ...h.users, ...extra].some((v) => v.toLowerCase().includes(n));
}

const DAY = 86_400_000;
export function hostLogs(ip: string, last: number, side: "srcip" | "dstip"): string {
  const q = new URLSearchParams({ from: String(last - 3 * DAY), to: String(last + 1000), f: `${side}:${ip}` });
  return `/logs?${q.toString()}`;
}
