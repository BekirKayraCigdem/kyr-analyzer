import { Box } from "../../components/Box";
import { ShieldAlert } from "lucide-react";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { PageTitle } from "../../components/PageTitle";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary, ThreatRow } from "../../api/types";
import { formatCount } from "../../lib/format";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { severityColor, ThreatTable } from "./ThreatTable";

function Breakdown({ title, dim, testId, colored }: { title: string; dim: string; testId: string; colored?: boolean }) {
  const { t } = useT();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: "20" });
  const rows = q.data?.data ?? [];
  return (
    <Box title={title} testId={testId} isLoading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={t("threats.empty")}>
      <ul className="toplist">
        {rows.map((r) => (
          <li key={r.key} style={colored ? { color: severityColor(r.key) } : undefined}>
            <span>{r.key || "—"}</span>
            <span className="muted">{formatCount(r.logs)}</span>
          </li>
        ))}
      </ul>
    </Box>
  );
}

function TableBox({ title, dim, testId, field, label, limit }: {
  title: string; dim: string; testId: string; field: string | null; label: string; limit: number;
}) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit) });
  const rows = q.data?.data ?? [];
  return (
    <Box title={title} testId={testId} isLoading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={t("threats.empty")}>
      <ThreatTable rows={rows} field={field} global={filterToSearch(filter)} label={label} />
    </Box>
  );
}

export function ThreatsPage() {
  const { t, lang } = useT();
  const sum = useOverviewQuery<Summary>("/api/stats/summary");
  const n = sum.data?.data.threats;
  return (
    <section className="page overview">
      <PageTitle icon={ShieldAlert}>{t("threats.title")}</PageTitle>
      <div className="kpis" data-testid="threat-kpi">
        {sum.error && <p className="box-error">{translateServerMessage(sum.error.message, lang)}</p>}
        <div className="kpi">
          <span className="muted">{t("threats.kpi")}</span>
          <strong className={n ? "danger" : undefined}>{n === undefined ? "–" : formatCount(n)}</strong>
        </div>
      </div>
      <div className="grid">
        <Breakdown title={t("threats.bySubtype")} dim="subtype" testId="threat-subtype" />
        <Breakdown title={t("threats.bySeverity")} dim="severity" testId="threat-severity" colored />
      </div>
      <TableBox title={t("threats.topSignatures")} dim="signature" testId="threat-signatures" field={null} label={t("threats.signature")} limit={20} />
      <div className="grid">
        <TableBox title={t("threats.srcIps")} dim="srcip" testId="threat-srcip" field="srcip" label={t("ov.choice.srcip")} limit={10} />
        <TableBox title={t("threats.dstIps")} dim="dstip" testId="threat-dstip" field="dstip" label={t("ov.choice.dstip")} limit={10} />
      </div>
    </section>
  );
}
