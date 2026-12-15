import { useT } from "../../../i18n";
import type { ThreatRow } from "../../../api/types";
import { Box } from "../../../components/Box";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount } from "../../../lib/format";
import { IpLink } from "../../ip/IpLink";

const IP_DIMS = new Set(["srcip", "dstip"]);

export function ThreatsWidget({ title, dim, limit }: { title?: string; dim: string; limit: number }) {
  const { t } = useT();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit) });
  const rows = q.data?.data ?? [];
  return (
    <Box title={title ?? t("ov.cat.threats")} testId={`widget-threats-${dim}`} isLoading={q.isLoading} error={q.error} empty={rows.length === 0}>
      <ol className="toplist">
        {rows.map((r) => (
          <li key={r.key}>
            <span>{IP_DIMS.has(dim) && r.key ? <IpLink ip={r.key} /> : r.key || "—"}</span>
            <span className="muted">{formatCount(r.logs)}</span>
          </li>
        ))}
      </ol>
    </Box>
  );
}
