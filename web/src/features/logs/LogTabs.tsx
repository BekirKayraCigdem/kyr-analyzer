import { useQuery } from "@tanstack/react-query";
import { useT, type TKey } from "../../i18n";
import { formatInt } from "../../lib/format";
import { apiGet } from "../../api/client";
import type { TypeCount } from "../../api/types";
import { LOG_TABS, tabCount, type LogTabId, type TrafficSub } from "./tabs";

type Props = { active: LogTabId; sub: TrafficSub; onTab: (id: LogTabId) => void; onSub: (s: TrafficSub) => void };

const SUBS: { id: TrafficSub; label: TKey }[] = [
  { id: "all", label: "nav.logtab.all" },
  { id: "forward", label: "log.sub.forward" },
  { id: "local", label: "log.sub.local" },
];

export function LogTabs({ active, sub, onTab, onSub }: Props) {
  const { t } = useT();
  const counts = useQuery({
    queryKey: ["log-counts"],
    queryFn: () => apiGet<{ data: TypeCount[] }>("/api/logs/counts").then((r) => r.data),
    refetchInterval: 60_000,
  });
  return (
    <>
      <div className="log-tabs" role="tablist">
        {LOG_TABS.map((tab) => (
          <button key={tab.id} type="button" role="tab" aria-selected={tab.id === active} onClick={() => onTab(tab.id)}>
            {Array.isArray(counts.data) ? `${t(tab.labelKey)} ${formatInt(tabCount(tab, counts.data))}` : t(tab.labelKey)}
          </button>
        ))}
      </div>
      {active === "traffic" && (
        <div className="log-subtabs" role="group" aria-label={t("log.subGroup")}>
          {SUBS.map((s) => (
            <button key={s.id} type="button" aria-pressed={s.id === sub} onClick={() => onSub(s.id)}>
              {t(s.label)}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
