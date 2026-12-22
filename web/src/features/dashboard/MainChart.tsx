import { useMemo } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip as RTooltip, XAxis, YAxis } from "recharts";
import { BarChart3 } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Envelope, SeriesPoint } from "../../api/types";
import { Button, buttonVariants } from "../../components/ui/button";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { Segmented } from "../../components/ui/segmented";
import { EmptyState, ErrorState, LoadingState } from "../../components/ui/states";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { formatTick, formatDateTime, formatInt, formatTime } from "../../lib/format";
import { useNow } from "../../lib/useNow";
import { BLOCKED_ACTIONS, buildSeries } from "../../lib/series";

export type ChartRange = "24h" | "7d" | "30d";
const SPAN: Record<ChartRange, number> = { "24h": 86_400_000, "7d": 7 * 86_400_000, "30d": 30 * 86_400_000 };
const NO_POINTS: SeriesPoint[] = [];

export function useChartRange(): [ChartRange, (r: ChartRange) => void] {
  const [search, setSearch] = useSearchParams();
  const q = search.get("chart");
  const range: ChartRange = q === "7d" || q === "30d" ? q : "24h";
  const set = (r: ChartRange) =>
    setSearch((prev) => {
      const p = new URLSearchParams(prev);
      if (r === "24h") p.delete("chart");
      else p.set("chart", r);
      return p;
    });
  return [range, set];
}

type Row = { t: number; allowed: number; blocked: number; threat: number };
type Meta = { from: number; to: number; step: number };

// İzin verilen = engellenmeyen tüm eylemler; engellenen = BLOCKED_ACTIONS (KPI ile aynı küme).
// Tehdit: group=type yanıtındaki "utm" serisi (Tehdit KPI'sinin tanımı); aynı kova ızgarasına oturur.
export function toRows(points: SeriesPoint[], meta?: Meta, typePoints: SeriesPoint[] = NO_POINTS): Row[] {
  const { times, series } = buildSeries(points, meta);
  const threats = new Map<number, number>();
  for (const p of typePoints) if (p.key === "utm") threats.set(p.t, (threats.get(p.t) ?? 0) + p.logs);
  // Tehdit kovası eylem ızgarasında yoksa (ör. veri yok) satır eklenir.
  const grid = new Set(times);
  const all = [...times, ...[...threats.keys()].filter((t) => !grid.has(t))].sort((a, b) => a - b);
  const col = new Map(times.map((t, i) => [t, i]));
  return all.map((t) => {
    let allowed = 0;
    let blocked = 0;
    const i = col.get(t);
    if (i !== undefined) {
      for (const s of series) {
        if (BLOCKED_ACTIONS.has(s.name)) blocked += s.data[i];
        else allowed += s.data[i];
      }
    }
    return { t, allowed, blocked, threat: threats.get(t) ?? 0 };
  });
}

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

