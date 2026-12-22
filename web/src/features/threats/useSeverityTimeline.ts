import { useMemo } from "react";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { SeriesPoint } from "../../api/types";
import { buildSeries } from "../../lib/series";
import type { ThreatKind } from "./kind";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { normalizeSeverity, SEVERITIES, type Severity } from "../../lib/severity";

// Arka uç group=severity'yi en çok bu kadar geniş aralıkta kabul eder (ham logs taraması).
export const SEVERITY_MAX_SPAN = 7 * 24 * 3_600_000;

export type SevBucket = { t: number; total: number } & Record<Severity, number>;

// Tehdit (utm) olaylarının önem kademesine göre zaman serisi (group=severity yalnız ham kaynaktan gelir).
// FortiGate'in severity/level değerleri normalizeSeverity ile beş kademeye indirgenir; aynı kademeye
// düşen anahtarlar toplanır.
export function useSeverityTimeline(kind: ThreatKind) {
  const { filter } = useGlobalFilter();
  // Geniş aralıkta önem kırılımı istenmez; eylem kırılımlı (rollup) seri toplam olarak gösterilir.
  // Politika engellerinde önem yazmaz.
  const bySeverity = kind === "attack" && filter.to - filter.from <= SEVERITY_MAX_SPAN;
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { threats: kind, group: bySeverity ? "severity" : "action" });
  const meta = q.data?.meta;
  const buckets = useMemo<SevBucket[]>(() => {
    const pts = Array.isArray(q.data?.data) ? q.data.data : [];
    const { times, series } = buildSeries(pts, meta);
    return times.map((tm, i) => {
      const b = { t: tm, total: 0, critical: 0, high: 0, medium: 0, low: 0, info: 0 } as SevBucket;
      for (const s of series) {
        if (bySeverity) b[normalizeSeverity(s.name)] += s.data[i];
        b.total += s.data[i];
      }
      return b;
    });
  }, [q.data, meta, bySeverity]);
  const perSeverity = useMemo(() => {
    const o = {} as Record<Severity, number[]>;
    for (const s of SEVERITIES) o[s] = buckets.map((b) => b[s]);
    return o;
  }, [buckets]);
  return { q, meta, buckets, perSeverity, bySeverity };
}
