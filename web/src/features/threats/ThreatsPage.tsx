import { Box } from "../../components/Box";
import { ShieldAlert } from "lucide-react";
import { PageTitle } from "../../components/PageTitle";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary, ThreatRow } from "../../api/types";
import { formatCount } from "../../lib/format";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { severityColor, ThreatTable } from "./ThreatTable";

const EMPTY = "Bu aralıkta tehdit yok";

function Breakdown({ title, dim, testId, colored }: { title: string; dim: string; testId: string; colored?: boolean }) {
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: "20" });
  const rows = q.data?.data ?? [];
  return (
    <Box title={title} testId={testId} isLoading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={EMPTY}>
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
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit) });
  const rows = q.data?.data ?? [];
  return (
    <Box title={title} testId={testId} isLoading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={EMPTY}>
      <ThreatTable rows={rows} field={field} global={filterToSearch(filter)} label={label} />
    </Box>
  );
}

export function ThreatsPage() {
  const sum = useOverviewQuery<Summary>("/api/stats/summary");
  const n = sum.data?.data.threats;
  return (
    <section className="page overview">
      <PageTitle icon={ShieldAlert}>Tehditler</PageTitle>
      <div className="kpis" data-testid="threat-kpi">
        {sum.error && <p className="box-error">{sum.error.message}</p>}
        <div className="kpi">
          <span className="muted">Tehdit</span>
          <strong className={n ? "danger" : undefined}>{n === undefined ? "–" : formatCount(n)}</strong>
        </div>
      </div>
      <div className="grid">
        <Breakdown title="Alt tipe göre" dim="subtype" testId="threat-subtype" />
        <Breakdown title="Şiddete göre" dim="severity" testId="threat-severity" colored />
      </div>
      <TableBox title="En çok tetiklenen imzalar" dim="signature" testId="threat-signatures" field={null} label="İmza" limit={20} />
      <div className="grid">
        <TableBox title="Kaynak IP'ler" dim="srcip" testId="threat-srcip" field="srcip" label="Kaynak IP" limit={10} />
        <TableBox title="Hedef/etkilenen IP'ler" dim="dstip" testId="threat-dstip" field="dstip" label="Hedef IP" limit={10} />
      </div>
    </section>
  );
}
