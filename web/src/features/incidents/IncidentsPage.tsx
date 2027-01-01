import { useState } from "react";
import { Eye, Flame, Siren, ShieldCheck, UserCheck } from "lucide-react";
import { Link, useNavigate } from "react-router";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { Input } from "../../components/ui/input";
import { PageHeader } from "../../components/ui/page-header";
import { Segmented } from "../../components/ui/segmented";
import { Distribution, SEV_BG } from "../../components/ui/viz/Distribution";
import { StatCard } from "../../components/ui/stat-card";
import { EmptyState } from "../../components/ui/states";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { useT } from "../../i18n";
import { formatAgo, formatDateTime, formatInt } from "../../lib/format";
import { useNow } from "../../lib/useNow";
import { kindTitle } from "../anomalies/anomaly";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { useHostName } from "../ip/HostNames";
import { INCIDENTS, keyText, STATUS_VARIANT, statusText, typeKey, type Incident } from "./incident";

type View = "open" | "mine" | "closed";
const RANK: Record<string, number> = { critical: 4, high: 3, medium: 2, low: 1 };

export function IncidentsPage() {
  const { t, lang } = useT();
  const { me } = useMe();
  const navigate = useNavigate();
  const now = useNow(30_000);
  const [view, setView] = useState<View>("open");
  const [search, setSearch] = useState("");
  const q = useOverviewQuery<Incident[]>(INCIDENTS);
  const devs = useDevices().data?.data;
  const hostName = useHostName();
  const device = (id: string) => {
    const d = devs?.find((x) => x.devid === id);
    return d ? deviceName(d) : id;
  };
  const list = q.data?.data ?? [];
  const open = list.filter((x) => x.status !== "closed");
  const mine = open.filter((x) => me && x.assignee === me.username);
  const inView = view === "closed" ? list.filter((x) => x.status === "closed") : view === "mine" ? mine : open;
  const needle = search.trim().toLocaleLowerCase(lang);
  const rows = inView
    .filter((x) => !needle || [`#${x.number}`, t(typeKey(x.type)), keyText(x.subject), hostName(x.subject), x.assignee, ...x.devids.map(device), ...x.kinds.map((k) => kindTitle(k, t))].some((s) => s.toLocaleLowerCase(lang).includes(needle)))
    // Açık işte önce ağır olan, kapananda önce yeni olan gelir.
    .sort((a, b) => (view === "closed" ? 0 : (RANK[b.severity] ?? 0) - (RANK[a.severity] ?? 0)) || b.last_seen - a.last_seen);
  const n = (v: number) => (q.data ? formatInt(v) : "–");
  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={Siren} title={t("nav.incidents")} summary={t("inc.summary")} />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Siren} tone={open.some((x) => x.status === "new") ? "danger" : "success"} label={t("inc.kpi.new")} value={n(open.filter((x) => x.status === "new").length)} />
        <StatCard icon={Eye} tone="warning" label={t("inc.kpi.investigating")} value={n(open.filter((x) => x.status === "investigating").length)} />
        <StatCard icon={Flame} tone={open.some((x) => (RANK[x.severity] ?? 0) >= 3) ? "danger" : "success"} label={t("inc.kpi.severe")} value={n(open.filter((x) => (RANK[x.severity] ?? 0) >= 3).length)} />
        <StatCard icon={UserCheck} onClick={() => setView("mine")} label={t("inc.kpi.mine")} value={n(mine.length)} />
      </div>
      <Distribution title={t("inc.bySeverity")} items={(["critical", "high", "medium", "low"] as const).map((s) => ({ label: t(`sev.${s}`), value: open.filter((x) => x.severity === s).length, color: SEV_BG[s] }))} />
      <Input type="search" aria-label={t("inc.search")} placeholder={t("inc.search")} value={search} onChange={(e) => setSearch(e.target.value)} className="max-w-sm" />
      <Panel
        title={t("inc.list")}
        description={t("inc.list.desc")}
        testId="incident-list"
        isLoading={q.isLoading}
        error={q.data ? null : q.error}
        onRetry={() => void q.refetch()}
        bodyClassName="overflow-x-auto p-0 pt-3"
        aside={
          <Segmented<View>
            label={t("inc.list")}
            value={view}
            onChange={setView}
            options={[
              { value: "open", label: t("anom.view.active") },
              { value: "mine", label: t("inc.kpi.mine") },
              { value: "closed", label: t("anom.view.closed") },
            ]}
          />
        }
      >
        {rows.length === 0 ? (
          <EmptyState icon={<ShieldCheck size={24} />} title={t(needle ? "inc.noMatch" : view === "closed" ? "inc.emptyClosed" : "inc.empty")} body={needle ? undefined : t("inc.emptyBody")} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("anom.colSev")}</TableHead>
                <TableHead>{t("inc.col.what")}</TableHead>
                <TableHead>{t("inc.col.findings")}</TableHead>
                <TableHead>{t("anom.device")}</TableHead>
                <TableHead>{t("anom.last")}</TableHead>
                <TableHead>{t("inc.col.assignee")}</TableHead>
                <TableHead>{t("common.status")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((x) => (
                <TableRow key={x.id} data-testid="incident-row" className="cursor-pointer" onClick={() => navigate(`/incidents/${x.id}`)}>
                  <TableCell><SeverityBadge level={x.severity} /></TableCell>
                  <TableCell className="min-w-52">
                    <Link to={`/incidents/${x.id}`} onClick={(e) => e.stopPropagation()} className="text-sm font-medium text-fg no-underline hover:underline">{t(typeKey(x.type))}</Link>
                    <div className="text-xs text-muted">{[`#${x.number}`, keyText(x.subject), hostName(x.subject)].filter(Boolean).join(" · ")}</div>
                  </TableCell>
                  <TableCell className="min-w-52">
                    <span className="num text-sm font-medium">{formatInt(x.findings)}</span>
                    <div className="text-xs text-muted">{x.kinds.map((k) => kindTitle(k, t)).join(", ")}</div>
                  </TableCell>
                  <TableCell className="text-sm">{x.devids.map(device).join(", ")}</TableCell>
                  <TableCell className="whitespace-nowrap"><time title={formatDateTime(x.last_seen)} className="num text-sm">{formatAgo(x.last_seen, now)}</time></TableCell>
                  <TableCell className="text-sm">{x.assignee || <span className="text-muted">{t("inc.nobody")}</span>}</TableCell>
                  <TableCell><Badge variant={STATUS_VARIANT[x.status]}>{statusText(x, t)}</Badge></TableCell>
                </TableRow>
              ))}
            </TableBody>
          </Table>
        )}
      </Panel>
    </section>
  );
}
