import type { Summary } from "../../api/types";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { formatBytes, formatCount, formatRate } from "../../lib/format";
import { useOverviewQuery } from "../../components/useOverviewQuery";

export function KpiCards() {
  const { t, lang } = useT();
  const q = useOverviewQuery<Summary>("/api/stats/summary");
  const s = q.data?.data;
  const items: [string, string, number?][] = [
    [t("kpi.eps"), s ? formatRate(s.eps ?? 0) : "–"],
    [t("kpi.logs"), s ? formatCount(s.logs ?? 0) : "–"],
    [t("kpi.traffic"), s ? formatBytes((s.sent_bytes ?? 0) + (s.rcvd_bytes ?? 0)) : "–"],
    [t("kpi.blocked"), s ? formatCount(s.blocked ?? 0) : "–", s?.blocked],
    [t("kpi.threats"), s ? formatCount(s.threats ?? 0) : "–", s?.threats],
  ];
  return (
    <div className="grid gap-3" data-testid="kpis">
      {q.error && (
        <p role="alert" className="m-0 text-sm text-danger-text">
          {translateServerMessage(q.error.message, lang)}
        </p>
      )}
      <div className="kpis grid grid-cols-[repeat(auto-fit,minmax(min(100%,140px),1fr))] gap-3">
        {items.map(([label, value, dangerN]) => (
          <div className="kpi @container grid min-w-0 gap-1 rounded-card border border-border bg-surface p-4" key={label}>
            <span className="text-xs text-muted">{label}</span>
            <strong className={cn("num text-[length:var(--fs-kpi)] font-semibold tracking-tight", dangerN ? "danger text-danger-text" : "text-fg")}>{value}</strong>
          </div>
        ))}
      </div>
    </div>
  );
}
