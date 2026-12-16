import type { SeriesPoint } from "../api/types";

// Grafik veri yardımcıları. Bu dosya echarts/recharts içe aktarmaz: Dashboard parçası ECharts çekmesin.

// Engellenen eylemler: backend KPI'si ile BİREBİR aynı olmalı
// (backend/internal/store/reader.go: blockedActions). Birini değiştirirseniz ötekini de değiştirin.
export const BLOCKED_ACTIONS: ReadonlySet<string> = new Set(["deny", "blocked", "dropped", "reset", "reject"]);

const MAX_BUCKETS = 2000;

// Düz {t,key,logs} listesini key başına bir seriye çevirir. meta verilirse zaman ızgarası
// (from'u step'e hizalayıp to'ya kadar, UTC epoch) boş kovalarla 0 doldurulur;
// kova sayısı MAX_BUCKETS'i aşarsa yalnız veri olan zamanlar kullanılır.
export function buildSeries(points: SeriesPoint[], meta?: { from: number; to: number; step: number }) {
  const set = new Set(points.map((p) => p.t));
  if (meta && meta.step > 0 && meta.to >= meta.from) {
    const start = Math.floor(meta.from / meta.step) * meta.step;
    if ((meta.to - start) / meta.step + 1 <= MAX_BUCKETS) {
      for (let t = start; t < meta.to; t += meta.step) set.add(t);
    }
  }
  const times = [...set].sort((a, b) => a - b);
  const idx = new Map(times.map((t, i) => [t, i]));
  const byKey = new Map<string, number[]>();
  for (const p of points) {
    let arr = byKey.get(p.key);
    if (!arr) byKey.set(p.key, (arr = times.map(() => 0)));
    arr[idx.get(p.t)!] += p.logs;
  }
  const series = [...byKey].map(([name, data]) => ({ name, data }));
  return { times, series };
}
