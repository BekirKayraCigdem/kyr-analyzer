import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { ArrowLeftRight, CircleEllipsis, Globe, Layers, Settings, ShieldAlert, Users, type LucideIcon } from "lucide-react";
import { useT, type TKey } from "../../i18n";
import { formatInt, formatMax1 } from "../../lib/format";
import { buildSeries } from "../../lib/series";
import { apiGet } from "../../api/client";
import type { SeriesPoint, TypeCount } from "../../api/types";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Segmented } from "../../components/ui/segmented";
import { StatCard, StatTabs, type StatDelta } from "../../components/ui/stat-card";
import { LOG_TABS, tabCount, type LogTab, type LogTabId, type TrafficSub } from "./tabs";

type Props = { active: LogTabId; sub: TrafficSub; onTab: (id: LogTabId) => void; onSub: (s: TrafficSub) => void };

const SUBS: { id: TrafficSub; label: TKey }[] = [
  { id: "all", label: "nav.logtab.all" },
  { id: "forward", label: "log.sub.forward" },
  { id: "local", label: "log.sub.local" },
];

const ICONS: Record<LogTabId, LucideIcon> = {
  all: Layers,
  traffic: ArrowLeftRight,
  vpn: Globe,
  security: ShieldAlert,
  system: Settings,
  user: Users,
  other: CircleEllipsis,
};

// Eğilim: aralığın ikinci yarısı ilkine göre. Güvenlikte artış kötüdür (kırmızı), diğerlerinde nötr-yeşil.
function trend(spark: number[], tab: LogTab): StatDelta | undefined {
  if (spark.length < 4) return undefined;
  const h = Math.floor(spark.length / 2);
  const a = spark.slice(0, h).reduce((n, x) => n + x, 0);
  const b = spark.slice(spark.length - h).reduce((n, x) => n + x, 0);
  if (a === 0 && b === 0) return undefined;
  const pct = a === 0 ? 100 : ((b - a) / a) * 100;
  if (Math.abs(pct) < 0.5) return { text: "0%", tone: "flat" };
  const up = pct > 0;
  const bad = tab.id === "security" ? up : false;
  return { text: `${up ? "+" : "−"}${formatMax1(Math.abs(pct))}%`, tone: bad ? "down" : up ? "up" : "flat" };
}

// Log kategorileri: eşit genişlikli StatCard sekmeleri (sayı: son 24 sa türü sayımı; çizgi/eğilim: seçili aralık, type bazlı).
export function LogTabs({ active, sub, onTab, onSub }: Props) {
  const { t } = useT();
  const counts = useQuery({
    queryKey: ["log-counts"],
    queryFn: () => apiGet<{ data: TypeCount[] }>("/api/logs/counts").then((r) => r.data),
    refetchInterval: 60_000,
  });
  const ts = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { group: "type" });
  const meta = ts.data?.meta;
  const sparks = useMemo(() => {
    const pts = Array.isArray(ts.data?.data) ? ts.data.data : [];
    if (pts.length === 0) return new Map<LogTabId, number[]>();
    const { times, series } = buildSeries(pts, meta);
    const out = new Map<LogTabId, number[]>();
    for (const tab of LOG_TABS) {
      // alt türe (subtype) bağlı sekmelerde type serisi dürüst bir kırılım vermez: çizgi yok.
      if (tab.fields.length > 0) continue;
      const data = times.map((_, i) => series.reduce((n, s) => (tab.types.length === 0 || tab.types.includes(s.name) ? n + s.data[i] : n), 0));
      out.set(tab.id, data);
    }
    return out;
  }, [ts.data, meta]);
  const have = Array.isArray(counts.data);
  return (
    <div className="grid gap-2">
      <StatTabs label={t("log.tabsLabel")}>
        {LOG_TABS.map((tab) => {
          const spark = sparks.get(tab.id);
          const n = have ? formatInt(tabCount(tab, counts.data!)) : "–";
          const label = t(tab.labelKey);
          return (
            <StatCard
              key={tab.id}
              id={tab.id}
              icon={ICONS[tab.id]}
              label={label}
              ariaLabel={have ? `${label} ${n}` : label}
              value={n}
              spark={spark}
              sparkColor={tab.id === "security" ? "var(--sev-critical)" : undefined}
              delta={spark ? trend(spark, tab) : undefined}
              deltaLabel={t("log.tabDelta")}
              selected={tab.id === active}
              onSelect={(id) => onTab(id as LogTabId)}
            />
          );
        })}
      </StatTabs>
      {active === "traffic" && (
        <div>
          <Segmented value={sub} onChange={onSub} label={t("log.subGroup")} options={SUBS.map((s) => ({ value: s.id, label: t(s.label) }))} />
        </div>
      )}
    </div>
  );
}
