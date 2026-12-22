import { useT } from "../../../i18n";
import type { ThreatKind } from "../../threats/kind";
import type { ThreatRow } from "../../../api/types";
import { Panel } from "../../../components/Panel";
import { BarList } from "../../../components/ui/viz/BarList";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount } from "../../../lib/format";
import { useHostName } from "../../ip/HostNames";
import { isValidIp, useIpCard } from "../../ip/useIpCard";

const IP_DIMS = new Set(["srcip", "dstip"]);

export function ThreatsWidget({ title, dim, limit, kind = "attack" }: { title?: string; dim: string; limit: number; kind?: ThreatKind }) {
  const { t } = useT();
  const q = useOverviewQuery<ThreatRow[]>("/api/threats/top", { dim, limit: String(limit), threats: kind });
  const rows = q.data?.data ?? [];
  const ip = useIpCard();
  const hostName = useHostName();
  const heading = title ?? t(`threats.tab.${kind}`);
  const merged = new Map<string, { name: string; hint?: string; value: number; onClick?: () => void }>();
  for (const r of rows) {
    const name = r.key || "—";
    const cur = merged.get(name);
    if (cur) cur.value += r.logs;
    else merged.set(name, { name, hint: IP_DIMS.has(dim) ? hostName(r.key) : undefined, value: r.logs, onClick: IP_DIMS.has(dim) && r.key && isValidIp(r.key) ? () => ip.open(r.key) : undefined });
  }
  return (
    <Panel title={heading} testId={`widget-threats-${dim}`} isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0} emptyText={t(`threats.empty.${kind}`)}>
      <BarList aria-label={heading} data={[...merged.values()]} valueFormatter={formatCount} color="bg-danger/20" />
    </Panel>
  );
}
