import { Fragment, useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, Download, Globe, ShieldAlert, UserRoundCheck, Users } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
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
import { formatDateTime, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { kindTitle } from "../anomalies/anomaly";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { PERIODS } from "../exposed/exposed";
import { countryFlag, countryName } from "../ip/country";
import { IpLink } from "../ip/IpLink";
import { accountLogs, inTab, levelKey, levelOf, matches, TABS, type Account, type Accounts, type Logins, type Tab } from "./accounts";

const NO_DEVICES: Device[] = [];
const NO_ACCOUNTS: Account[] = [];
const VARIANT = { high: "danger", medium: "warning", low: "neutral", none: "neutral" } as const;

const country = (cc: string) => `${countryFlag(cc)} ${countryName(cc)}`.trim();

// Yerel saate göre kaç farklı günde giriş yapıldığı.
function Hours({ hours }: { hours: number[] }) {
  const { t } = useT();
  const max = Math.max(1, ...hours);
  const used = hours.flatMap((n, h) => (n ? [`${String(h).padStart(2, "0")}:00: ${n}`] : []));
  return (
    <div role="img" aria-label={`${t("accounts.hours")}. ${used.join(", ")}`} className="max-w-md">
      <div className="flex h-14 items-end gap-0.5 border-b border-border">
        {hours.map((n, h) => (
          <div key={h} title={t("accounts.hourTip", { h: String(h).padStart(2, "0"), n })} className="flex h-full flex-1 items-end">
            <div className="w-full rounded-t-sm bg-accent" style={{ height: `${(n / max) * 100}%` }} />
          </div>
        ))}
      </div>
      <div className="num flex justify-between text-xs text-muted" aria-hidden="true">
        <span>00</span><span>06</span><span>12</span><span>18</span><span>23</span>
      </div>
    </div>
  );
}

function Detail({ a, days, devids, device }: { a: Account; days: number; devids: string[]; device: (id: string) => string }) {
  const { t, lang } = useT();
  const now = useNow(60_000);
  const params = new URLSearchParams({ user: a.user, days: String(days) });
  for (const d of devids) params.append("devid", d);
  const q = useQuery({ queryKey: ["account-logins", params.toString()], queryFn: () => apiGet<Envelope<Logins>>("/api/accounts/logins", params), staleTime: 60_000, retry: false });
  const d = q.data?.data;
  return (
    <div className="grid gap-4 py-1" data-testid="account-detail">
      {a.anomalies.length > 0 && (
        <div>
          <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t("accounts.findings")}</h3>
          <ul className="m-0 grid list-none gap-1 p-0 text-sm">
            {a.anomalies.map((x) => (
              <li key={x.id}>
                {kindTitle(x.kind, t)}
                <span className="text-muted"> · {formatDateTime(x.first_seen)}</span>
                {x.details.from_cc && x.details.cc && <span className="text-muted"> · {country(x.details.from_cc)} → {country(x.details.cc)}</span>}
              </li>
            ))}
          </ul>
          <Link to="/anomalies" className="text-sm">{t("accounts.openFindings")}</Link>
        </div>
      )}
      {q.isLoading ? (
        <p className="m-0 text-sm text-muted">{t("common.loading")}</p>
      ) : q.error || !d ? (
        <p role="alert" className="m-0 text-sm text-danger-text">{translateServerMessage(q.error?.message ?? "", lang)}</p>
      ) : (
        <>
          <div>
            <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t("accounts.hours")}</h3>
            <Hours hours={d.hours} />
          </div>
          <div className="min-w-0">
            <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t("accounts.logins")}</h3>
            <div className="max-h-80 overflow-auto rounded-control border border-border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("accounts.col.at")}</TableHead>
                    <TableHead>{t("accounts.col.src")}</TableHead>
                    <TableHead>{t("accounts.col.device")}</TableHead>
                    <TableHead>{t("accounts.col.kind")}</TableHead>
                    <TableHead className="text-right">{t("accounts.col.ok")}</TableHead>
                    <TableHead className="text-right">{t("accounts.col.fail")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {d.logins.map((l, i) => (
                    <TableRow key={i} data-testid="login-row">
                      <TableCell className="num whitespace-nowrap text-sm">{formatDateTime(l.at)}</TableCell>
                      <TableCell className="text-sm"><IpLink ip={l.src} />{l.cc && <span className="ml-1.5 text-xs text-muted">{country(l.cc)}</span>}</TableCell>
                      <TableCell className="text-sm">{device(l.devid)}</TableCell>
                      <TableCell className="whitespace-nowrap text-sm">{t(`accounts.kind.${l.kind}`)}</TableCell>
                      <TableCell className="num text-right">{formatInt(l.ok)}</TableCell>
                      <TableCell className="num text-right">{formatInt(l.fail)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
            <p className="m-0 mt-1 text-xs text-muted">
              {t(d.logins.length >= d.limit ? "accounts.loginsCut" : "accounts.loginsNote", { n: d.limit })} <Link to={accountLogs(a.user, days, now)}>{t("policies.use.logs")}</Link>
            </p>
          </div>
        </>
      )}
    </div>
  );
}

// Güvenlik duvarına ve VPN'e giren hesaplar, giriş alışkanlıkları ve risk puanları.
export function AccountsPage() {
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
  const api = new URLSearchParams({ days: String(days) });
  for (const d of filter.devids) api.append("devid", d);
  const q = useQuery({ queryKey: ["accounts", api.toString()], queryFn: () => apiGet<Envelope<Accounts>>("/api/accounts", api), placeholderData: keepPreviousData, retry: false });
  const all = q.data?.data.accounts ?? NO_ACCOUNTS;
  const count = (x: Tab) => all.filter((a) => inTab(a, x)).length;
  const inThis = all.filter((a) => inTab(a, tab));
  const rows = inThis.filter((a) => matches(a, search, [...a.countries.map((c) => countryName(c)), ...a.devids.map(device)]));
  const kpi = (n: number) => (q.data ? formatInt(n) : "–");

  const exportCsv = () => {
    const cols: [TKey, (a: Account) => string][] = [
      ["accounts.col.user", (a) => a.user],
      ["accounts.col.name", (a) => a.name],
      ["accounts.col.risk", (a) => String(a.score)],
      ["accounts.findings", (a) => a.anomalies.map((x) => kindTitle(x.kind, t)).join("; ")],
      ["accounts.col.kind", (a) => a.kinds.map((k) => t(`accounts.kind.${k}`)).join(", ")],
      ["accounts.col.ok", (a) => String(a.ok)],
      ["accounts.col.fail", (a) => String(a.fail)],
      ["accounts.col.srcs", (a) => String(a.srcs)],
      ["accounts.col.countries", (a) => a.countries.map((c) => countryName(c)).join(", ")],
      ["accounts.col.last", (a) => formatDateTime(a.last)],
      ["accounts.col.src", (a) => a.last_src],
      ["accounts.col.device", (a) => a.devids.map(device).join(", ")],
    ];
    downloadText(`kyr-${t("accounts.file")}.csv`, toCsv(cols.map(([k]) => t(k)), rows.map((a) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(a)])))));
  };

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={UserRoundCheck}
        title={t("nav.accounts")}
        summary={t("accounts.summary")}
        actions={
          <NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => put("days", e.target.value, "30")}>
            {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
          </NativeSelect>
        }
      />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Users} onClick={() => put("tab", "all", "all")} label={t("accounts.kpi.all")} value={kpi(all.length)} />
        <StatCard icon={ShieldAlert} tone={count("suspect") ? "danger" : "success"} onClick={() => put("tab", "suspect", "all")} label={t("accounts.kpi.suspect")} value={kpi(count("suspect"))} />
        <StatCard icon={Globe} tone={count("abroad") ? "warning" : "neutral"} onClick={() => put("tab", "abroad", "all")} label={t("accounts.kpi.abroad")} value={kpi(count("abroad"))} />
        <StatCard icon={UserRoundCheck} tone="neutral" onClick={() => put("tab", "admin", "all")} label={t("accounts.kpi.admin")} value={kpi(count("admin"))} />
      </div>
      <Distribution title={t("risk.split")} items={(["high", "medium", "low", "none"] as const).map((r) => ({ label: t(levelKey(r)), value: all.filter((a) => levelOf(a.score) === r).length, color: r === "none" ? "bg-muted/40" : RISK_BG[r] }))} />
      <Tabs value={tab} onValueChange={(v) => put("tab", v, "all")}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.accounts")}>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`accounts.tab.${x}`)}
                {q.data && <span className="num ml-1.5 text-xs text-muted">{formatInt(count(x))}</span>}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="flex flex-wrap items-center gap-2">
            <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} aria-label={t("accounts.search")} placeholder={t("accounts.search")} className="w-64" />
            <Button variant="outline" size="sm" disabled={rows.length === 0} onClick={exportCsv}>
              <Download size={14} aria-hidden="true" />
              {t("policies.csv")}
            </Button>
          </div>
        </div>
        <TabsContent value={tab}>
          <Panel
            title={t(`accounts.tab.${tab}`)}
            description={t(`accounts.desc.${tab}`)}
            testId="accounts"
            isLoading={q.isLoading}
            error={q.data ? null : q.error}
            onRetry={() => void q.refetch()}
            empty={rows.length === 0}
            emptyText={t(inThis.length > 0 ? "accounts.noMatch" : all.length === 0 ? "accounts.none" : `accounts.empty.${tab}`)}
            bodyClassName="overflow-x-auto p-0 pt-3"
          >
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("accounts.col.user")}</TableHead>
                  <TableHead>{t("accounts.col.risk")}</TableHead>
                  <TableHead>{t("accounts.col.kind")}</TableHead>
                  {(["ok", "fail", "srcs"] as const).map((k) => <TableHead key={k} className="text-right">{t(`accounts.col.${k}`)}</TableHead>)}
                  <TableHead>{t("accounts.col.countries")}</TableHead>
                  <TableHead>{t("accounts.col.last")}</TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((a) => {
                  const on = open === a.user;
                  const Chevron = on ? ChevronDown : ChevronRight;
                  const level = levelOf(a.score);
                  return (
                    <Fragment key={a.user}>
                      <TableRow data-testid="account-row">
                        <TableCell className="min-w-44 align-top">
                          <button type="button" aria-expanded={on} onClick={() => setOpen(on ? "" : a.user)} className="flex cursor-pointer items-start gap-1.5 rounded border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
                            <Chevron size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-muted" />
                            <span className="break-all">{a.name || a.user}</span>
                          </button>
                          {a.name && <span className="ml-5.5 block text-xs text-muted">{a.user}</span>}
                        </TableCell>
                        <TableCell className="min-w-44 align-top text-sm">
                          {level === "none" ? <span className="text-muted">{t("accounts.level.none")}</span> : <Badge variant={VARIANT[level]}>{t(levelKey(level))} · <span className="num">{a.score}</span></Badge>}
                          {[...new Set(a.anomalies.map((x) => x.kind))].map((k) => <span key={k} className="block text-xs text-muted">{kindTitle(k, t)}</span>)}
                        </TableCell>
                        <TableCell className="align-top text-sm">{a.kinds.map((k) => t(`accounts.kind.${k}`)).join(", ")}</TableCell>
                        {[a.ok, a.fail, a.srcs].map((n, i) => <TableCell key={i} className="num text-right align-top">{formatInt(n)}</TableCell>)}
                        <TableCell className="max-w-56 align-top text-sm">{a.countries.slice(0, 4).map(country).join(", ") || "–"}{a.countries.length > 4 && ` +${a.countries.length - 4}`}</TableCell>
                        <TableCell className="align-top text-sm">
                          <span className="num whitespace-nowrap">{formatDateTime(a.last)}</span>
                          <span className="block"><IpLink ip={a.last_src} />{a.last_cc && <span className="ml-1.5 text-xs text-muted">{country(a.last_cc)}</span>}</span>
                        </TableCell>
                      </TableRow>
                      {on && (
                        <TableRow className="bg-surface-2/40 hover:bg-surface-2/40">
                          <TableCell colSpan={8}><Detail a={a} days={days} devids={filter.devids} device={device} /></TableCell>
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