export function MainChart() {
  const { t, lang } = useT();
  const [range, setRange] = useChartRange();
  const { filter } = useGlobalFilter();
  const now = Math.floor(useNow(60_000) / 60_000) * 60_000;
  const from = now - SPAN[range];
  const params = new URLSearchParams({ from: String(from), to: String(now), group: "action" });
  for (const d of filter.devids) params.append("devid", d);
  const typeParams = new URLSearchParams(params);
  typeParams.set("group", "type");
  typeParams.set("threats", "attack");
  const q = useQuery({
    queryKey: ["dash-chart", range, params.toString()],
    queryFn: () => apiGet<Envelope<SeriesPoint[]>>("/api/stats/timeseries", params),
    placeholderData: keepPreviousData,
    retry: false,
  });
  const qt = useQuery({
    queryKey: ["dash-chart-threat", range, typeParams.toString()],
    queryFn: () => apiGet<Envelope<SeriesPoint[]>>("/api/stats/timeseries", typeParams),
    placeholderData: keepPreviousData,
    retry: false,
  });
  const points = q.data?.data ?? NO_POINTS;
  const typePoints = qt.data?.data ?? NO_POINTS;
  const meta = q.data?.meta;
  const rows = useMemo(() => toRows(points, meta, typePoints), [points, meta, typePoints]);
  const error = (q.error && !q.data ? q.error : null) ?? (qt.error && !qt.data ? qt.error : null);
  const refetch = () => {
    void q.refetch();
    void qt.refetch();
  };
  const step = meta?.step;
  const span = meta ? meta.to - meta.from : undefined;
  const empty = points.length === 0;

  let body: React.ReactNode;
  if (error) body = <ErrorState message={`${t("dash.chart.error")}: ${translateServerMessage(error.message, lang)}`} onRetry={refetch} />;
  else if (q.isLoading || qt.isLoading) body = <div className="h-[280px]"><LoadingState rows={6} /></div>;
  else if (empty) body = <EmptyState icon={<BarChart3 size={24} />} title={t("dash.chart.empty")}
        body={t("dash.chart.emptyBody")}
        action={
          range !== "30d" ? (
            <Button variant="outline" size="sm" onClick={() => setRange("30d")}>
              {t("dash.chart.try30")}
            </Button>
          ) : (
            <Link to="/devices" className={buttonVariants({ variant: "outline", size: "sm" })}>
              {t("dash.kpi.emptyAction")}
            </Link>
          )
        }
      />;
  else
    body = (
      <div role="img" aria-label={t("dash.chart.title")} data-testid="main-chart" className="relative min-h-[280px] w-full min-w-0 flex-1 text-xs">
        <div className="absolute inset-0">
        <ResponsiveContainer width="100%" height="100%" initialDimension={{ width: 640, height: 280 }}>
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
            <YAxis stroke="var(--text-muted)" tickLine={false} axisLine={false} width={56} tickFormatter={(v: number) => formatTick(v)} />
            <RTooltip content={<ChartTooltip />} cursor={{ stroke: "var(--border)" }} isAnimationActive={false} />
            <Area type="monotone" dataKey="allowed" name={t("dash.chart.allowed")} stroke="var(--accent)" fill="var(--accent)" fillOpacity={0.12} strokeWidth={1.5} dot={false} isAnimationActive={false} />
            <Area type="monotone" dataKey="blocked" name={t("dash.chart.blocked")} stroke="var(--danger)" fill="var(--danger)" fillOpacity={0.12} strokeWidth={1.5} dot={false} isAnimationActive={false} />
            <Area type="monotone" dataKey="threat" name={t("dash.chart.threats")} stroke="var(--warning)" fill="var(--warning)" fillOpacity={0.12} strokeWidth={1.5} dot={false} isAnimationActive={false} />
          </AreaChart>
        </ResponsiveContainer>
        </div>
      </div>
    );

  return (
    <Card data-testid="events-chart" className="flex min-w-0 flex-col">
      <CardHeader>
        <CardTitle>{t("dash.chart.title")}</CardTitle>
        <div className="flex items-center gap-3">
          <ul className="m-0 hidden list-none items-center gap-3 p-0 text-xs text-muted @[34rem]:flex" aria-hidden="true">
            <li className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-accent" />{t("dash.chart.allowed")}</li>
            <li className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-danger" />{t("dash.chart.blocked")}</li>
            <li className="flex items-center gap-1.5"><span className="h-2 w-2 rounded-full bg-warning" />{t("dash.chart.threats")}</li>
          </ul>
          <Segmented
            label={t("dash.chart.range")}
            value={range}
            onChange={setRange}
            options={[
              { value: "24h", label: t("dash.chart.24h") },
              { value: "7d", label: t("dash.chart.7d") },
              { value: "30d", label: t("dash.chart.30d") },
            ]}
          />
        </div>
      </CardHeader>
      <div className="flex flex-1 flex-col p-4 pt-2">{body}</div>
    </Card>
  );
}
