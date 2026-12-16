import { useMemo } from "react";
import type { SeriesPoint } from "../../api/types";
import { Chart, type ChartColors } from "../../components/Chart";
import { useT } from "../../i18n";
import { formatTime } from "../../lib/format";
import { Box } from "../../components/Box";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { buildSeries } from "../../lib/series";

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
