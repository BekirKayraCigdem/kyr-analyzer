import type { Device } from "../../api/types";

export type Gap = { from: number; to: number; open: boolean };
export type DeviceHealth = { points: [number, number][]; errors: number; silent: number; gap_count: number; gaps: Gap[] };
export type HealthData = { from: number; to: number; step: number; min_gap: number; devices: Record<string, DeviceHealth> };
// points: [zaman, işlemci ort., işlemci en yüksek, bellek, oturum]
export type DevicePerf = { at: number; cpu: number; mem: number; sessions: number; boot: number; points: [number, number, number, number, number][] };
export type PerfData = { step: number; devices: Record<string, DevicePerf> };

const MAX_BUCKETS = 2000;

// Log gelmeyen kovalar 0 olur; ilk kova aralık başına, son kova sonuna (ya da şu ana) uzanır.
export function flowRows(h: DeviceHealth, d: HealthData, now: number): { t: number; logs: number }[] {
  const at = new Map(h.points);
  const start = Math.floor(d.from / d.step) * d.step;
  const end = Math.min(d.to, now);
  if (d.step <= 0 || (end - start) / d.step > MAX_BUCKETS) return h.points.map(([t, logs]) => ({ t, logs }));
  const out = [];
  for (let t = start; t < end; t += d.step) out.push({ t, logs: at.get(t) ?? 0 });
  return out;
}

export type PerfRow = { t: number; cpu: number | null; peak: number | null; mem: number | null; sessions: number | null };

// Örnekler arası uzun boşlukta çizgi kopar: gelmeyen değer varmış gibi gösterilmez.
export function perfRows(p: DevicePerf, step: number): PerfRow[] {
  const out: PerfRow[] = [];
  let prev = 0;
  for (const [t, cpu, peak, mem, sessions] of p.points) {
    if (prev && t - prev > step * 3) out.push({ t: prev + step, cpu: null, peak: null, mem: null, sessions: null });
    out.push({ t, cpu, peak, mem, sessions });
    prev = t;
  }
  return out;
}

// Kesintisi olan cihaz üstte, engelli olan altta; eşitlikte ad sırası.
export function sortDevices(rows: Device[], health: Record<string, DeviceHealth> | undefined): Device[] {
  const rank = (d: Device) => (d.status === "blocked" ? -1 : (health?.[d.devid]?.silent ?? 0));
  return [...rows].sort((a, b) => rank(b) - rank(a) || (a.devname || a.devid).localeCompare(b.devname || b.devid));
}

export const usageTone = (v: number) => (v >= 90 ? "text-danger-text" : v >= 75 ? "text-warning-text" : "");
