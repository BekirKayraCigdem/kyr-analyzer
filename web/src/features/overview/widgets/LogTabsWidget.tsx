import { CATALOG } from "../layout";
import { Link, useSearchParams } from "react-router";
import type { TypeCount } from "../../../api/types";
import { Box } from "../../../components/Box";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount } from "../../../lib/format";
import { LOG_TABS, tabCount } from "../../logs/tabs";

export function LogTabsWidget({ title = CATALOG.logtabs.name }: { title?: string }) {
  const q = useOverviewQuery<TypeCount[]>("/api/logs/counts");
  const [search] = useSearchParams();
  const counts = Array.isArray(q.data?.data) ? q.data.data : [];
  // Küresel aralık/cihaz korunur; ip süzgeci taşınmaz.
  const href = (tab: string) => {
    const p = new URLSearchParams(search);
    p.delete("ip");
    if (tab === "all") p.delete("tab");
    else p.set("tab", tab);
    const qs = p.toString();
    return qs ? `/logs?${qs}` : "/logs";
  };
  return (
    <Box title={title} testId="widget-logtabs" isLoading={q.isLoading} error={q.error} empty={counts.length === 0}>
      <p className="muted">Son 24 saat</p>
      <ul className="toplist">
        {LOG_TABS.map((t) => (
          <li key={t.id}>
            <Link to={href(t.id)}>
              {t.label} <span className="muted">{formatCount(tabCount(t, counts))}</span>
            </Link>
          </li>
        ))}
      </ul>
    </Box>
  );
}
