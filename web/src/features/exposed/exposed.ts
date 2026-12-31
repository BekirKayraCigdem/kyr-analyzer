import type { TKey } from "../../i18n";

export type Group = "" | "remote" | "files" | "db";
export type Service = {
  devid: string; vd: string; local: boolean; ip: string; port: number; proto: string; ports: number; public: string[];
  services: string[]; apps: string[]; policies: { id: number; name: string }[]; countries: string[];
  sessions: number; answered: number; bytes: number; srcs: number; attacks: number; attacks_passed: number; signatures: string[];
  group: Group; risk: "high" | "medium" | "low"; new: boolean; first: number; last: number;
};
export type Exposed = { days: number; services: Service[] };

export const PERIODS = [7, 30, 90] as const;
export const TABS = ["all", "risky", "new", "attacked", "own"] as const;
export type Tab = (typeof TABS)[number];
const DAY = 86_400_000;
export const DETAIL_DAYS = 7;

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export const keyOf = (s: Service): string => [s.devid, s.vd, s.local, s.ip, s.port, s.proto, s.ports].join("|");

export const inTab = (s: Service, tab: Tab): boolean =>
  tab === "all" || (tab === "risky" ? s.risk === "high" : tab === "new" ? s.new : tab === "attacked" ? s.attacks > 0 : s.local);

const hostPort = (ip: string, port: number): string => (ip.includes(":") ? `[${ip}]:${port}` : `${ip}:${port}`);

// Yönlendirme yoksa dış adres sunucunun kendisidir, ikinci kez yazılmaz.
export const outside = (s: Service): string[] => s.public.filter((p) => p !== hostPort(s.ip, s.port));

export const portText = (s: Service, t: T): string => (s.ports > 1 ? t("exposed.manyPorts", { n: s.ports }) : `${s.port}/${s.proto}`);

// FortiGate servis adını, Palo Alto uygulamayı yazar; ikisi de yoksa bağlantı noktası yeter.
export const serviceText = (s: Service): string => s.services.find((x) => !/^(tcp|udp)\//i.test(x)) ?? s.apps[0] ?? "";

const RANK = { high: 0, medium: 1, low: 2 };
export const sorted = (l: Service[]): Service[] =>
  [...l].sort((a, b) => RANK[a.risk] - RANK[b.risk] || Number(b.new) - Number(a.new) || Number(b.answered > 0) - Number(a.answered > 0) || b.attacks - a.attacks || b.sessions - a.sessions || a.ip.localeCompare(b.ip) || a.port - b.port);

export function matches(s: Service, q: string, names: string[]): boolean {
  const n = q.trim().toLowerCase();
  return n === "" || String(s.port) === n || [s.ip, ...s.public, ...s.services, ...s.apps, ...s.policies.map((p) => p.name), ...names].some((v) => v.toLowerCase().includes(n));
}

export function reasons(s: Service, t: T): string[] {
  const out: string[] = [];
  if (s.group) out.push(t(`exposed.g.${s.group}`));
  if (s.attacks_passed > 0) out.push(t("exposed.r.passed"));
  else if (s.attacks > 0) out.push(t("exposed.r.attacked"));
  return out;
}

// Servisin son görüldüğü haftanın ham logları; hedef NAT varsa log dış adresi taşır.
export function logParams(s: Service): URLSearchParams {
  const q = new URLSearchParams({ from: String(s.last - DETAIL_DAYS * DAY), to: String(s.last + 1000), devid: s.devid });
  const at = (s.public.length ? s.public : [s.ports > 1 ? s.ip : hostPort(s.ip, s.port)]).map((p) => {
    const m = /^\[?(.*?)\]?:(\d+)$/.exec(p);
    return s.ports > 1 || !m ? { ip: p, port: "" } : { ip: m[1], port: m[2] };
  });
  for (const ip of new Set(at.map((x) => x.ip))) q.append("f", `dstip:${ip}`);
  for (const port of new Set(at.map((x) => x.port))) if (port) q.append("f", `dstport:${port}`);
  q.append("f", "type:traffic");
  return q;
}

// Servise izin veren kuralın son bir yıldaki değişiklikleri; Palo Alto'da numara yoktur, ad aranır.
export function ruleChanges(s: Service, p: { id: number; name: string }, now: number): string {
  const q = new URLSearchParams({ from: String(now - 365 * DAY), to: String(now), devid: s.devid });
  if (p.id) {
    q.set("path", "firewall.policy");
    q.set("obj", String(p.id));
  } else q.set("q", p.name);
  return `/changes?${q.toString()}`;
}
