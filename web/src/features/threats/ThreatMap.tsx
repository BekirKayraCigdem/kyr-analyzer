import { useCallback, useMemo } from "react";
import { useNavigate } from "react-router";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { WorldMap } from "../../components/ui/viz/WorldMap";
import type { ThreatRow } from "../../api/types";
import { useT } from "../../i18n";
import { filterToSearch } from "../../lib/filter";
import { logQueryToSearch } from "../../lib/logQuery";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { Panel } from "./Panel";

// Güvenlik sekmesinde, kaynak ülke süzgeciyle Log Gezgini adresi (global aralık/cihaz korunur).
export function countryLogsLink(global: URLSearchParams, cc: string): string {
  const p = logQueryToSearch({ filters: [{ field: "srccountry", op: "eq", value: cc }], q: "", cols: [] }, global);
  p.set("tab", "security");
  return `/logs?${p.toString()}`;
}

// Kaynak ülkeler: /api/stats/top dim=srccountry, yalnız utm (tehdit) kayıtları.
export function ThreatMap() {
  const { t } = useT();
  const navigate = useNavigate();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatRow[]>("/api/stats/top", { dim: "srccountry", type: "utm", metric: "logs", limit: "100" });
  const data = useMemo(() => (q.data?.data ?? []).filter((r) => r.key !== "").map((r) => ({ cc: r.key, value: r.logs })), [q.data]);
  const onSelect = useCallback((cc: string) => navigate(countryLogsLink(filterToSearch(filter), cc)), [navigate, filter]);
  return (
    <Panel title={t("threats.map")} testId="threat-map" q={q} empty={data.length === 0} className="lg:col-span-2">
      <WorldMap data={data} onSelect={onSelect} />
    </Panel>
  );
}
