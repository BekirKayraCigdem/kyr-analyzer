import type { Summary } from "../../api/types";
import { formatBytes, formatCount, formatRate } from "../../lib/format";
import { useOverviewQuery } from "../../components/useOverviewQuery";

export function KpiCards() {
  const q = useOverviewQuery<Summary>("/api/stats/summary");
  const s = q.data?.data;
  const items: [string, string, number?][] = [
    ["Olay/sn", s ? formatRate(s.eps ?? 0) : "–"],
    ["Toplam log", s ? formatCount(s.logs ?? 0) : "–"],
    ["Trafik", s ? formatBytes((s.sent_bytes ?? 0) + (s.rcvd_bytes ?? 0)) : "–"],
    ["Engellenen", s ? formatCount(s.blocked ?? 0) : "–", s?.blocked],
    ["Tehdit", s ? formatCount(s.threats ?? 0) : "–", s?.threats],
  ];
  return (
    <div className="kpis" data-testid="kpis">
      {q.error && <p className="box-error">{q.error.message}</p>}
      {items.map(([label, value, dangerN]) => (
        <div className="kpi" key={label}>
          <span className="muted">{label}</span>
          <strong className={dangerN ? "danger" : undefined}>{value}</strong>
        </div>
      ))}
    </div>
  );
}
