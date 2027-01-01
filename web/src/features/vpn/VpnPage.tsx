import { useMemo, useState } from "react";
import { Download, KeyRound, MonitorCheck, History, ShieldX, Users } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import type { Device } from "../../api/types";
import { Panel } from "../../components/Panel";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { PageHeader } from "../../components/ui/page-header";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { BarList } from "../../components/ui/viz/BarList";
import { SparkArea } from "../../components/ui/viz/SparkArea";
import { useT, type TKey } from "../../i18n";
import { downloadText, toCsv } from "../../lib/csv";
import { filterToSearch } from "../../lib/filter";
import { formatBytes, formatCount, formatDateTime, formatDuration, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { userLabel } from "../../lib/users";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { countryFlag, countryName } from "../ip/country";
import { IpLink } from "../ip/IpLink";
import { failSeries, matches, tunnels, typeName, type VpnFail, type VpnFails, type VpnSession, type VpnSessions } from "./vpn";

const TABS = ["active", "history", "fails", "tunnels"] as const;
type Tab = (typeof TABS)[number];
const NO_DEVICES: Device[] = [];
const NO_SESSIONS: VpnSession[] = [];
const ST: Record<VpnSession["status"], { key: TKey; variant: "success" | "neutral" | "warning" }> = {
  active: { key: "vpn.st.active", variant: "success" },
  closed: { key: "vpn.st.closed", variant: "neutral" },
  unknown: { key: "vpn.st.unknown", variant: "warning" },
};

function Remote({ ip, cc }: { ip: string; cc?: string }) {
  return (
    <div className="grid justify-items-start gap-0.5">
      <IpLink ip={ip} />
      {cc && <span className="text-xs text-muted">{countryFlag(cc)} {countryName(cc)}</span>}
    </div>
  );
}

function Person({ s }: { s: { key: string; name?: string } }) {
  const l = userLabel({ key: s.key, name: s.name ?? "", host: "" });
  return (
    <>
      <span className="text-sm font-medium break-all">{l.title}</span>
      {l.sub && <span className="block text-xs text-muted">{l.sub}</span>}
    </>
  );
}

function SessionTable({ rows, device, history }: { rows: VpnSession[]; device: (id: string) => string; history?: boolean }) {
  const { t } = useT();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t("vpn.col.user")}</TableHead>
          <TableHead>{t("vpn.col.remote")}</TableHead>
          <TableHead>{t("vpn.col.inner")}</TableHead>
          <TableHead>{t("vpn.col.device")}</TableHead>
          <TableHead>{t("vpn.col.type")}</TableHead>
          <TableHead>{t("vpn.col.start")}</TableHead>
          {history && <TableHead>{t("vpn.col.end")}</TableHead>}
          <TableHead className="text-right">{t("vpn.col.duration")}</TableHead>
          <TableHead className="text-right">{t("vpn.col.bytes")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((s, i) => (
          <TableRow key={`${s.devid}|${s.user}|${s.remote}|${s.start}|${i}`} data-testid="vpn-row">
            <TableCell><Person s={{ key: s.user, name: s.name }} /></TableCell>
            <TableCell><Remote ip={s.remote} cc={s.cc} /></TableCell>
            <TableCell><IpLink ip={s.inner} /></TableCell>
            <TableCell className="text-sm">{device(s.devid)}</TableCell>
            <TableCell className="whitespace-nowrap text-sm text-muted">{typeName(s.type) || "–"}</TableCell>
            <TableCell className="num whitespace-nowrap">{s.start ? formatDateTime(s.start) : "–"}</TableCell>
            {history && (
              <TableCell className="num whitespace-nowrap" title={s.status === "closed" ? s.reason : undefined}>
                {s.status === "closed" ? formatDateTime(s.end) : <Badge variant={ST[s.status].variant}>{t(ST[s.status].key)}</Badge>}
              </TableCell>
            )}
            {/* Kapanışı bilinmeyen oturumun süresi de bilinmez. */}
            <TableCell className="num whitespace-nowrap text-right">{s.start && s.status !== "unknown" ? formatDuration(s.duration) : "–"}</TableCell>
            <TableCell className="num whitespace-nowrap text-right">{s.bytes ? formatBytes(s.bytes) : "–"}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

function FailTable({ rows, kind, known }: { rows: VpnFail[]; kind: "user" | "ip"; known?: Set<string> }) {
  const { t } = useT();
  return (
    <Table>
      <TableHeader>
        <TableRow>
          <TableHead>{t(kind === "user" ? "vpn.col.user" : "vpn.col.source")}</TableHead>
          <TableHead className="text-right">{t("vpn.fails.count")}</TableHead>
          <TableHead className="text-right">{t(kind === "user" ? "vpn.fails.ips" : "vpn.fails.names")}</TableHead>
          <TableHead>{t("vpn.fails.last")}</TableHead>
        </TableRow>
      </TableHeader>
      <TableBody>
        {rows.map((r) => (
          <TableRow key={r.key}>
            <TableCell>
              {kind === "ip" ? (
                <Remote ip={r.key} cc={r.cc} />
              ) : (
                <span className="flex flex-wrap items-center gap-2">
                  <span><Person s={{ key: r.key || t("vpn.noUser"), name: r.name }} /></span>
                  {known?.has(r.key.toLowerCase()) && <Badge variant="warning" title={t("vpn.fails.realTip")}>{t("vpn.fails.real")}</Badge>}
                </span>
              )}
            </TableCell>
            <TableCell className="num text-right">{formatInt(r.count)}</TableCell>
            <TableCell className="num text-right">{formatInt(r.other)}</TableCell>
            <TableCell className="num whitespace-nowrap text-muted">{formatDateTime(r.last)}</TableCell>
          </TableRow>
        ))}
      </TableBody>
    </Table>
  );
}

export function VpnPage() {
  const { t } = useT();
  const now = useNow(60_000);
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState("");
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "active";
  const setTab = (v: string) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (v === "active") n.delete("tab");
      else n.set("tab", v);
      return n;
    });
  const devs = useDevices().data?.data ?? NO_DEVICES;
  const names = useMemo(() => new Map(devs.map((d) => [d.devid, deviceName(d)])), [devs]);
  const device = (id: string) => names.get(id) ?? id;
  const q = useOverviewQuery<VpnSessions>("/api/vpn/sessions");
  const fq = useOverviewQuery<VpnFails>("/api/vpn/fails");
  const d = q.data?.data;
  const f = fq.data?.data;
  const all = d?.sessions ?? NO_SESSIONS;
  const people = useMemo(() => all.filter((s) => s.user), [all]);
  const known = useMemo(() => new Set(people.map((s) => s.user.toLowerCase())), [people]);
  const sites = useMemo(() => tunnels(all, filter.from), [all, filter.from]);
  const shown = people.filter((s) => matches(s, search, device(s.devid)));
  const active = shown.filter((s) => s.status === "active");
  const history = [...shown].sort((a, b) => (b.start || b.end) - (a.start || a.end));
  const series = f ? failSeries(f, now) : [];
  const state = { isLoading: q.isLoading, error: q.data ? null : q.error, onRetry: () => void q.refetch() };
  const fstate = { isLoading: fq.isLoading, error: fq.data ? null : fq.error, onRetry: () => void fq.refetch() };
  const logs = filterToSearch(filter);
  logs.set("tab", "vpn");

  const exportCsv = () => {
    const cols: [TKey, (s: VpnSession) => string][] = [
      ["vpn.col.user", (s) => s.user],
      ["vpn.col.remote", (s) => s.remote],
      ["vpn.col.country", (s) => (s.cc ? countryName(s.cc) : "")],
      ["vpn.col.inner", (s) => s.inner],
      ["vpn.col.device", (s) => device(s.devid)],
      ["vpn.col.type", (s) => typeName(s.type)],
      ["vpn.col.start", (s) => (s.start ? formatDateTime(s.start) : "")],
      ["vpn.col.end", (s) => (s.status === "closed" ? formatDateTime(s.end) : t(ST[s.status].key))],
      ["vpn.col.duration", (s) => (s.start && s.status !== "unknown" ? formatDuration(s.duration) : "")],
      ["vpn.col.bytes", (s) => String(s.bytes || "")],
    ];
    downloadText("vpn.csv", toCsv(cols.map(([k]) => t(k)), history.map((s) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(s)])))));
  };

  const empty = (n: number, key: TKey) => ({ empty: n === 0, emptyText: t(search && people.length > 0 ? "vpn.noMatch" : key) });
  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={KeyRound} title={t("nav.vpn")} summary={t("vpn.summary")} />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={MonitorCheck} tone="success" onClick={() => setTab("active")} label={t("vpn.kpi.active")} value={d ? formatInt(d.active) : "–"} />
        <StatCard icon={History} onClick={() => setTab("history")} label={t("vpn.kpi.sessions")} value={d ? formatCount(d.count) : "–"} />
        <StatCard icon={Users} tone="neutral" label={t("vpn.kpi.users")} value={d ? formatCount(d.users) : "–"} />
        <StatCard icon={ShieldX} tone={f?.count ? "danger" : "success"} onClick={() => setTab("fails")} label={t("vpn.kpi.fails")} value={f ? formatCount(f.count) : "–"} spark={series} sparkColor="var(--danger)" />
      </div>
      {d?.truncated && <p role="status" className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm text-muted">{t("vpn.truncated")}</p>}
      <Tabs value={tab} onValueChange={setTab}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.vpn")}>
            {TABS.map((x) => <TabsTrigger key={x} value={x}>{t(`vpn.tab.${x}`)}</TabsTrigger>)}
          </TabsList>
          {(tab === "active" || tab === "history") && (
            <div className="flex flex-wrap items-center gap-2">
              <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} aria-label={t("vpn.search")} placeholder={t("vpn.search")} className="w-64" />
              {tab === "history" && (
                <Button variant="outline" size="sm" disabled={history.length === 0} onClick={exportCsv}>
                  <Download size={14} aria-hidden="true" />
                  {t("vpn.csv")}
                </Button>
              )}
            </div>
          )}
        </div>
        <TabsContent value="active">
          <Panel title={t("vpn.tab.active")} description={t("vpn.active.desc")} testId="vpn-active" {...state} {...empty(active.length, "vpn.active.none")} bodyClassName="overflow-x-auto p-0 pt-3">
            <SessionTable rows={active} device={device} />
          </Panel>
        </TabsContent>
        <TabsContent value="history">
          <Panel title={t("vpn.tab.history")} description={t("vpn.history.desc")} testId="vpn-history" {...state} {...empty(history.length, "vpn.history.none")} bodyClassName="overflow-x-auto p-0 pt-3" aside={<Link to={`/logs?${logs.toString()}`} className="text-sm">{t("vpn.showLogs")}</Link>}>
            <SessionTable rows={history} device={device} history />
          </Panel>
        </TabsContent>
        <TabsContent value="fails" className="grid items-start gap-4 lg:grid-cols-2">
          <Panel title={t("vpn.fails.trend")} description={f && f.count > 0 ? t("vpn.fails.trend.desc", { users: formatInt(f.users), ips: formatInt(f.ips) }) : undefined} testId="vpn-trend" className="lg:col-span-2" {...fstate} empty={!f?.count} emptyText={t("vpn.fails.none")}>
            <SparkArea data={series} height={120} color="var(--danger)" aria-label={t("vpn.fails.trend")} />
            {f && (
              <div className="num mt-1 flex justify-between text-xs text-muted">
                <span>{formatDateTime(f.from)}</span>
                <span>{formatDateTime(Math.min(f.to, now))}</span>
              </div>
            )}
          </Panel>
          {!!f?.count && (
            <>
              <Panel title={t("vpn.fails.byUser")} testId="vpn-fail-users" bodyClassName="max-h-[32rem] overflow-auto p-0 pt-3">
                <FailTable rows={f.by_user} kind="user" known={known} />
              </Panel>
              <Panel title={t("vpn.fails.byIp")} testId="vpn-fail-ips" bodyClassName="max-h-[32rem] overflow-auto p-0 pt-3">
                <FailTable rows={f.by_ip} kind="ip" />
              </Panel>
              <Panel title={t("vpn.fails.byCountry")} testId="vpn-fail-countries" className="lg:col-span-2" bodyClassName="p-4 pt-3">
                <BarList aria-label={t("vpn.fails.byCountry")} valueFormatter={formatInt} data={f.by_country.slice(0, 12).map((c) => ({ id: c.key, name: `${countryFlag(c.key)} ${countryName(c.key)}`.trim(), value: c.count }))} />
              </Panel>
            </>
          )}
        </TabsContent>
        <TabsContent value="tunnels">
          <Panel title={t("vpn.tab.tunnels")} description={t("vpn.tunnels.desc")} testId="vpn-tunnels" {...state} empty={sites.length === 0} emptyText={t("vpn.tunnels.none")} bodyClassName="overflow-x-auto p-0 pt-3">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("vpn.col.tunnel")}</TableHead>
                  <TableHead>{t("vpn.col.state")}</TableHead>
                  <TableHead>{t("vpn.col.device")}</TableHead>
                  <TableHead>{t("vpn.col.peer")}</TableHead>
                  <TableHead>{t("vpn.col.since")}</TableHead>
                  <TableHead className="text-right">{t("vpn.col.drops")}</TableHead>
                  <TableHead className="text-right">{t("vpn.col.bytes")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {sites.map(({ id, last: s, drops }) => (
                  <TableRow key={id} data-testid="vpn-tunnel">
                    <TableCell className="text-sm font-medium break-all">{s.tunnel || s.remote || "–"}</TableCell>
                    <TableCell><Badge variant={s.status === "closed" ? "danger" : ST[s.status].variant}>{t(ST[s.status].key)}</Badge></TableCell>
                    <TableCell className="text-sm">{device(s.devid)}</TableCell>
                    <TableCell><Remote ip={s.remote} cc={s.cc} /></TableCell>
                    <TableCell className="num whitespace-nowrap">{formatDateTime(s.status === "active" && s.start ? s.start : s.end)}</TableCell>
                    <TableCell className={drops > 0 ? "num text-right text-warning-text" : "num text-right text-muted"}>{formatInt(drops)}</TableCell>
                    <TableCell className="num whitespace-nowrap text-right">{s.bytes ? formatBytes(s.bytes) : "–"}</TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
        </TabsContent>
      </Tabs>
    </section>
  );
}
