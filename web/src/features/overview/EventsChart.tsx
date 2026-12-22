import { useMemo, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { Area, AreaChart, CartesianGrid, ResponsiveContainer, Tooltip as RTooltip, XAxis, YAxis } from "recharts";
import { apiGet } from "../../api/client";
import type { Device, Envelope, SeriesPoint } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Button } from "../../components/ui/button";
import { Segmented } from "../../components/ui/segmented";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { useT, type TKey } from "../../i18n";
import { cn } from "../../lib/cn";
import { formatCount, formatTick, formatDateTime, formatInt, formatTime } from "../../lib/format";
import { buildSeries } from "../../lib/series";
import { byOutcome, loadPrefs, OTHER, savePrefs, TOP, VIEWS, type Prefs, type View } from "./events";

const NO_POINTS: SeriesPoint[] = [];
const COLORS = ["var(--accent)", "var(--success)", "var(--warning)", "#a78bfa", "#22d3ee", "#f472b6", "#fb923c", "#a3e635"];
const OUTCOME_COLOR: Record<string, string> = { allowed: "var(--accent)", blocked: "var(--danger)", system: "var(--text-muted)" };
const CHIPS = 8; // ilk görünen seçenek sayısı

type Row = { t: number } & Record<string, number>;
type Tip = { dataKey: string; value: number; color: string; name: string };

