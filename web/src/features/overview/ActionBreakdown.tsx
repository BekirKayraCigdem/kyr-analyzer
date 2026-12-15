import type { TopRow } from "../../api/types";
import { useT } from "../../i18n";
import { formatCount, formatMax1 } from "../../lib/format";
import { Box } from "../../components/Box";
import { useOverviewQuery } from "../../components/useOverviewQuery";

export function ActionBreakdown({ title }: { title?: string }) {
  const { t } = useT();
  const q = useOverviewQuery<TopRow[]>("/api/stats/top", { dim: "action", metric: "logs" });
  const rows = q.data?.data ?? [];
  const total = rows.reduce((a, r) => a + r.logs, 0);
  return (
    <Box title={title ?? t("ov.cat.actions")} testId="actions" isLoading={q.isLoading} error={q.error} empty={total === 0}>
      <ul className="toplist">
        {rows.map((r) => (
          <li key={r.key}>
            <span>{r.key || "—"}</span>
            <span className="muted">
              {formatMax1((r.logs / total) * 100)}% · {formatCount(r.logs)}
            </span>
          </li>
        ))}
      </ul>
    </Box>
  );
}
