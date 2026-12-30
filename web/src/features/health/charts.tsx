import type { ReactElement } from "react";
import { Area, AreaChart, CartesianGrid, Line, LineChart, ReferenceArea, ResponsiveContainer, Tooltip as RTooltip, XAxis, YAxis } from "recharts";
import { useT } from "../../i18n";
import { formatDateTime, formatInt, formatPercent, formatTick, formatTime } from "../../lib/format";
import { perfRows, type DevicePerf, type Gap } from "./health";

type Range = { from: number; to: number };
type TipItem = { dataKey: string; value: number | null; color: string; name: string };

function Tip({ active, payload, label, fmt }: { active?: boolean; payload?: TipItem[]; label?: number; fmt: (v: number) => string }) {
  const items = payload?.filter((p) => p.value !== null) ?? [];
  if (!active || items.length === 0 || label === undefined) return null;
  return (
    <div className="rounded-control border border-border bg-surface-2 px-3 py-2 text-xs text-fg">
      <div className="num mb-1 text-muted">{formatDateTime(label)}</div>
      {items.map((p) => (
        <div key={p.dataKey} className="flex items-center justify-between gap-4">
          <span className="flex items-center gap-1.5">
            <span aria-hidden="true" className="h-2 w-2 rounded-full" style={{ background: p.color }} />
            {p.name}
          </span>
          <span className="num font-medium">{fmt(p.value!)}</span>
        </div>
      ))}
    </div>
  );
}

function Frame({ label, height, children }: { label: string; height: number; children: ReactElement }) {
  return (
    <div role="img" aria-label={label} className="w-full min-w-0 text-xs" style={{ height }}>
      <ResponsiveContainer width="100%" height="100%" initialDimension={{ width: 640, height }}>
        {children}
      </ResponsiveContainer>
    </div>
  );
}

const time = (r: Range, step: number) => ({
  dataKey: "t",
  type: "number" as const,
  scale: "time" as const,
  domain: [r.from, r.to] as [number, number],
  allowDataOverflow: true,
  tickFormatter: (v: number) => formatTime(v, step, r.to - r.from),
  stroke: "var(--text-muted)",
  tickLine: false,
  axisLine: { stroke: "var(--border)" },
  minTickGap: 40,
});
const value = { stroke: "var(--text-muted)", tickLine: false, axisLine: false, width: 48 };
const margin = { top: 8, right: 8, bottom: 0, left: 0 };
const cursor = { stroke: "var(--border)" };

// Log akışı; sessiz dönemler gölgeli.
export function FlowChart({ rows, gaps, range, step, label }: { rows: { t: number; logs: number }[]; gaps: Gap[]; range: Range; step: number; label: string }) {
  const { t } = useT();
  return (
    <Frame label={label} height={220}>
      <AreaChart data={rows} margin={margin}>
        <CartesianGrid stroke="var(--border)" vertical={false} />
        <XAxis {...time(range, step)} />
        <YAxis {...value} tickFormatter={(v: number) => formatTick(v)} />
        {gaps.map((g) => (
          <ReferenceArea key={g.from} x1={Math.max(g.from, range.from)} x2={Math.min(g.to, range.to)} fill="var(--warning)" fillOpacity={0.18} strokeOpacity={0} />
        ))}
        <RTooltip content={<Tip fmt={formatInt} />} cursor={cursor} isAnimationActive={false} />
        <Area type="monotone" dataKey="logs" name={t("dash.drawer.logsSeries")} stroke="var(--accent)" fill="var(--accent)" fillOpacity={0.12} strokeWidth={1.5} dot={false} isAnimationActive={false} />
      </AreaChart>
    </Frame>
  );
}

type PerfProps = { perf: DevicePerf; step: number; range: Range };

export function UsageChart({ perf, step, range }: PerfProps) {
  const { t } = useT();
  const line = { type: "linear" as const, strokeWidth: 1.5, dot: perf.points.length < 3, isAnimationActive: false, connectNulls: false };
  return (
    <div className="grid gap-2">
      <ul className="m-0 flex list-none flex-wrap gap-x-4 gap-y-1 p-0 text-xs text-muted" aria-hidden="true">
        <li className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-accent" />{t("health.cpu")}</li>
        <li className="flex items-center gap-1.5"><span className="w-3 border-0 border-t border-dashed border-accent" />{t("health.cpuPeak")}</li>
        <li className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-warning" />{t("health.mem")}</li>
      </ul>
      <Frame label={t("health.perf")} height={180}>
        <LineChart data={perfRows(perf, step)} margin={margin}>
          <CartesianGrid stroke="var(--border)" vertical={false} />
          <XAxis {...time(range, step)} />
          <YAxis {...value} domain={[0, 100]} ticks={[0, 25, 50, 75, 100]} tickFormatter={formatPercent} />
          <RTooltip content={<Tip fmt={formatPercent} />} cursor={cursor} isAnimationActive={false} />
          <Line {...line} dataKey="peak" name={t("health.cpuPeak")} stroke="var(--accent)" strokeWidth={1} strokeOpacity={0.6} strokeDasharray="3 3" dot={false} />
          <Line {...line} dataKey="cpu" name={t("health.cpu")} stroke="var(--accent)" />
          <Line {...line} dataKey="mem" name={t("health.mem")} stroke="var(--warning)" />
        </LineChart>
      </Frame>
    </div>
  );
}

export function SessionChart({ perf, step, range }: PerfProps) {
  const { t } = useT();
  return (
    <div className="grid gap-2">
      <h3 className="m-0 text-xs font-medium text-muted">{t("health.sessions")}</h3>
      <Frame label={t("health.sessions")} height={120}>
        <LineChart data={perfRows(perf, step)} margin={margin}>
          <CartesianGrid stroke="var(--border)" vertical={false} />
          <XAxis {...time(range, step)} />
          <YAxis {...value} domain={[0, "auto"]} tickFormatter={(v: number) => formatTick(v)} />
          <RTooltip content={<Tip fmt={formatInt} />} cursor={cursor} isAnimationActive={false} />
          <Line type="linear" dataKey="sessions" name={t("health.sessions")} stroke="var(--accent)" strokeWidth={1.5} dot={perf.points.length < 3} isAnimationActive={false} />
        </LineChart>
      </Frame>
    </div>
  );
}
