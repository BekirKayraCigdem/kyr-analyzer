import { useT } from "../../../i18n";
import { Link, useSearchParams } from "react-router";
import type { TypeCount } from "../../../api/types";
import { Panel } from "../../../components/Panel";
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
    <Panel title={title ?? t("ov.cat.logtabs")} testId="widget-logtabs" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={counts.length === 0}>
      <div className="grid gap-3">
        <p className="m-0 text-xs text-muted">{t("ov.last24h")}</p>
        <ul className="toplist m-0 grid list-none gap-1 p-0 text-sm">
          {LOG_TABS.map((tab) => (
            <li key={tab.id}>
              <Link to={href(tab.id)} className="flex items-center justify-between gap-3 rounded-control px-2 py-1.5 text-fg no-underline hover:bg-surface-2">
                <span>{t(tab.labelKey)}</span>
                <span className="num text-muted">{formatCount(tabCount(tab, counts))}</span>
              </Link>
            </li>
          ))}
        </ul>
      </div>
    </Panel>
  );
}
