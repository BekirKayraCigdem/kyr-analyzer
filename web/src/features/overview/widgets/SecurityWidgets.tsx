import { useQuery } from "@tanstack/react-query";
import { Link, useNavigate } from "react-router";
import { apiGet } from "../../../api/client";
import type { Envelope } from "../../../api/types";
import { Panel } from "../../../components/Panel";
import { SeverityBadge } from "../../../components/SeverityBadge";
import { BarList } from "../../../components/ui/viz/BarList";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { useT } from "../../../i18n";
import { filterToSearch } from "../../../lib/filter";
import { formatAgo, formatCount, formatDateTime } from "../../../lib/format";
import { useGlobalFilter } from "../../../lib/useGlobalFilter";
import { useNow } from "../../../lib/useNow";
import { userLabel } from "../../../lib/users";
import { isActive, kindTitle, subject, type AnomalyList } from "../../anomalies/anomaly";
import type { EntityRisk } from "../../anomalies/Entities";
import { BANS_KEY, type BanState } from "../../bans/bans";
import { IpLink } from "../../ip/IpLink";
import type { WebOverview, WebRow, WebUser } from "../../web/web";

type Props = { title?: string; limit: number };
const RANK: Record<string, number> = { critical: 0, high: 1, medium: 2, low: 3 };
const listCls = "m-0 grid list-none gap-2 p-0 text-sm";
const rowCls = "flex items-center justify-between gap-3";

// Web kullanımı sayfasının ilk satırları; tıklanınca o sayfa aynı seçimle açılır.
export function WebWidget({ title, dim, limit }: Props & { dim: "site" | "who" | "cat" }) {
  const { t } = useT();
  const navigate = useNavigate();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<WebOverview>("/api/web/overview");
  const d = q.data?.data;
  const rows = (dim === "site" ? d?.sites : dim === "cat" ? d?.cats : d?.users) ?? [];
  const heading = title ?? t(`ov.web.${dim}`);
  const open = (key: string) => {
    const p = filterToSearch(filter);
    p.set(dim, key);
    navigate(`/web?${p.toString()}`);
  };
  const name = (r: WebRow | WebUser) => ("name" in r ? userLabel(r).title : r.key);
  return (
    <Panel title={heading} testId={`widget-web-${dim}`} isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0} emptyText={t("web.noVisits")}>
      <BarList aria-label={heading} valueFormatter={formatCount} data={rows.slice(0, limit).map((r) => ({ id: r.key, name: name(r), value: r.count, onClick: () => open(r.key) }))} />
    </Panel>
  );
}

export function RiskWidget({ title, limit }: Props) {
  const { t } = useT();
  const q = useOverviewQuery<EntityRisk[]>("/api/risk/entities");
  const rows = (q.data?.data ?? []).slice(0, limit);
  return (
    <Panel title={title ?? t("ov.cat.risk")} testId="widget-risk" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0} emptyText={t("ent.empty")} aside={<Link to="/anomalies?tab=entities" className="text-xs">{t("ov.openPage")}</Link>}>
      <ul className={listCls}>
        {rows.map((r) => (
          <li key={r.ip} className={rowCls}>
            <span className="min-w-0 truncate"><IpLink ip={r.ip} /> <span className="text-xs text-muted">{t(r.internal ? "ent.internal" : "ent.external")}</span></span>
            <span className="flex items-center gap-2">
              <span aria-hidden="true" className="h-1.5 w-20 overflow-hidden rounded-full bg-surface-2"><span className="block h-full rounded-full bg-danger" style={{ width: `${r.score}%` }} /></span>
              <strong className="num w-7 text-right">{r.score}</strong>
            </span>
          </li>
        ))}
      </ul>
    </Panel>
  );
}

export function AnomaliesWidget({ title, limit }: Props) {
  const { t } = useT();
  const now = useNow(30_000);
  const q = useOverviewQuery<AnomalyList>("/api/anomalies");
  const rows = (q.data?.data.items ?? []).filter(isActive).sort((a, b) => (RANK[a.severity] ?? 4) - (RANK[b.severity] ?? 4) || b.last_seen - a.last_seen).slice(0, limit);
  return (
    <Panel title={title ?? t("ov.cat.anoms")} testId="widget-anoms" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0} emptyText={t("ov.anoms.none")} aside={<Link to="/anomalies" className="text-xs">{t("ov.openPage")}</Link>}>
      <ul className={listCls}>
        {rows.map((a) => (
          <li key={a.id} className={rowCls}>
            <span className="flex min-w-0 items-center gap-2">
              <SeverityBadge level={a.severity} />
              <span className="truncate" title={`${kindTitle(a.kind, t)} · ${subject(a.kind, a.entity)}`}>{kindTitle(a.kind, t)} · {subject(a.kind, a.entity)}</span>
            </span>
            <time className="num shrink-0 text-xs text-muted" title={formatDateTime(a.last_seen)}>{formatAgo(a.last_seen, now)}</time>
          </li>
        ))}
      </ul>
    </Panel>
  );
}

export function BansWidget({ title, limit }: Props) {
  const { t } = useT();
  const q = useQuery({ queryKey: BANS_KEY, queryFn: () => apiGet<Envelope<BanState>>("/api/bans"), refetchInterval: 30_000, retry: false });
  const all = q.data?.data.active ?? [];
  return (
    <Panel title={title ?? t("ov.cat.bans")} description={q.data ? t("ov.bans.count", { n: formatCount(all.length) }) : undefined} testId="widget-bans" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={all.length === 0} emptyText={t("ov.bans.none")} aside={<Link to="/bans" className="text-xs">{t("ov.openPage")}</Link>}>
      <ul className={listCls}>
        {all.slice(0, limit).map((b) => (
          <li key={b.id} className={rowCls}>
            <span className="min-w-0 truncate"><IpLink ip={b.ip} /> <span className="text-xs text-muted">{b.kind ? kindTitle(b.kind, t) : b.note}</span></span>
            <span className="num shrink-0 text-xs text-muted">{b.expires_at ? formatDateTime(b.expires_at) : t("bans.forever")}</span>
          </li>
        ))}
      </ul>
    </Panel>
  );
}
