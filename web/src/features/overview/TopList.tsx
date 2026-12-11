import type { TopRow } from "../../api/types";
import { IpLink } from "../ip/IpLink";
import { formatBytes, formatCount } from "../../lib/format";
import { Box } from "../../components/Box";
import { useOverviewQuery } from "../../components/useOverviewQuery";

export function TopList({ title, dim, metric }: { title: string; dim: string; metric: "logs" | "bytes" }) {
  const q = useOverviewQuery<TopRow[]>("/api/stats/top", { dim, metric, limit: "10" });
  const rows = q.data?.data ?? [];
  const val = (r: TopRow) => (metric === "bytes" ? formatBytes(r.sent_bytes + r.rcvd_bytes) : formatCount(r.logs));
  return (
    <Box title={title} testId={`top-${dim}`} isLoading={q.isLoading} error={q.error} empty={rows.length === 0}>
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
