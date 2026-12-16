import { useMemo } from "react";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { SeriesPoint } from "../../api/types";
import { buildSeries } from "../../lib/series";
import { normalizeSeverity, SEVERITIES, type Severity } from "../../lib/severity";

export type SevBucket = { t: number; total: number } & Record<Severity, number>;

// Tehdit (utm) olaylarının önem kademesine göre zaman serisi (group=severity yalnız ham kaynaktan gelir).
// FortiGate'in severity/level değerleri normalizeSeverity ile beş kademeye indirgenir; aynı kademeye
// düşen anahtarlar toplanır.
export function useSeverityTimeline() {
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { type: "utm", group: "severity" });
  const meta = q.data?.meta;
  const buckets = useMemo<SevBucket[]>(() => {
    const pts = Array.isArray(q.data?.data) ? q.data.data : [];
    const { times, series } = buildSeries(pts, meta);
    return times.map((tm, i) => {
      const b = { t: tm, total: 0, critical: 0, high: 0, medium: 0, low: 0, info: 0 } as SevBucket;
      for (const s of series) {
        b[normalizeSeverity(s.name)] += s.data[i];
        b.total += s.data[i];
      }
      return b;
    });
  }, [q.data, meta]);
  const perSeverity = useMemo(() => {
    const o = {} as Record<Severity, number[]>;
    for (const s of SEVERITIES) o[s] = buckets.map((b) => b[s]);
    return o;
  }, [buckets]);
  return { q, meta, buckets, perSeverity };
}