function ChartTooltip({ active, payload, label }: { active?: boolean; payload?: Tip[]; label?: number }) {
  if (!active || !payload?.length || label === undefined) return null;
  return (
    <div className="rounded-control border border-border bg-surface-2 px-3 py-2 text-xs text-fg">
      <div className="num mb-1 text-muted">{formatDateTime(label)}</div>
      {[...payload].sort((a, b) => b.value - a.value).map((p) => (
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

// Olay grafiği: varsayılan görünüm sonuç (izin/engel/sistem). Ayrıntılı görünümlerde en çok görülen
// birkaç seri açıktır, kalanı "Diğer"de toplanır; seriler düğmelerden seçilir ve seçim hatırlanır.
export function EventsChart({ title }: { title?: string }) {
  const { t } = useT();
  const [prefs, setPrefs] = useState<Prefs>(loadPrefs);
  const [all, setAll] = useState(false);
  const { view } = prefs;
  const change = (p: Prefs) => {
    setPrefs(p);
    savePrefs(p);
  };
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { group: view === "result" ? "action" : view });
  const devices = useQuery({ queryKey: ["devices"], queryFn: () => apiGet<Envelope<Device[]>>("/api/devices"), enabled: view === "devid", retry: false });
  const points = q.data?.data ?? NO_POINTS;
  const meta = q.data?.meta;
  const { times, series } = useMemo(() => {
    const b = buildSeries(view === "result" ? byOutcome(points) : points, meta);
    const series = b.series.map((s) => ({ ...s, total: s.data.reduce((a, n) => a + n, 0) })).sort((x, y) => y.total - x.total);
    return { times: b.times, series };
  }, [points, meta, view]);

  const names = series.map((s) => s.name);
  const fallback = view === "result" ? names : [...names.slice(0, TOP), OTHER];
  const picked = prefs.picked[view] ?? fallback;
  const label = (n: string): string => {
    if (n === OTHER) return t("ov.ev.other");
    if (view === "result") return t(`ov.ev.${n}` as TKey);
    if (view === "devid") return devices.data?.data?.find((d) => d.devid === n)?.devname || n || "—";
    return n || "—";
  };
  const color = (n: string, i: number) => (n === OTHER ? "var(--text-muted)" : view === "result" ? OUTCOME_COLOR[n] : view === "action" && n === "deny" ? "var(--danger)" : (COLORS[i] ?? `hsl(${(i * 47) % 360} 65% 60%)`));
  const rest = series.filter((s) => !picked.includes(s.name));
  const hasOther = view !== "result" && rest.length > 0;
  const options = [
    ...series.map((s, i) => ({ name: s.name, total: s.total, color: color(s.name, i), data: s.data })),
    ...(hasOther ? [{ name: OTHER, total: rest.reduce((a, s) => a + s.total, 0), color: color(OTHER, 0), data: times.map((_, i) => rest.reduce((a, s) => a + s.data[i], 0)) }] : []),
  ];
  const shown = options.filter((o) => picked.includes(o.name));
  // Nokta içeren adlar veri yolu sayılmasın diye seriler sıra numarasıyla anahtarlanır.
  const rows: Row[] = times.map((tm, i) => {
    const r: Row = { t: tm };
    shown.forEach((o, j) => (r[`s${j}`] = o.data[i]));
    return r;
  });
  const toggle = (n: string) => change({ ...prefs, picked: { ...prefs.picked, [view]: picked.includes(n) ? picked.filter((x) => x !== n) : [...picked, n] } });
  const reset = () => {
    const next = { ...prefs.picked };
    delete next[view];
    change({ ...prefs, picked: next });
  };
  const visible = all ? options : options.filter((o, i) => i < CHIPS || o.name === OTHER || picked.includes(o.name));
  const step = meta?.step;
  const span = meta ? meta.to - meta.from : undefined;
  const heading = title ?? t("ov.def.events");
  return (
    <Panel
      title={heading}
      testId="events-chart"
      isLoading={q.isLoading}
      error={q.error}
      onRetry={() => void q.refetch()}
      empty={points.length === 0}
      aside={<Segmented<View> label={t("ov.ev.view")} value={view} onChange={(v) => change({ ...prefs, view: v })} options={VIEWS.map((v) => ({ value: v, label: t(`ov.ev.v.${v}`) }))} />}
    >
      <div role="group" aria-label={t("ov.ev.series")} className="mb-3 flex flex-wrap items-center gap-1.5">
        {visible.map((o) => {
          const on = picked.includes(o.name);
          return (
            <button
              key={o.name}
              type="button"
              aria-pressed={on}
              onClick={() => toggle(o.name)}
              className={cn(
                "inline-flex h-7 items-center gap-1.5 rounded-full border px-2.5 py-0 text-xs shadow-none focus-visible:outline-2 focus-visible:outline-accent",
                on ? "border-border bg-surface-2 text-fg" : "border-border bg-transparent text-muted hover:text-fg",
              )}
            >
              <span aria-hidden="true" className="size-2 rounded-full border" style={{ borderColor: o.color, background: on ? o.color : "transparent" }} />
              {label(o.name)}
              <span className="num text-muted">{formatCount(o.total)}</span>
            </button>
          );
        })}
        {(all || visible.length < options.length) && (
          <Button variant="ghost" size="sm" onClick={() => setAll(!all)}>
            {all ? t("ov.ev.less") : t("ov.ev.more", { n: formatInt(options.length - visible.length) })}
          </Button>
        )}
        {prefs.picked[view] && (
          <Button variant="ghost" size="sm" onClick={reset}>
            {t("ov.ev.reset")}
          </Button>
        )}
      </div>
      <div role="img" aria-label={heading} data-testid="events-area" className="h-[260px] w-full min-w-0 text-xs">
        {shown.length === 0 ? (
          <p className="grid h-full place-items-center text-sm text-muted">{t("ov.ev.none")}</p>
        ) : (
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
              <YAxis stroke="var(--text-muted)" tickLine={false} axisLine={false} width={56} tickFormatter={(v: number) => formatTick(v)} />
              <RTooltip content={<ChartTooltip />} cursor={{ stroke: "var(--border)" }} isAnimationActive={false} />
              {shown.map((o, j) => (
                <Area key={o.name} type="monotone" dataKey={`s${j}`} name={label(o.name)} stroke={o.color} fill={o.color} fillOpacity={0.1} strokeWidth={1.5} dot={false} isAnimationActive={false} />
              ))}
            </AreaChart>
          </ResponsiveContainer>
        )}
      </div>
    </Panel>
  );
}
