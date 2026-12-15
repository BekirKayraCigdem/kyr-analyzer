import { CATALOG } from "../layout";
import { Link } from "react-router";
import type { TypeCount } from "../../../api/types";
import { Box } from "../../../components/Box";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount } from "../../../lib/format";
import { LOG_TABS, tabCount } from "../../logs/tabs";

export function LogTabsWidget({ title = CATALOG.logtabs.name }: { title?: string }) {
  const q = useOverviewQuery<TypeCount[]>("/api/logs/counts");
  const counts = Array.isArray(q.data?.data) ? q.data.data : [];
  return (
    <Box title={title} testId="widget-logtabs" isLoading={q.isLoading} error={q.error} empty={counts.length === 0}>
      <ul className="toplist">
        {LOG_TABS.map((t) => (
          <li key={t.id}>
            <Link to={`/logs?tab=${t.id}`}>
              {t.label} <span className="muted">{formatCount(tabCount(t, counts))}</span>
            </Link>
          </li>
        ))}
      </ul>
    </Box>
  );
}
