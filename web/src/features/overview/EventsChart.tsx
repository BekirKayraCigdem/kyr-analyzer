import { useMemo } from "react";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip as RTooltip, XAxis, YAxis } from "recharts";
import type { SeriesPoint } from "../../api/types";
import { Panel } from "../../components/Panel";
import { useT } from "../../i18n";
import { formatDateTime, formatInt, formatTime } from "../../lib/format";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { buildSeries } from "../../lib/series";
import { actionColor } from "./ActionBreakdown";

const NO_POINTS: SeriesPoint[] = [];

type Row = { t: number } & Record<string, number>;

function ChartTooltip({ active, payload, label }: { active?: boolean; payload?: { dataKey: string; value: number; color: string; name: string }[]; label?: number }) {
  if (!active || !payload?.length || label === undefined) return null;
  return (
    <div className="rounded-control border border-border bg-surface-2 px-3 py-2 text-xs text-fg">
      <div className="num mb-1 text-muted">{formatDateTime(label)}</div>
      {payload.map((p) => (
        <div key={p.dataKey} className="flex items-center justify-between gap-4">
          <span className="flex items-center gap-1.5">
            <span aria-hidden="true" className="h-2 w-2 rounded-full" style={{ background: p.color }} />
            {p.name}
          </span>
          <span className="num font-medium">{formatInt(p.value)}</span>
        </div>
      ))}
    </div>
  );
}

export function EventsChart({ title }: { title?: string }) {
  const { t } = useT();
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { group: "action" });
  const points = q.data?.data ?? NO_POINTS;
  const meta = q.data?.meta;
  const step = meta?.step;
  const span = meta ? meta.to - meta.from : undefined;
  const { rows, names } = useMemo(() => {
    const { times, series } = buildSeries(points, meta);
    const rows: Row[] = times.map((tm, i) => {
      const r: Row = { t: tm };
      for (const s of series) r[s.name] = s.data[i];
      return r;
    });
    return { rows, names: series.map((s) => s.name) };
  }, [points, meta]);
  const heading = title ?? t("ov.def.events");
  return (
    <Panel
      title={heading}
      testId="events-chart"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      empty={points.length === 0}
      aside={
        <ul className="m-0 flex list-none flex-wrap items-center gap-3 p-0 text-xs text-muted" aria-hidden="true">
          {names.map((n, i) => (
            <li key={n} className="flex items-center gap-1.5">
              <span className="h-2 w-2 rounded-full" style={{ background: actionColor(n, i) }} />
              {n || "—"}
            </li>
          ))}
        </ul>
      }
    >
      <div role="img" aria-label={heading} data-testid="events-area" className="h-[260px] w-full min-w-0 text-xs">
        <ResponsiveContainer width="100%" height="100%" initialDimension={{ width: 640, height: 260 }}>
          <AreaChart data={rows} margin={{ top: 8, right: 8, bottom: 0, left: 0 }}>
            <CartesianGrid stroke="var(--border)" vertical={false} />
            <XAxis
              dataKey="t"
              type="number"
              scale="time"
              domain={["dataMin", "dataMax"]}
              tickFormatter={(v: number) => formatTime(v, step, span)}
              stroke="var(--text-muted)"
              tickLine={false}
              axisLine={{ stroke: "var(--border)" }}
              minTickGap={32}
            />
            <YAxis stroke="var(--text-muted)" tickLine={false} axisLine={false} width={44} tickFormatter={(v: number) => formatInt(v)} />
            <RTooltip content={<ChartTooltip />} cursor={{ stroke: "var(--border)" }} isAnimationActive={false} />
            {names.map((n, i) => (
              <Area
                key={n}
                type="monotone"
                dataKey={n}
                name={n || "—"}
                stroke={actionColor(n, i)}
                fill={actionColor(n, i)}
                fillOpacity={0.1}
                strokeWidth={1.5}
                dot={false}
                isAnimationActive={false}
              />
            ))}
          </AreaChart>
        </ResponsiveContainer>
      </div>
    </Panel>
  );
}
