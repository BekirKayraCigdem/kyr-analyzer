import type { TopRow } from "../../api/types";
import { IpLink } from "../ip/IpLink";
import { localizeTitle } from "./layout";
import { useT } from "../../i18n";
import { formatBytes, formatCount } from "../../lib/format";
import { Box } from "../../components/Box";
import { useOverviewQuery } from "../../components/useOverviewQuery";

export type TopMetric = "logs" | "sessions" | "bytes";

export function TopList({ title, dim, metric, limit = 10 }: { title?: string; dim: string; metric: TopMetric; limit?: number }) {
  const { t } = useT();
  const q = useOverviewQuery<TopRow[]>("/api/stats/top", { dim, metric, limit: String(limit) });
  const rows = q.data?.data ?? [];
  const val = (r: TopRow) => {
    if (metric === "bytes") return formatBytes(r.sent_bytes + r.rcvd_bytes);
    return formatCount(metric === "sessions" ? r.sessions : r.logs);
  };
  return (
    <Box title={localizeTitle(title, t) ?? t("ov.cat.top")} testId={`top-${dim}`} isLoading={q.isLoading} error={q.error} empty={rows.length === 0}>
      <ol className="toplist">
        {rows.map((r) => (
          <li key={r.key}>
            <span>{r.key ? <IpLink ip={r.key} /> : "—"}</span>
            <span className="muted">{val(r)}</span>
          </li>
        ))}
      </ol>
    </Box>
  );
}
