import type { TKey } from "../../i18n";
import { formatPercent } from "../../lib/format";
import type { Anomaly } from "../anomalies/anomaly";

export type Channel = "storage" | "transfer" | "mail" | "p2p" | "tunnel" | "remote" | "web" | "other";
export type Named = { name: Channel; bytes: number };
export type Day = { day: number; bytes: number };
export type Host = {
  ip: string; name: string; users: string[]; devids: string[]; bytes: number; prev: number; rcvd: number; days: number; dests: number;
  channels: Named[]; top_dest: string; last: number; anomalies: Anomaly[];
};
export type Dest = { key: string; org: string; ips: string[]; countries: string[]; apps: string[]; channels: Named[]; bytes: number; prev: number; hosts: number; new: boolean; first: number; last: number };
export type Uploads = { days: number; total: number; prev: number; has_prev: boolean; host_count: number; daily: Day[]; channels: Named[]; hosts: Host[]; dests: Dest[] };
export type Detail = { daily: Day[]; dests: Dest[] };
export type FileEvent = {
  ts: number; devid: string; ip: string; name: string; user: string; dst: string; org: string; cc: string; host: string; app: string;
  file: string; type: string; size: number; source: "dlp" | "file-filter" | "app-ctrl"; rule: string; blocked: boolean;
};
export type Files = { files: FileEvent[]; limit: number };

export const TABS = ["hosts", "dests", "files"] as const;
export type Tab = (typeof TABS)[number];
export const channelKey = (c: Channel): TKey => `uploads.ch.${c}`;

// Verinin kurum dışında kalmasına en elverişli yollar; listede vurgulanır.
const RISKY = new Set<Channel>(["storage", "transfer", "p2p", "tunnel", "remote"]);
export const isRisky = (c: Channel): boolean => RISKY.has(c);

const DAY = 86_400_000;

// Kaydı olmayan günler sıfır olarak eklenir; günler UTC'dir.
export function fillDays(list: Day[], days: number, now: number): Day[] {
  const by = new Map(list.map((d) => [d.day, d.bytes]));
  const end = Math.floor(now / DAY) * DAY;
  return Array.from({ length: days }, (_, i) => end - (days - 1 - i) * DAY).map((day) => ({ day, bytes: by.get(day) ?? 0 }));
}

// Önceki döneme göre değişim; önceki dönem kayıtlı değilse ya da gönderim yoksa null.
export function change(bytes: number, prev: number, hasPrev: boolean): { text: string; up: boolean } | null {
  if (!hasPrev || prev <= 0) return null;
  const r = bytes / prev;
  if (r >= 1000) return null; // önceki dönem yok denecek kadar azdı
  if (r >= 10) return { text: `×${Math.round(r)}`, up: true };
  const p = Math.round((r - 1) * 100);
  return { text: `${p > 0 ? "+" : p < 0 ? "−" : ""}${formatPercent(Math.abs(p))}`, up: p > 0 };
}

export const has = (q: string, values: string[]): boolean => {
  const n = q.trim().toLowerCase();
  return n === "" || values.some((v) => v.toLowerCase().includes(n));
};

export function uploadLogs(ip: string, days: number, now: number): string {
  const p = new URLSearchParams({ from: String(now - days * DAY), to: String(now), tab: "traffic" });
  p.append("f", `srcip:${ip}`);
  return `/logs?${p.toString()}`;
}
