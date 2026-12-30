export type VpnSession = {
  devid: string; type: string; user: string; name: string; tunnel: string; remote: string; cc: string; inner: string; reason: string;
  status: "active" | "closed" | "unknown"; start: number; end: number; duration: number; bytes: number;
};
export type VpnSessions = { active: number; count: number; users: number; bytes: number; sessions: VpnSession[]; truncated: boolean };
export type VpnFail = { key: string; name?: string; cc?: string; count: number; other: number; last: number };
export type VpnFails = {
  count: number; users: number; ips: number; from: number; to: number; step: number;
  series: [number, number][]; by_user: VpnFail[]; by_ip: VpnFail[]; by_country: VpnFail[];
};

const TYPES: Record<string, string> = { "ssl-tunnel": "SSL VPN", "ssl-web": "SSL VPN (web)", ipsec: "IPsec", sslvpn: "SSL VPN", ssl: "SSL VPN", globalprotect: "GlobalProtect" };
export const typeName = (v: string) => TYPES[v] ?? v;

export function matches(s: VpnSession, q: string, device: string): boolean {
  const n = q.trim().toLowerCase();
  return n === "" || [s.user, s.name, s.remote, s.inner, s.tunnel, device].some((v) => v.toLowerCase().includes(n));
}

export type Tunnel = { id: string; last: VpnSession; drops: number };

// Kullanıcısız oturumlar siteler arası tüneldir: tünel başına son durum ve aralıktaki kopma sayısı.
export function tunnels(list: VpnSession[], from: number): Tunnel[] {
  const by = new Map<string, Tunnel>();
  for (const s of list) {
    if (s.user) continue;
    const id = `${s.devid}|${s.tunnel || s.remote}`;
    const t = by.get(id) ?? { id, last: s, drops: 0 };
    if (s.status === "closed" && s.end >= from) t.drops++;
    if ((s.status === "active" && t.last.status !== "active") || (s.status === t.last.status && s.end > t.last.end) || (t.last.status !== "active" && s.end > t.last.end)) t.last = s;
    by.set(id, t);
  }
  const rank = (t: Tunnel) => (t.last.status === "active" ? 1 : 0);
  return [...by.values()].sort((a, b) => rank(a) - rank(b) || b.drops - a.drops || a.id.localeCompare(b.id));
}

// Deneme olmayan kovalar 0 olur.
export function failSeries(f: VpnFails, now: number): number[] {
  const at = new Map(f.series);
  const out: number[] = [];
  const end = Math.min(f.to, now);
  if (f.step <= 0 || (end - f.from) / f.step > 2000) return f.series.map((x) => x[1]);
  for (let t = Math.floor(f.from / f.step) * f.step; t < end; t += f.step) out.push(at.get(t) ?? 0);
  return out;
}
