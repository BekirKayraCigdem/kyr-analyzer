import { useMemo } from "react";
import type { SeriesPoint } from "../../api/types";
import { Chart, type ChartColors } from "../../components/Chart";
import { useT } from "../../i18n";
import { formatTime } from "../../lib/format";
import { Box } from "../../components/Box";
import { useOverviewQuery } from "../../components/useOverviewQuery";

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

const NO_POINTS: SeriesPoint[] = [];

function colorFor(action: string, c: ChartColors): string {
  if (action === "accept") return c.accent;
  if (action === "deny" || action === "block" || action === "drop") return c.danger;
  return c.neutral;
}

export function EventsChart({ title }: { title?: string }) {
  const { t, lang } = useT();
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { group: "action" });
  const points = q.data?.data ?? NO_POINTS;
  const meta = q.data?.meta;
  const step = meta?.step;
  const span = meta ? meta.to - meta.from : undefined;
  const option = useMemo(() => {
    const { times, series } = buildSeries(points, meta);
    return (c: ChartColors) => ({
      animation: false,
      grid: { left: 48, right: 16, top: 32, bottom: 28 },
      legend: { top: 0, textStyle: { color: c.muted } },
      tooltip: { trigger: "axis" },
      xAxis: {
        type: "category",
        data: times.map((t) => formatTime(t, step, span)),
        axisLabel: { color: c.muted },
        axisLine: { lineStyle: { color: c.border } },
      },
      yAxis: { type: "value", axisLabel: { color: c.muted }, splitLine: { lineStyle: { color: c.border } } },
      series: series.map((s) => ({
        ...s,
        type: "line",
        showSymbol: false,
        lineStyle: { width: 1.5, color: colorFor(s.name, c) },
        itemStyle: { color: colorFor(s.name, c) },
      })),
    });
  }, [points, meta, step, span, lang]); // lang: eksen tarih biçimi dile bağlı

  return (
    <Box title={title ?? t("ov.def.events")} testId="events-chart" isLoading={q.isLoading} error={q.error} empty={points.length === 0}>
      <Chart option={option} />
    </Box>
  );
}
