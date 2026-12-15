import type { Summary } from "../../api/types";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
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
    <div className="kpis" data-testid="kpis">
      {q.error && <p className="box-error">{translateServerMessage(q.error.message, lang)}</p>}
      {items.map(([label, value, dangerN]) => (
        <div className="kpi" key={label}>
          <span className="muted">{label}</span>
          <strong className={dangerN ? "danger" : undefined}>{value}</strong>
        </div>
      ))}
    </div>
  );
}
