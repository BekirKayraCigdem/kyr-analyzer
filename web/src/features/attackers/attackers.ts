import type { TKey } from "../../i18n";
import type { Anomaly } from "../anomalies/anomaly";

export type Method = "exploit" | "password" | "scan" | "probe";
export type Reach = "login" | "passed" | "service" | "";
export type Level = "high" | "medium" | "low";
export type Attacker = {
  ip: string; net: string; cc: string; asn: number; org: string; devids: string[]; level: Level; methods: Method[]; reach: Reach; banned: boolean; lists: string[];
  denied: number; attacks: number; passed: number; fails: number; answered: number; taken: number; ports: number[]; open_ports: number[]; targets: number;
  users: string[]; signatures: string[]; days: number; first: number; last: number; anomalies: Anomaly[];
};
export type Attackers = { days: number; attackers: Attacker[]; counts: Record<Exclude<Tab, "all"> | "banned" | "nets", number>; total: number; more: boolean; skipped: number };
export type Day = { day: number; denied: number; attacks: number; passed: number; answered: number };
export type Target = { ip: string; port: number; proto: string; service: string; denied: number; answered: number; last: number };
export type Sig = { name: string; severity: string; count: number; passed: number };
export type Login = { kind: "vpn" | "admin"; user: string; fail: number; ok: number; real: boolean; last: number };
export type Detail = { daily: Day[]; targets: Target[]; signatures: Sig[]; logins: Login[] };

export const TABS = ["all", "in", "exploit", "password", "scan"] as const;
export type Tab = (typeof TABS)[number];
export const PAGE = 100;
export const PORT_LIMIT = 100; // sunucu adres başına en çok bu kadar port ve hedef sayar

// "Ulaşan": girişi başaran, saldırısı engellenmeyen ya da açık bir servisten yanıt alan.
export const inTab = (a: Attacker, tab: Tab): boolean =>
  tab === "all" || (tab === "in" ? a.reach !== "" : tab === "scan" ? a.methods.includes("scan") || a.methods.includes("probe") : a.methods.includes(tab));

// Yalnız parola denemiş adresin engellenen bağlantısı yoktur; girişi başaramamıştır.
export const reachKey = (reach: Reach, methods: Method[]): TKey => (reach ? `attackers.reach.${reach}` : methods.every((m) => m === "password") ? "attackers.reach.noLogin" : "attackers.reach.none");

export const tries = (a: Attacker): number => a.denied + a.attacks + a.fails;
export const levelKey = (l: Level): TKey => `accounts.level.${l}`;

export function matches(a: Attacker, q: string, extra: string[]): boolean {
  const n = q.trim().toLowerCase();
  return n === "" || a.net === n || a.ports.some((p) => String(p) === n) || [a.ip, a.org, ...a.users, ...a.signatures, ...a.lists, ...extra].some((v) => v.toLowerCase().includes(n));
}

const RANK: Record<Level, number> = { high: 2, medium: 1, low: 0 };
const REACH: Reach[] = ["login", "passed", "service"];
export type Net = { net: string; cc: string; org: string; list: Attacker[]; level: Level; reach: Reach; methods: Method[]; tries: number; banned: number; last: number };

// Aynı ağdan gelen saldırganlar tek satırda toplanır; en ağır ve en kalabalık ağ üsttedir.
export function byNet(list: Attacker[]): Net[] {
  const m = new Map<string, Attacker[]>();
  for (const a of list) m.set(a.net, [...(m.get(a.net) ?? []), a]);
  return [...m]
    .map(([net, l]) => ({
      net, list: l, cc: l[0].cc, org: l.find((a) => a.org)?.org ?? "",
      level: l.reduce<Level>((x, a) => (RANK[a.level] > RANK[x] ? a.level : x), "low"),
      reach: REACH.find((r) => l.some((a) => a.reach === r)) ?? "",
      methods: [...new Set(l.flatMap((a) => a.methods))],
      tries: l.reduce((n, a) => n + tries(a), 0), banned: l.filter((a) => a.banned).length, last: Math.max(...l.map((a) => a.last)),
    }))
    .sort((a, b) => RANK[b.level] - RANK[a.level] || b.list.length - a.list.length || b.tries - a.tries);
}

const DAY = 86_400_000;
// Kayıt olmayan günler boş çubuk olarak durur; günler UTC'dir.
export function fillDays(list: Day[], days: number, now: number): Day[] {
  const by = new Map(list.map((d) => [d.day, d]));
  const end = Math.floor(now / DAY) * DAY;
  return Array.from({ length: days }, (_, i) => end - (days - 1 - i) * DAY).map((day) => by.get(day) ?? { day, denied: 0, attacks: 0, passed: 0, answered: 0 });
}

export function portText(ports: number[]): string {
  return ports.length > 5 ? `${ports.slice(0, 5).join(", ")} …` : ports.join(", ");
}

export function attackerLogs(ip: string, last: number): string {
  const q = new URLSearchParams({ from: String(last - 3 * DAY), to: String(last + 1000), f: `srcip:${ip}` });
  return `/logs?${q.toString()}`;
}
