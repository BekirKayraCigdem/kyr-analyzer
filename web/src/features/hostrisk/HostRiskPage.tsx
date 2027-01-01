import { Fragment, useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, DoorOpen, Download, MonitorX, ShieldAlert, Siren } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { Distribution, RISK_BG } from "../../components/ui/viz/Distribution";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { useT, type TKey } from "../../i18n";
import { downloadText, toCsv } from "../../lib/csv";
import { formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { SEVERITY_VAR } from "../../lib/severity";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { kindTitle } from "../anomalies/anomaly";
import { BanButton } from "../bans/BanButton";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { PERIODS } from "../exposed/exposed";
import { statusText, typeKey } from "../incidents/incident";
import { IpLink } from "../ip/IpLink";
import { hostLogs, inTab, matches, PAGE, reasonText, TABS, type RiskHost, type RiskHosts, type Tab } from "./hostrisk";

const NO_DEVICES: Device[] = [];
const NONE: RiskHost[] = [];
const VARIANT = { high: "danger", medium: "warning", low: "neutral" } as const;
const COLOR = { high: SEVERITY_VAR.critical, medium: SEVERITY_VAR.medium, low: "var(--success)" } as const;
const SHOWN = 3;

const H = ({ k }: { k: TKey }) => {
  const { t } = useT();
  return <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t(k)}</h3>;
};

function DetailBox({ h, days, device }: { h: RiskHost; days: number; device: (id: string) => string }) {
  const { t } = useT();
  const q = encodeURIComponent(h.ip);
  return (
    <div className="grid gap-4 py-1 lg:grid-cols-2" data-testid="host-detail">
      <div className="min-w-0">
        <H k="hostrisk.why" />
        <ul className="m-0 grid max-w-xl list-none gap-1.5 p-0 text-sm">
          {h.reasons.map((r) => (
            <li key={`${r.type}|${r.key}`} className="flex items-start justify-between gap-3">
              <span className="min-w-0 break-words">{reasonText(r, h, t)}</span>
              <span className="num shrink-0 text-muted">{t("hostrisk.points", { n: r.points })}</span>
            </li>
          ))}
        </ul>
        {h.handled > 0 && <p className="m-0 mt-2 text-xs text-muted">{t("hostrisk.handled", { n: h.handled })}</p>}
      </div>
      <div className="min-w-0 text-sm">
        <H k="hostrisk.about" />
        <div>{t("hostrisk.card")}: <IpLink ip={h.ip} /></div>
        {h.users.length > 0 && <div>{t("hostrisk.col.users")}: {h.users.join(", ")}</div>}
        {h.devids.length > 0 && <div>{t("hostrisk.seenOn")}: {h.devids.map(device).join(", ")}</div>}
        <div>{t("hostrisk.col.sent")}: {h.sent > 0 ? formatBytes(h.sent) : "–"}{h.prev > 0 && <span className="text-muted"> ({t("hostrisk.prev", { v: formatBytes(h.prev) })})</span>}</div>
        <div className="mt-1 flex flex-wrap gap-x-3">
          <Link to={hostLogs(h.ip, h.last, "srcip")}>{t("hostrisk.logsFrom")}</Link>
          <Link to={hostLogs(h.ip, h.last, "dstip")}>{t("hostrisk.logsTo")}</Link>
          {h.sent > 0 && <Link to={`/uploads?days=${days}&q=${q}`}>{t("nav.uploads")}</Link>}
          {h.services.length > 0 && <Link to={`/exposed?days=${days}&q=${q}`}>{t("nav.exposed")}</Link>}
        </div>
        <div className="mt-2"><BanButton ips={[h.ip]} /></div>
      </div>
      {h.incidents.length > 0 && (
        <div className="min-w-0 text-sm">
          <H k="nav.incidents" />
          {h.incidents.map((x) => (
            <div key={x.id} className="flex flex-wrap items-center gap-2 py-0.5" data-testid="host-incident">
              <SeverityBadge level={x.severity} />
              <Link to={`/incidents/${x.id}`}>{t("inc.title", { n: x.number })}: {t(typeKey(x.type))}</Link>
              <span className="text-muted">{statusText(x, t)} · {formatDateTime(x.last_seen)}</span>
            </div>
          ))}
        </div>
      )}
      {h.anomalies.length > 0 && (
        <div className="min-w-0 text-sm">
          <H k="attackers.findings" />
          {h.anomalies.map((a) => (
            <div key={a.kind} className="flex flex-wrap items-center gap-2 py-0.5" data-testid="host-finding">
              <SeverityBadge level={a.severity} />
              <span>{kindTitle(a.kind, t)}{a.count > 1 && ` (${formatInt(a.count)})`}</span>
              <span className="text-muted">{t(`anom.st.${a.status}` as TKey)} · {formatDateTime(a.last)}</span>
            </div>
          ))}
          <Link to="/anomalies">{t("accounts.openFindings")}</Link>
        </div>
      )}
      {h.services.length > 0 && (
        <div className="min-w-0 text-sm">
          <H k="nav.exposed" />
          {h.services.map((s) => (
            <div key={`${s.port}/${s.proto}`} className="flex flex-wrap items-center gap-2 py-0.5" data-testid="host-service">
              <Badge variant={VARIANT[s.risk]}>{t(`exposed.risk.${s.risk}`)}</Badge>
              <span className="num">{s.ports > 1 ? t("hostrisk.ports", { n: formatInt(s.ports) }) : `${s.port}/${s.proto}`}</span>
              {s.service && !/^(tcp|udp)[/_-]/i.test(s.service) && s.ports <= 1 && <span>{s.service}</span>}
              <span className="text-muted">{t(s.answered ? "hostrisk.answered" : "hostrisk.silent")}</span>
            </div>
          ))}
        </div>
      )}
    </div>
  );
}

