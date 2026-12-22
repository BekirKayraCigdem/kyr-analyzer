import type { TopRow } from "../../api/types";
import { useHostName } from "../ip/HostNames";
import { useIpCard, isValidIp } from "../ip/useIpCard";
import { localizeTitle } from "./layout";
import { useT } from "../../i18n";
import { formatBytes, formatCount } from "../../lib/format";
import { Panel } from "../../components/Panel";
import { BarList } from "../../components/ui/viz/BarList";
import { useOverviewQuery } from "../../components/useOverviewQuery";

export type TopMetric = "logs" | "sessions" | "bytes";

export function TopList({ title, dim, metric, limit = 10 }: { title?: string; dim: string; metric: TopMetric; limit?: number }) {
  const { t } = useT();
  const ip = useIpCard();
  const hostName = useHostName();
  const q = useOverviewQuery<TopRow[]>("/api/stats/top", { dim, metric, limit: String(limit) });
  const rows = q.data?.data ?? [];
  const val = (r: TopRow) => (metric === "bytes" ? r.sent_bytes + r.rcvd_bytes : metric === "sessions" ? r.sessions : r.logs);
  const heading = localizeTitle(title, t) ?? t("ov.cat.top");
  const isIp = dim === "srcip" || dim === "dstip";
  // BarList ad ile anahtarlar: boş anahtarlar "—" olarak tek satırda birleşir.
  const merged = new Map<string, { name: string; hint?: string; value: number; onClick?: () => void }>();
  for (const r of rows) {
    const name = r.key || "—";
    const cur = merged.get(name);
    if (cur) cur.value += val(r);
    else merged.set(name, { name, hint: isIp ? hostName(r.key) : undefined, value: val(r), onClick: isIp && r.key && isValidIp(r.key) ? () => ip.open(r.key) : undefined });
  }
  return (
    <Panel title={heading} testId={`top-${dim}`} isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0}>
      <BarList aria-label={heading} data={[...merged.values()]} valueFormatter={metric === "bytes" ? formatBytes : formatCount} />
    </Panel>
  );
}
