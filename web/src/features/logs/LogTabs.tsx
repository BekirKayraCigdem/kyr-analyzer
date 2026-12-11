import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { TypeCount } from "../../api/types";
import { LOG_TABS, tabCount, type LogTabId, type TrafficSub } from "./tabs";

type Props = { active: LogTabId; sub: TrafficSub; onTab: (id: LogTabId) => void; onSub: (s: TrafficSub) => void };

const nf = new Intl.NumberFormat("tr-TR", { useGrouping: true });
const SUBS: { id: TrafficSub; label: string }[] = [
  { id: "all", label: "Hepsi" },
  { id: "forward", label: "Forward" },
  { id: "local", label: "Local" },
];

export function LogTabs({ active, sub, onTab, onSub }: Props) {
  const counts = useQuery({
    queryKey: ["log-counts"],
    queryFn: () => apiGet<{ data: TypeCount[] }>("/api/logs/counts").then((r) => r.data),
    refetchInterval: 60_000,
  });
  return (
    <>
      <div className="log-tabs" role="tablist">
        {LOG_TABS.map((t) => (
          <button key={t.id} type="button" role="tab" aria-selected={t.id === active} onClick={() => onTab(t.id)}>
            {Array.isArray(counts.data) ? `${t.label} ${nf.format(tabCount(t, counts.data))}` : t.label}
          </button>
        ))}
      </div>
      {active === "traffic" && (
        <div className="log-subtabs" role="group" aria-label="Trafik alt türü">
          {SUBS.map((s) => (
            <button key={s.id} type="button" aria-pressed={s.id === sub} onClick={() => onSub(s.id)}>
              {s.label}
            </button>
          ))}
        </div>
      )}
    </>
  );
}