// Ağdaki bilgisayar ve sunucular: önce hangisine bakılacağı ve nedeni.
export function HostRiskPage() {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("q") ?? "");
  const [open, setOpen] = useState("");
  const [limit, setLimit] = useState(PAGE);
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "all";
  const days = PERIODS.find((x) => String(x) === params.get("days")) ?? 7;
  const put = (k: string, v: string, def: string) => {
    setLimit(PAGE);
    setOpen("");
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (v === def) n.delete(k);
      else n.set(k, v);
      return n;
    }, { replace: true });
  };
  const devs = useDevices().data?.data ?? NO_DEVICES;
  const names = useMemo(() => new Map(devs.map((d) => [d.devid, deviceName(d)])), [devs]);
  const device = (id: string) => names.get(id) ?? id;
  const api = new URLSearchParams({ days: String(days) });
  for (const d of filter.devids) api.append("devid", d);
  const q = useQuery({ queryKey: ["risk-hosts", api.toString()], queryFn: () => apiGet<Envelope<RiskHosts>>("/api/risk/hosts", api), placeholderData: keepPreviousData, retry: false });
  const data = q.data?.data;
  const all = data?.hosts ?? NONE;
  const count = (x: Tab) => (x === "all" ? data?.total : data?.counts[x]) ?? 0;
  const inThis = all.filter((h) => inTab(h, tab));
  const rows = inThis.filter((h) => matches(h, search, [...h.devids.map(device), ...h.reasons.map((r) => reasonText(r, h, t))]));
  const kpi = (n: number) => (data ? formatInt(n) : "–");

  const exportCsv = () => {
    const cols: [TKey, (h: RiskHost) => string][] = [
      ["hostrisk.col.ip", (h) => h.ip],
      ["hostrisk.col.name", (h) => h.name],
      ["hostrisk.col.users", (h) => h.users.join("; ")],
      ["hostrisk.col.score", (h) => String(h.score)],
      ["hostrisk.col.level", (h) => t(`accounts.level.${h.level}`)],
      ["hostrisk.col.why", (h) => h.reasons.map((r) => reasonText(r, h, t)).join("; ")],
      ["hostrisk.seenOn", (h) => h.devids.map(device).join("; ")],
      ["hostrisk.col.sent", (h) => String(h.sent)],
      ["hostrisk.col.last", (h) => formatDateTime(h.last)],
    ];
    downloadText(`kyr-${t("hostrisk.file")}.csv`, toCsv(cols.map(([k]) => t(k)), rows.map((h) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(h)])))));
  };

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={MonitorX}
        title={t("nav.hostrisk")}
        summary={t("hostrisk.summary")}
        actions={
          <NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => put("days", e.target.value, "7")}>
            {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
          </NativeSelect>
        }
      />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={ShieldAlert} tone={data?.counts.high ? "danger" : "success"} onClick={() => put("tab", "high", "all")} label={t("hostrisk.kpi.high")} value={kpi(count("high"))} />
        <StatCard icon={MonitorX} tone="warning" onClick={() => put("tab", "medium", "all")} label={t("hostrisk.kpi.medium")} value={kpi(count("medium"))} />
        <StatCard icon={Siren} tone={data?.counts.incident ? "danger" : "success"} onClick={() => put("tab", "incident", "all")} label={t("hostrisk.kpi.incident")} value={kpi(count("incident"))} />
        <StatCard icon={DoorOpen} onClick={() => put("tab", "exposed", "all")} label={t("hostrisk.kpi.exposed")} value={kpi(count("exposed"))} />
      </div>
      {data && (
        <Distribution
          title={t("risk.split")}
          items={[
            { label: t("accounts.level.high"), value: data.counts.high, color: RISK_BG.high, onClick: () => put("tab", "high", "all") },
            { label: t("accounts.level.medium"), value: data.counts.medium, color: RISK_BG.medium, onClick: () => put("tab", "medium", "all") },
            { label: t("accounts.level.low"), value: Math.max(0, data.total - data.counts.high - data.counts.medium), color: RISK_BG.low },
          ]}
        />
      )}
      <Tabs value={tab} onValueChange={(v) => put("tab", v, "all")}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.hostrisk")}>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`hostrisk.tab.${x}`)}
                {data && <span className="num ml-1.5 text-xs text-muted">{formatInt(count(x))}</span>}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="flex flex-wrap items-center gap-2">
            <Input type="search" value={search} onChange={(e) => { setLimit(PAGE); setSearch(e.target.value); }} aria-label={t("hostrisk.search")} placeholder={t("hostrisk.search")} className="w-64" />
            <Button variant="outline" size="sm" disabled={rows.length === 0} onClick={exportCsv}>
              <Download size={14} aria-hidden="true" />
              {t("policies.csv")}
            </Button>
          </div>
        </div>
        <TabsContent value={tab}>
          <Panel
            title={t(`hostrisk.tab.${tab}`)}
            description={`${t("hostrisk.desc")}${data && data.total > all.length ? ` ${t("hostrisk.cut", { n: formatInt(all.length) })}` : ""}`}
            testId="hostrisk"
            isLoading={q.isLoading}
            error={q.data ? null : q.error}
            onRetry={() => void q.refetch()}
            empty={rows.length === 0}
            emptyText={t(inThis.length > 0 ? "hostrisk.noMatch" : all.length > 0 ? "hostrisk.emptyTab" : "hostrisk.none")}
            bodyClassName="overflow-x-auto p-0 pt-3"
          >
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("hostrisk.col.ip")}</TableHead>
                  <TableHead>{t("hostrisk.col.score")}</TableHead>
                  <TableHead>{t("hostrisk.col.why")}</TableHead>
                  <TableHead className="text-right">{t("hostrisk.col.sent")}</TableHead>
                  <TableHead>{t("hostrisk.col.last")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.slice(0, limit).map((h) => {
                  const on = open === h.ip;
                  const Chevron = on ? ChevronDown : ChevronRight;
                  return (
                    <Fragment key={h.ip}>
                      <TableRow data-testid="host-row">
                        <TableCell className="min-w-52 align-top">
                          <button type="button" aria-expanded={on} aria-label={t("hostrisk.open", { name: h.ip })} onClick={() => setOpen(on ? "" : h.ip)} className="flex cursor-pointer items-start gap-1.5 rounded border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
                            <Chevron size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-muted" />
                            <span className="mono break-all">{h.ip}</span>
                          </button>
                          <span className="ml-5.5 block text-xs text-muted">{[h.name, h.users.slice(0, 2).join(", ") + (h.users.length > 2 ? " …" : "")].filter(Boolean).join(" · ") || h.devids.slice(0, 2).map(device).join(", ")}</span>
                        </TableCell>
                        <TableCell className="min-w-36 align-top">
                          <span className="flex items-center gap-2">
                            <span aria-hidden="true" className="h-1.5 w-16 overflow-hidden rounded-full bg-surface-2">
                              <span className="block h-full rounded-full" style={{ width: `${h.score}%`, background: COLOR[h.level] }} />
                            </span>
                            <strong className="num text-sm">{h.score}</strong>
                          </span>
                          <span className="text-xs text-muted">{t(`accounts.level.${h.level}`)}</span>
                        </TableCell>
                        <TableCell className="min-w-64 align-top text-sm">
                          {h.reasons.slice(0, SHOWN).map((r) => <span key={`${r.type}|${r.key}`} className="block break-words">{reasonText(r, h, t)}</span>)}
                          {h.reasons.length > SHOWN && <span className="block text-xs text-muted">{t("hostrisk.moreReasons", { n: h.reasons.length - SHOWN })}</span>}
                        </TableCell>
                        <TableCell className="num whitespace-nowrap text-right align-top text-sm">{h.sent > 0 ? formatBytes(h.sent) : "–"}</TableCell>
                        <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(h.last)}</TableCell>
                      </TableRow>
                      {on && (
                        <TableRow className="bg-surface-2/40 hover:bg-surface-2/40">
                          <TableCell colSpan={5}><DetailBox h={h} days={days} device={device} /></TableCell>
                        </TableRow>
                      )}
                    </Fragment>
                  );
                })}
              </TableBody>
            </Table>
            {rows.length > limit && (
              <div className="p-3 text-center">
                <Button variant="outline" size="sm" onClick={() => setLimit(limit + PAGE)}>{t("hostrisk.more", { n: formatInt(rows.length - limit) })}</Button>
              </div>
            )}
          </Panel>
          <p className="m-0 mt-2 text-xs text-muted">{t("hostrisk.note")}</p>
        </TabsContent>
      </Tabs>
    </section>
  );
}
