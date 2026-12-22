import { useState } from "react";
import { useT } from "../../i18n";
import { formatDateTime, formatInt, formatTime } from "../../lib/format";
import { SEVERITIES, SEVERITY_BG, SEVERITY_KEY } from "../../lib/severity";
import { Panel } from "./Panel";
import type { ThreatKind } from "./kind";
import { useSeverityTimeline } from "./useSeverityTimeline";

// Tehdit (utm) olayları zaman çizelgesi: group=severity (ham kaynak), önem ölçeğine göre yığılmış çubuklar.
export function ThreatTimeline({ title, kind = "attack" }: { title?: string; kind?: ThreatKind }) {
  const { t } = useT();
  const { q, meta, buckets, bySeverity } = useSeverityTimeline(kind);
  const [hover, setHover] = useState<number | null>(null);
  const total = buckets.reduce((n, b) => n + b.total, 0);
  const max = Math.max(1, ...buckets.map((b) => b.total));
  const n = buckets.length;
  const step = meta?.step && meta.step > 0 ? meta.step : n > 1 ? buckets[1].t - buckets[0].t : 60_000;
  const span = meta ? meta.to - meta.from : undefined;
  const hb = hover !== null ? buckets[hover] : undefined;
  const parts = (b: NonNullable<typeof hb>) =>
    SEVERITIES.filter((s) => b[s] > 0)
      .map((s) => `${t(SEVERITY_KEY[s])} ${formatInt(b[s])}`)
      .join(", ");
  return (
    <Panel
      title={title ?? t(`threats.timeline.${kind}`)}
      testId="threat-timeline"
      q={q}
      empty={n === 0 || total === 0}
      emptyText={t(`threats.empty.${kind}`)}
      aside={
        <div className="flex items-center gap-3 text-xs text-muted">
          <span aria-live="polite" className="num hidden min-[560px]:inline">
            {hb ? t("threats.tl.bucket", { time: formatDateTime(hb.t), n: formatInt(hb.total) }) + (bySeverity && parts(hb) ? ` (${parts(hb)})` : "") : t("threats.tl.hint")}
          </span>
          <span aria-hidden="true" className={bySeverity ? "flex items-center gap-2" : "hidden"}>
            {SEVERITIES.map((s) => (
              <span key={s} className="flex items-center gap-1">
                <span className={`size-2 rounded-full ${SEVERITY_BG[s]}`} />
                {t(SEVERITY_KEY[s])}
              </span>
            ))}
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
                <div className="flex w-full flex-col justify-end" style={{ height: `${(b.total / max) * 100}%`, minHeight: b.total > 0 ? 2 : 0 }}>
                  {bySeverity ? (
                    SEVERITIES.map((s) => <div key={s} data-sev={s} className={SEVERITY_BG[s]} style={{ flexGrow: b[s] }} />)
                  ) : (
                    <div data-total className="flex-1 bg-muted/60" />
                  )}
                </div>
              </div>
            ))}
          </div>
          {kind === "attack" && !bySeverity && (
            <p data-testid="threat-timeline-hint" className="m-0 mt-2 text-xs text-muted">
              {t("threats.tl.rangeHint")}
            </p>
          )}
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
