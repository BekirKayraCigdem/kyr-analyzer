import { useT } from "../../../i18n";
import { Link, useSearchParams } from "react-router";
import type { TypeCount } from "../../../api/types";
import { Box } from "../../../components/Box";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount } from "../../../lib/format";
import { LOG_TABS, tabCount } from "../../logs/tabs";

export function LogTabsWidget({ title }: { title?: string }) {
  const { t } = useT();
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
    <Box title={title ?? t("ov.cat.logtabs")} testId="widget-logtabs" isLoading={q.isLoading} error={q.error} empty={counts.length === 0}>
      <p className="muted">{t("ov.last24h")}</p>
      <ul className="toplist">
        {LOG_TABS.map((tab) => (
          <li key={tab.id}>
            <Link to={href(tab.id)}>
              {t(tab.labelKey)} <span className="muted">{formatCount(tabCount(tab, counts))}</span>
            </Link>
          </li>
        ))}
      </ul>
    </Box>
  );
}
