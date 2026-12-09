import { useMemo } from "react";
import type { SeriesPoint } from "../../api/types";
import { Chart, type ChartColors } from "../../components/Chart";
import { formatTime } from "../../lib/format";
import { Box } from "./Box";
import { useOverviewQuery } from "./useOverviewQuery";

// Düz {t,key,logs} listesini key başına bir seriye çevirir; eksik zamanlar 0 olur.
export function buildSeries(points: SeriesPoint[]) {
  const times = [...new Set(points.map((p) => p.t))].sort((a, b) => a - b);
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

function colorFor(action: string, c: ChartColors): string {
  if (action === "accept") return c.accent;
  if (action === "deny" || action === "block" || action === "drop") return c.danger;
  return c.neutral;
}

export function EventsChart() {
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { group: "action" });
  const points = q.data?.data ?? [];
  const step = q.data?.meta.step;
  const option = useMemo(() => {
    const { times, series } = buildSeries(points);
    return (c: ChartColors) => ({
      animation: false,
      grid: { left: 48, right: 16, top: 32, bottom: 28 },
      legend: { top: 0, textStyle: { color: c.muted } },
      tooltip: { trigger: "axis" },
      xAxis: {
        type: "category",
        data: times.map((t) => formatTime(t, step)),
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
  }, [points, step]);

  return (
    <Box title="Olaylar" testId="events-chart" isLoading={q.isLoading} error={q.error} empty={points.length === 0}>
      <Chart option={option} />
    </Box>
  );
}
