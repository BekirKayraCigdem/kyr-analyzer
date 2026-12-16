import { useQuery } from "@tanstack/react-query";
import { useT, type TKey } from "../../i18n";
import { cn } from "../../lib/cn";
import { formatInt } from "../../lib/format";
import { apiGet } from "../../api/client";
import type { TypeCount } from "../../api/types";
import { Segmented } from "../../components/ui/segmented";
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
    <div className="flex flex-wrap items-center gap-2">
      <div role="tablist" aria-label={t("log.tabsLabel")} className="flex max-w-full gap-1 overflow-x-auto rounded-full border border-border bg-surface p-0.5">
        {LOG_TABS.map((tab) => (
          <button
            key={tab.id}
            type="button"
            role="tab"
            aria-selected={tab.id === active}
            onClick={() => onTab(tab.id)}
            className={cn(
              "h-7 shrink-0 whitespace-nowrap rounded-full border-0 px-3 py-0 text-sm font-medium shadow-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accent",
              tab.id === active ? "bg-accent/15 text-accent-text" : "bg-transparent text-muted hover:text-fg",
            )}
          >
            {Array.isArray(counts.data) ? `${t(tab.labelKey)} ${formatInt(tabCount(tab, counts.data))}` : t(tab.labelKey)}
          </button>
        ))}
      </div>
      {active === "traffic" && (
        <Segmented value={sub} onChange={onSub} label={t("log.subGroup")} options={SUBS.map((s) => ({ value: s.id, label: t(s.label) }))} />
      )}
    </div>
  );
}
