import { Fragment, useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, DoorOpen, Download, Server, ShieldAlert, Sparkles } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope, TopRow } from "../../api/types";
import { Panel } from "../../components/Panel";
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
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadText, toCsv } from "../../lib/csv";
import { formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { useHostName } from "../ip/HostNames";
import { IpLink } from "../ip/IpLink";
import { DETAIL_DAYS, inTab, keyOf, logParams, matches, outside, PERIODS, portText, reasons, ruleChanges, serviceText, sorted, TABS, type Exposed, type Service, type Tab } from "./exposed";

const NO_DEVICES: Device[] = [];
const NO_SERVICES: Service[] = [];
const VARIANT = { high: "danger", medium: "warning", low: "neutral" } as const;

function TopList({ s, dim, title }: { s: Service; dim: "srcip" | "srccountry"; title: string }) {
  const { t, lang } = useT();
  const params = logParams(s);
  params.set("dim", dim);
  params.set("metric", "sessions");
  params.set("limit", "8");
  const q = useQuery({ queryKey: ["exposed-top", params.toString()], queryFn: () => apiGet<Envelope<TopRow[]>>("/api/stats/top", params), staleTime: 300_000, retry: false });
  const rows = q.data?.data ?? [];
  return (
    <div className="min-w-0 max-w-sm">
      <h3 className="m-0 mb-1 text-xs font-medium text-muted">{title}</h3>
      {q.isLoading ? (
        <p className="m-0 text-xs text-muted">{t("common.loading")}</p>
      ) : q.error ? (
        <p role="alert" className="m-0 text-xs text-danger-text">{translateServerMessage(q.error.message, lang)}</p>
      ) : rows.length === 0 ? (
        <p className="m-0 text-xs text-muted">{t("policies.use.none")}</p>
      ) : (
        <ul className="m-0 grid list-none gap-1 p-0">
          {rows.map((r) => (
            <li key={r.key} className="flex items-baseline justify-between gap-3 text-xs">
              <span className="min-w-0 break-all">{dim === "srcip" ? <IpLink ip={r.key} /> : r.key || "–"}</span>
              <span className="num text-muted">{formatInt(r.sessions)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Detail({ s }: { s: Service }) {
  const { t } = useT();
  const now = useNow(60_000);
  const facts: [TKey, string][] = [
    ["exposed.f.public", s.public.join(", ")],
    ["exposed.f.first", formatDateTime(s.first)],
    ["exposed.f.answered", s.answered ? formatInt(s.answered) : t("exposed.noAnswer")],
    ["exposed.col.bytes", formatBytes(s.bytes)],
    ["exposed.f.apps", s.apps.join(", ")],
    ["exposed.f.attacksPassed", s.attacks ? formatInt(s.attacks_passed) : ""],
    ["exposed.f.signatures", s.signatures.join(", ")],
  ];
  return (
    <div className="grid gap-4 py-1" data-testid="exposed-detail">
      <dl className="m-0 flex flex-wrap gap-x-8 gap-y-2">
        {facts.filter(([, v]) => v).map(([k, v]) => (
          <div key={k} className="min-w-0 max-w-xl">
            <dt className="text-xs text-muted">{t(k)}</dt>
            <dd className="m-0 break-words text-sm">{v}</dd>
          </div>
        ))}
        {s.policies.length > 0 && (
          <div className="min-w-0 max-w-xl">
            <dt className="text-xs text-muted">{t("exposed.f.rules")}</dt>
            <dd className="m-0 text-sm">
              {s.policies.map((p) => (
                <div key={`${p.id}|${p.name}`}>
                  {p.name || t("policies.noName", { id: p.id })} · <Link to={ruleChanges(s, p, now)}>{t("exposed.ruleChanges")}</Link>
                </div>
              ))}
            </dd>
          </div>
        )}
      </dl>
      <div className="grid gap-4 sm:grid-cols-2">
        <TopList s={s} dim="srcip" title={t("exposed.topSrc")} />
        <TopList s={s} dim="srccountry" title={t("exposed.topCountry")} />
      </div>
      <p className="m-0 text-xs text-muted">
        {t("exposed.topNote", { n: DETAIL_DAYS })} <Link to={`/logs?${logParams(s).toString()}`}>{t("policies.use.logs")}</Link>
      </p>
    </div>
  );
}

// İnternetten ulaşılabilen servisler: güvenlik duvarının geçirdiği gelen bağlantılardan.
export function ExposedPage() {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("q") ?? "");
  const [open, setOpen] = useState("");
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "all";
  const days = PERIODS.find((x) => String(x) === params.get("days")) ?? 30;
  const put = (k: string, v: string, def: string) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (v === def) n.delete(k);
      else n.set(k, v);
      return n;
    }, { replace: true });
  const devs = useDevices().data?.data ?? NO_DEVICES;
  const names = useMemo(() => new Map(devs.map((d) => [d.devid, deviceName(d)])), [devs]);
  const device = (id: string) => names.get(id) ?? id;
  const host = useHostName();
  const api = new URLSearchParams({ days: String(days) });
  for (const d of filter.devids) api.append("devid", d);
  const q = useQuery({ queryKey: ["exposed", api.toString()], queryFn: () => apiGet<Envelope<Exposed>>("/api/exposed", api), placeholderData: keepPreviousData, retry: false });
  const all = q.data?.data.services ?? NO_SERVICES;
  const count = (x: Tab) => all.filter((s) => inTab(s, x)).length;
  const inThis = all.filter((s) => inTab(s, tab));
  const rows = sorted(inThis.filter((s) => matches(s, search, [device(s.devid), host(s.ip)])));
  const kpi = (n: number) => (q.data ? formatInt(n) : "–");

  const exportCsv = () => {
    const cols: [TKey, (s: Service) => string][] = [
      ["exposed.col.server", (s) => s.ip],
      ["exposed.col.port", (s) => portText(s, t)],
      ["exposed.col.service", serviceText],
      ["exposed.f.public", (s) => s.public.join(", ")],
      ["exposed.col.device", (s) => device(s.devid)],
      ["exposed.col.risk", (s) => t(`exposed.risk.${s.risk}`)],
      ["exposed.col.why", (s) => reasons(s, t).join("; ")],
      ["exposed.f.rules", (s) => s.policies.map((p) => p.name || String(p.id)).join(", ")],
      ["exposed.col.sessions", (s) => String(s.sessions)],
      ["exposed.f.answered", (s) => String(s.answered)],
      ["exposed.col.srcs", (s) => String(s.srcs)],
      ["exposed.col.countries", (s) => s.countries.join(", ")],
      ["exposed.col.attacks", (s) => String(s.attacks)],
      ["exposed.f.first", (s) => formatDateTime(s.first)],
      ["exposed.col.last", (s) => formatDateTime(s.last)],
    ];
    downloadText(`kyr-${t("exposed.file")}.csv`, toCsv(cols.map(([k]) => t(k)), rows.map((s) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(s)])))));
  };

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={DoorOpen}
        title={t("nav.exposed")}
        summary={t("exposed.summary")}
        actions={
          <NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => put("days", e.target.value, "30")}>
            {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
          </NativeSelect>
        }
      />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={DoorOpen} onClick={() => put("tab", "all", "all")} label={t("exposed.kpi.services")} value={kpi(all.reduce((n, s) => n + s.ports, 0))} />
        <StatCard icon={Server} tone="neutral" label={t("exposed.kpi.servers")} value={kpi(new Set(all.filter((s) => !s.local).map((s) => s.ip)).size)} />
        <StatCard icon={ShieldAlert} tone={count("risky") ? "danger" : "success"} onClick={() => put("tab", "risky", "all")} label={t("exposed.kpi.risky")} value={kpi(count("risky"))} />
        <StatCard icon={Sparkles} tone={count("new") ? "warning" : "neutral"} onClick={() => put("tab", "new", "all")} label={t("exposed.kpi.new")} value={kpi(count("new"))} />
      </div>
      <Distribution title={t("risk.split")} items={(["high", "medium", "low"] as const).map((r) => ({ label: t(`exposed.risk.${r}`), value: all.filter((s) => s.risk === r).reduce((n, s) => n + s.ports, 0), color: RISK_BG[r], onClick: r === "high" ? () => put("tab", "risky", "all") : undefined }))} />
      <p className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm text-muted">{t("exposed.limits")}</p>
      <Tabs value={tab} onValueChange={(v) => put("tab", v, "all")}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.exposed")}>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`exposed.tab.${x}`)}
                {q.data && <span className="num ml-1.5 text-xs text-muted">{formatInt(count(x))}</span>}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="flex flex-wrap items-center gap-2">
            <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} aria-label={t("exposed.search")} placeholder={t("exposed.search")} className="w-64" />
            <Button variant="outline" size="sm" disabled={rows.length === 0} onClick={exportCsv}>
              <Download size={14} aria-hidden="true" />
              {t("policies.csv")}
            </Button>
          </div>
        </div>
        <TabsContent value={tab}>
          <Panel
            title={t(`exposed.tab.${tab}`)}
            description={t(`exposed.desc.${tab}`)}
            testId="exposed"
            isLoading={q.isLoading}
            error={q.data ? null : q.error}
            onRetry={() => void q.refetch()}
            empty={rows.length === 0}
            emptyText={t(inThis.length > 0 ? "exposed.noMatch" : all.length === 0 ? "exposed.none" : `exposed.empty.${tab}`)}
            bodyClassName="overflow-x-auto p-0 pt-3"
          >
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("exposed.col.server")}</TableHead>
                  <TableHead>{t("exposed.col.port")}</TableHead>
                  <TableHead>{t("exposed.col.device")}</TableHead>
                  <TableHead>{t("exposed.col.risk")}</TableHead>
                  {(["sessions", "srcs", "countries", "attacks"] as const).map((k) => <TableHead key={k} className="text-right">{t(`exposed.col.${k}`)}</TableHead>)}
                  <TableHead>{t("exposed.col.last")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((s) => {
                  const id = keyOf(s);
                  const on = open === id;
                  const Chevron = on ? ChevronDown : ChevronRight;
                  const ext = outside(s);
                  return (
                    <Fragment key={id}>
                      <TableRow data-testid="exposed-row">
                        <TableCell className="min-w-52 align-top">
                          <div className="flex items-start gap-1.5">
                            <button type="button" aria-expanded={on} aria-label={t("exposed.open", { name: `${s.ip} ${portText(s, t)}` })} onClick={() => setOpen(on ? "" : id)} className="cursor-pointer rounded border-0 bg-transparent p-0 text-muted shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
                              <Chevron size={16} aria-hidden="true" className="mt-0.5" />
                            </button>
                            <div className="min-w-0">
                              {s.local ? <><span className="text-sm font-medium">{t("exposed.own")}</span> <IpLink ip={s.ip} bare /></> : <IpLink ip={s.ip} />}
                              {ext.length > 0 && <div className="text-xs text-muted">{t("exposed.via", { list: ext.join(", ") })}</div>}
                            </div>
                          </div>
                        </TableCell>
                        <TableCell className="align-top text-sm">
                          <span className="num whitespace-nowrap">{portText(s, t)}</span>
                          {serviceText(s) && <span className="block text-xs text-muted">{serviceText(s)}</span>}
                        </TableCell>
                        <TableCell className="align-top text-sm">{device(s.devid)}</TableCell>
                        <TableCell className="min-w-44 align-top text-sm">
                          <span className="flex flex-wrap gap-1">
                            <Badge variant={VARIANT[s.risk]}>{t(`exposed.risk.${s.risk}`)}</Badge>
                            {s.new && <Badge variant="accent">{t("exposed.new")}</Badge>}
                            {s.answered === 0 && <Badge>{t("exposed.noAnswer")}</Badge>}
                          </span>
                          {reasons(s, t).map((r) => <span key={r} className="block text-xs text-muted">{r}</span>)}
                        </TableCell>
                        {[s.sessions, s.srcs, s.countries.length, s.attacks].map((n, i) => <TableCell key={i} className="num text-right align-top">{i === 2 && n === 0 ? "–" : formatInt(n)}</TableCell>)}
                        <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(s.last)}</TableCell>
                      </TableRow>
                      {on && (
                        <TableRow className="bg-surface-2/40 hover:bg-surface-2/40">
                          <TableCell colSpan={9}><Detail s={s} /></TableCell>
                        </TableRow>
                      )}
                    </Fragment>
                  );
                })}
              </TableBody>
            </Table>
          </Panel>
        </TabsContent>
      </Tabs>
    </section>
  );
}
