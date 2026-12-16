import { useMemo, useState } from "react";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { SeriesPoint } from "../../api/types";
import { useT } from "../../i18n";
import { formatDateTime, formatInt, formatTime } from "../../lib/format";
import { BLOCKED_ACTIONS, buildSeries } from "../../lib/series";
import { Panel } from "./Panel";

// Tehdit (utm) olayları zaman çizelgesi. API `group` yalnız action/type/devid destekler (severity yok);
// bu yüzden engellenen ve yalnız tespit edilen/geçen olarak yığılır.
export function ThreatTimeline() {
  const { t } = useT();
  const q = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { type: "utm", group: "action" });
  const meta = q.data?.meta;
  const buckets = useMemo(() => {
    const pts = Array.isArray(q.data?.data) ? q.data.data : [];
    const { times, series } = buildSeries(pts, meta);
    return times.map((tm, i) => {
      let blocked = 0;
      let detected = 0;
      for (const s of series) {
        if (BLOCKED_ACTIONS.has(s.name)) blocked += s.data[i];
        else detected += s.data[i];
      }
      return { t: tm, blocked, detected };
    });
  }, [q.data, meta]);
  const [hover, setHover] = useState<number | null>(null);
  const total = buckets.reduce((n, b) => n + b.blocked + b.detected, 0);
  const max = Math.max(1, ...buckets.map((b) => b.blocked + b.detected));
  const n = buckets.length;
  const step = meta?.step && meta.step > 0 ? meta.step : n > 1 ? buckets[1].t - buckets[0].t : 60_000;
  const span = meta ? meta.to - meta.from : undefined;
  const hb = hover !== null ? buckets[hover] : undefined;
  return (
    <Panel
      title={t("threats.timeline")}
      testId="threat-timeline"
      q={q}
      empty={n === 0 || total === 0}
      aside={
        <div className="flex items-center gap-3 text-xs text-muted">
          <span aria-live="polite" className="num hidden min-[560px]:inline">
            {hb ? t("threats.tl.bucket", { time: formatDateTime(hb.t), blocked: formatInt(hb.blocked), detected: formatInt(hb.detected) }) : t("threats.tl.hint")}
          </span>
          <span aria-hidden="true" className="flex items-center gap-1.5">
            <span className="size-2 rounded-full bg-sev-high" />
            {t("threats.tl.detected")}
            <span className="size-2 rounded-full bg-sev-critical" />
            {t("threats.tl.blocked")}
          </span>
        </div>
      }
    >
      {n > 0 && (
        <>
          <div
            role="img"
            aria-label={t("threats.tl.label")}
            data-testid="threat-timeline-chart"
            data-buckets={n}
            onMouseLeave={() => setHover(null)}
            className="flex h-28 items-end gap-px"
          >
            {buckets.map((b, i) => (
              <div key={b.t} onMouseEnter={() => setHover(i)} className={`flex h-full flex-1 flex-col justify-end ${hover === i ? "opacity-80" : ""}`}>
                <div className="flex w-full flex-col justify-end" style={{ height: `${((b.blocked + b.detected) / max) * 100}%`, minHeight: b.blocked + b.detected > 0 ? 2 : 0 }}>
                  <div className="bg-sev-critical" style={{ flexGrow: b.blocked }} />
                  <div className="bg-sev-high" style={{ flexGrow: b.detected }} />
                </div>
              </div>
            ))}
          </div>
          <div aria-hidden="true" className="num mt-1 flex justify-between text-xs text-muted">
            <span>{formatTime(buckets[0].t, step, span)}</span>
            <span>{formatTime(buckets[Math.floor(n / 2)].t, step, span)}</span>
            <span>{formatTime(buckets[n - 1].t, step, span)}</span>
          </div>
        </>
      )}
    </Panel>
  );
}
