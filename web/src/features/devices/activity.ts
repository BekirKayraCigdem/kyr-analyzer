import type { Device, SeriesPoint } from "../../api/types";
import type { TrackerBlock } from "../../components/ui/viz/Tracker";

export const HOURS = 24;
const HOUR_MS = 3_600_000;

// Geçerli saatin başı (epoch ms); izleyicinin son kovası bu saattir.
export const hourStartOf = (now: number) => Math.floor(now / HOUR_MS) * HOUR_MS;

// API adımı aralığa göre seçilir (24 saatte 5 dk); noktalar istemcide 24 saatlik kovaya toplanır.
// Sonuç: devid -> HOURS uzunlukta log sayıları (index 0 en eski, HOURS-1 geçerli saat).
export function bucketActivity(points: SeriesPoint[], endHour: number): Map<string, number[]> {
  const out = new Map<string, number[]>();
  for (const p of points) {
    const idx = HOURS - 1 - (endHour - Math.floor(p.t / HOUR_MS) * HOUR_MS) / HOUR_MS;
    if (idx < 0 || idx >= HOURS) continue;
    let arr = out.get(p.key);
    if (!arr) {
      arr = new Array<number>(HOURS).fill(0);
      out.set(p.key, arr);
    }
    arr[idx] += p.logs;
  }
  return out;
}

type Fmt = (key: "devices.track.tip" | "devices.track.none" | "devices.track.before", vars: { time: string; n?: string }) => string;

// Renk: log var -> yeşil; kayıt öncesi ve engelli cihazda boşluk -> nötr; etkin cihazda boş saat -> kırmızı.
export function trackerBlocks(d: Device, counts: number[] | undefined, endHour: number, label: (hourStart: number) => string, fmt: Fmt, formatN: (n: number) => string): TrackerBlock[] {
  return Array.from({ length: HOURS }, (_, i) => {
    const start = endHour - (HOURS - 1 - i) * HOUR_MS;
    const time = label(start);
    const n = counts?.[i] ?? 0;
    if (n > 0) return { tooltip: fmt("devices.track.tip", { time, n: formatN(n) }), color: "bg-success" };
    if (start + HOUR_MS <= d.first_seen) return { tooltip: fmt("devices.track.before", { time }), color: "bg-border" };
    return { tooltip: fmt("devices.track.none", { time }), color: d.status === "blocked" ? "bg-border" : "bg-danger/60" };
  });
}
