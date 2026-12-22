import { Link } from "react-router";
import { Panel } from "../../components/Panel";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { useT } from "../../i18n";
import { filterToSearch } from "../../lib/filter";
import { formatCount } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { userLabel } from "../../lib/users";
import { IpLink } from "../ip/IpLink";
import { isValidIp } from "../ip/useIpCard";
import type { ThreatKind } from "./kind";
import { logsLink } from "./ThreatTable";

export type ThreatUser = {
  key: string; name: string; department: string; host: string; ips: string[];
  events: number; blocked: number; passed: number; severe: number; signature: string; signatures: number; last: number;
};

// En çok güvenlik kaydı olan kullanıcılar; adı loglarda yoksa yerel cihaz adresi yazılır.
export function ThreatUsers({ title, limit = 10, className, kind = "policy" }: { title?: string; kind?: ThreatKind; limit?: number; className?: string }) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const q = useOverviewQuery<ThreatUser[]>("/api/threats/users", { limit: String(limit), threats: kind });
  const rows = q.data?.data ?? [];
  const global = filterToSearch(filter);
  return (
    <Panel title={title ?? t(`threats.users.${kind}`)} description={t("threats.users.desc")} testId="threat-users" className={className} isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={rows.length === 0} emptyText={t(`threats.empty.${kind}`)} bodyClassName="p-0 pt-3">
      <Table>
        <TableHeader>
          <TableRow>
            <TableHead>{t("web.user")}</TableHead>
            <TableHead>{t("threats.users.top")}</TableHead>
            <TableHead className="text-right">{t("threats.events")}</TableHead>
            <TableHead className="text-right">{t("web.blocked")}</TableHead>
            <TableHead className="text-right">{t("threats.users.passed")}</TableHead>
            <TableHead>{t("threats.users.address")}</TableHead>
          </TableRow>
        </TableHeader>
        <TableBody>
          {rows.map((u) => {
            const l = userLabel(u);
            const ip = isValidIp(u.key) ? u.key : u.ips[0];
            return (
              <TableRow key={u.key}>
                <TableCell>
                  <Link to={logsLink(global, isValidIp(u.key) ? "srcip" : null, u.key)} title={t("threats.openLogs")} className="font-medium text-fg no-underline hover:underline">{l.title}</Link>
                  {(l.sub || u.department) && <div className="text-xs text-muted">{[l.sub, u.department].filter(Boolean).join(" · ")}</div>}
                </TableCell>
                <TableCell className="max-w-56 truncate text-sm" title={u.signature}>
                  {u.signature || "—"}
                  {u.signatures > 1 && <span className="text-xs text-muted"> {t("threats.users.more", { n: u.signatures - 1 })}</span>}
                </TableCell>
                <TableCell className="num text-right">{formatCount(u.events)}</TableCell>
                <TableCell className="num text-right">{formatCount(u.blocked)}</TableCell>
                <TableCell className={u.passed > 0 ? "num text-right font-semibold text-danger-text" : "num text-right text-muted"}>{formatCount(u.passed)}</TableCell>
                <TableCell>{ip ? <IpLink ip={ip} bare /> : "—"}</TableCell>
              </TableRow>
            );
          })}
        </TableBody>
      </Table>
    </Panel>
  );
}
