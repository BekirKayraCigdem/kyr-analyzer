import { useNavigate } from "react-router";
import { ShieldAlert } from "lucide-react";
import { useT } from "../../i18n";
import { PageHeader } from "../../components/ui/page-header";
import { BarList } from "../../components/ui/viz/BarList";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary, ThreatRow } from "../../api/types";
import { formatCount, formatInt } from "../../lib/format";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { AttackOverview } from "./AttackOverview";
import { Panel } from "./Panel";
import { RecentThreats } from "./RecentThreats";
import { SeverityStrip } from "./SeverityStrip";
import { ThreatUsers } from "./ThreatUsers";
import { ThreatMap } from "./ThreatMap";
import { ThreatTimeline } from "./ThreatTimeline";
import { logsLink, ThreatTable } from "./ThreatTable";

// Alt tür / imza: tıklanınca Log Gezgini (type:utm + alan filtresi ya da serbest arama).
function BarBox({ title, dim, testId, field, limit, className }: {
  title: string; dim: string; testId: string; field: string | null; limit: number; className?: string;
}) {
  const navigate = useNavigate();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit) });
  const rows = q.data?.data ?? [];
  const global = filterToSearch(filter);
  return (
    <Panel title={title} testId={testId} q={q} empty={rows.length === 0} className={className}>
      <BarList
        aria-label={title}
        valueFormatter={formatCount}
        data={rows.filter((r) => r.key !== "").map((r) => ({ name: r.key, value: r.logs, onClick: () => navigate(logsLink(global, field, r.key)) }))}
      />
    </Panel>
  );
}

function TableBox({ title, dim, testId, field, label, limit }: {
  title: string; dim: string; testId: string; field: string | null; label: string; limit: number;
}) {
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit) });
  const rows = q.data?.data ?? [];
  return (
    <Panel title={title} testId={testId} q={q} empty={rows.length === 0}>
      <ThreatTable rows={rows} field={field} global={filterToSearch(filter)} label={label} />
    </Panel>
  );
}

export function ThreatsPage() {
  const { t } = useT();
  const sum = useOverviewQuery<Summary>("/api/stats/summary");
  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={ShieldAlert} title={t("threats.title")} summary={sum.data ? t("threats.summary", { n: formatInt(sum.data.data.threats) }) : undefined} />
      <AttackOverview />
      <SeverityStrip />
      <div className="grid gap-4 lg:grid-cols-3">
        <ThreatMap />
        <BarBox title={t("threats.bySubtype")} dim="subtype" testId="threat-subtype" field="subtype" limit={10} />
      </div>
      <ThreatTimeline />
      <ThreatUsers />
      <div className="grid gap-4 lg:grid-cols-3">
        <BarBox title={t("threats.topSignatures")} dim="signature" testId="threat-signatures" field={null} limit={20} />
        <TableBox title={t("threats.srcIps")} dim="srcip" testId="threat-srcip" field="srcip" label={t("ov.choice.srcip")} limit={10} />
        <TableBox title={t("threats.dstIps")} dim="dstip" testId="threat-dstip" field="dstip" label={t("ov.choice.dstip")} limit={10} />
      </div>
      <RecentThreats />
    </section>
  );
}
