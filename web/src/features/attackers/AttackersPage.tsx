import { Fragment, useMemo, useState } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { Ban, ChevronDown, ChevronRight, Crosshair, DoorOpen, Download, Network, ShieldCheck } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { Distribution } from "../../components/ui/viz/Distribution";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadText, toCsv } from "../../lib/csv";
import { formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { kindTitle } from "../anomalies/anomaly";
import { BanForm } from "../bans/BanForm";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { PERIODS } from "../exposed/exposed";
import { countryFlag, countryName } from "../ip/country";
import { IpLink } from "../ip/IpLink";
import { attackerLogs, byNet, fillDays, inTab, levelKey, matches, PAGE, PORT_LIMIT, portText, reachKey, TABS, tries, type Attacker, type Attackers, type Day, type Detail, type Level, type Method, type Net, type Reach, type Tab } from "./attackers";

const NO_DEVICES: Device[] = [];
const NONE: Attacker[] = [];
const VARIANT = { high: "danger", medium: "warning", low: "neutral" } as const;
const country = (cc: string) => `${countryFlag(cc)} ${countryName(cc)}`.trim();
const dayText = (ms: number) => new Date(ms).toISOString().slice(0, 10).split("-").reverse().join(".");
const many = (n: number) => (n >= PORT_LIMIT ? `${PORT_LIMIT}+` : formatInt(n));

function Daily({ list, days }: { list: Day[]; days: number }) {
  const { t } = useT();
  const all = fillDays(list, days, useNow(60_000));
  const sum = (d: Day) => d.denied + d.attacks;
  const max = Math.max(1, ...all.map(sum));
  const top = all.reduce((a, b) => (sum(b) > sum(a) ? b : a));
  const peak = t("attackers.peak", { day: dayText(top.day), n: formatInt(sum(top)) });
  return (
    <div role="img" aria-label={`${t("attackers.daily")}. ${peak}`} className="max-w-3xl">
      <div className="flex h-20 items-end gap-0.5 border-b border-border">
        {all.map((d) => (
          <div key={d.day} title={t("attackers.dayTip", { day: dayText(d.day), n: formatInt(d.denied), a: formatInt(d.attacks) })} className="flex h-full flex-1 items-end">
            <div className="w-full rounded-t-sm bg-accent" style={{ height: `${(sum(d) / max) * 100}%` }} />
          </div>
        ))}
      </div>
      <div className="num flex justify-between text-xs text-muted" aria-hidden="true">
        <span>{dayText(all[0].day)}</span><span>{peak}</span><span>{dayText(all[all.length - 1].day)}</span>
      </div>
    </div>
  );
}

function Status({ level, reach, methods, banned }: { level: Level; reach: Reach; methods: Method[]; banned: string }) {
  const { t } = useT();
  return (
    <>
      <Badge variant={VARIANT[level]}>{t(levelKey(level))}</Badge>
      <span className={`block text-xs ${reach === "login" || reach === "passed" ? "text-danger-text" : "text-muted"}`}>{t(reachKey(reach, methods))}</span>
      {banned && <span className="block text-xs text-muted">{banned}</span>}
    </>
  );
}

const Methods = ({ list }: { list: Method[] }) => {
  const { t } = useT();
  return <>{list.map((m) => <span key={m} className="block whitespace-nowrap">{t(`attackers.by.${m}`)}</span>)}</>;
};

const H = ({ k }: { k: TKey }) => {
  const { t } = useT();
  return <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t(k)}</h3>;
};

function DetailBox({ a, days, devids, device }: { a: Attacker; days: number; devids: string[]; device: (id: string) => string }) {
  const { t, lang } = useT();
  const params = new URLSearchParams({ ip: a.ip, days: String(days) });
  for (const d of devids) params.append("devid", d);
  const q = useQuery({ queryKey: ["attacker-detail", params.toString()], queryFn: () => apiGet<Envelope<Detail>>("/api/attackers/detail", params), staleTime: 60_000, retry: false });
  const d = q.data?.data;
  return (
    <div className="grid gap-4 py-1" data-testid="attacker-detail">
      <p className="m-0 text-sm">
        {t("attackers.span", { first: formatDateTime(a.first), last: formatDateTime(a.last), n: formatInt(a.days) })} <span className="text-muted">{a.devids.map(device).join(", ")}</span>
        {a.answered > 0 && <span className="block">{t("attackers.answeredLine", { n: formatInt(a.answered), ports: portText(a.open_ports), size: formatBytes(a.taken) })}</span>}
        {a.lists.length > 0 && <span className="block text-danger-text">{t("intel.ipListed", { v: a.lists.join(", ") })}</span>}
      </p>
      {a.anomalies.length > 0 && (
        <div className="text-sm">
          <H k="attackers.findings" />
          {a.anomalies.slice(0, 10).map((x) => <div key={x.id}>{kindTitle(x.kind, t)}<span className="text-muted"> · {formatDateTime(x.first_seen)}</span></div>)}
          <Link to="/anomalies">{t("accounts.openFindings")}</Link>
        </div>
      )}
      {q.isLoading ? (
        <p className="m-0 text-sm text-muted">{t("common.loading")}</p>
      ) : q.error || !d ? (
        <p role="alert" className="m-0 text-sm text-danger-text">{translateServerMessage(q.error?.message ?? "", lang)}</p>
      ) : (
        <>
          {d.daily.length > 0 && <div><H k="attackers.daily" /><Daily list={d.daily} days={days} /></div>}
          {d.signatures.length > 0 && (
            <div className="text-sm">
              <H k="attackers.signatures" />
              {d.signatures.map((s) => (
                <div key={s.name} data-testid="sig-row">
                  <span className="break-all">{s.name}</span> <span className="num text-muted">{formatInt(s.count)}</span>
                  {s.passed > 0 && <span className="text-danger-text"> · {t("attackers.notBlocked", { n: formatInt(s.passed) })}</span>}
                </div>
              ))}
            </div>
          )}
          {d.logins.length > 0 && (
            <div className="min-w-0">
              <H k="attackers.logins" />
              <div className="max-h-72 overflow-auto rounded-control border border-border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t("accounts.col.user")}</TableHead>
                      <TableHead>{t("accounts.col.kind")}</TableHead>
                      <TableHead className="text-right">{t("accounts.col.fail")}</TableHead>
                      <TableHead className="text-right">{t("accounts.col.ok")}</TableHead>
                      <TableHead>{t("attackers.col.last")}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {d.logins.map((l) => (
                      <TableRow key={`${l.kind}|${l.user}`} data-testid="login-row">
                        <TableCell className="break-all text-sm">{l.user}{l.real && <Badge variant="warning" className="ml-1.5">{t("attackers.realUser")}</Badge>}</TableCell>
                        <TableCell className="text-sm">{t(`accounts.kind.${l.kind}`)}</TableCell>
                        <TableCell className="num text-right">{formatInt(l.fail)}</TableCell>
                        <TableCell className={`num text-right ${l.ok > 0 ? "font-medium text-danger-text" : ""}`}>{formatInt(l.ok)}</TableCell>
                        <TableCell className="num whitespace-nowrap text-sm">{formatDateTime(l.last)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
            </div>
          )}
          {d.targets.length > 0 && (
            <div className="min-w-0">
              <H k="attackers.targets" />
              <div className="max-h-80 overflow-auto rounded-control border border-border">
                <Table>
                  <TableHeader>
                    <TableRow>
                      <TableHead>{t("attackers.col.target")}</TableHead>
                      <TableHead>{t("attackers.col.port")}</TableHead>
                      <TableHead className="text-right">{t("attackers.col.denied")}</TableHead>
                      <TableHead className="text-right">{t("attackers.col.answered")}</TableHead>
                      <TableHead>{t("attackers.col.last")}</TableHead>
                    </TableRow>
                  </TableHeader>
                  <TableBody>
                    {d.targets.map((x) => (
                      <TableRow key={`${x.ip}|${x.port}|${x.proto}`} data-testid="target-row">
                        <TableCell className="text-sm"><IpLink ip={x.ip} /></TableCell>
                        <TableCell className="num whitespace-nowrap text-sm">{x.port}/{x.proto}{x.service && !/^(tcp|udp)\//i.test(x.service) && <span className="ml-1.5 text-xs text-muted">{x.service}</span>}</TableCell>
                        <TableCell className="num text-right">{formatInt(x.denied)}</TableCell>
                        <TableCell className={`num text-right ${x.answered > 0 ? "font-medium" : ""}`}>{formatInt(x.answered)}</TableCell>
                        <TableCell className="num whitespace-nowrap text-sm">{formatDateTime(x.last)}</TableCell>
                      </TableRow>
                    ))}
                  </TableBody>
                </Table>
              </div>
              <p className="m-0 mt-1 text-xs text-muted">{t("attackers.targetsNote")} <Link to={attackerLogs(a.ip, a.last)}>{t("policies.use.logs")}</Link></p>
            </div>
          )}
        </>
      )}
    </div>
  );
}

function Toggle({ id, open, onOpen }: { id: string; open: boolean; onOpen: (id: string) => void }) {
  const { t } = useT();
  const Chevron = open ? ChevronDown : ChevronRight;
  return (
    <button type="button" aria-expanded={open} aria-label={t("attackers.open", { name: id })} onClick={() => onOpen(open ? "" : id)} className="flex cursor-pointer items-start gap-1.5 rounded border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
      <Chevron size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-muted" />
      <span className="mono break-all">{id}</span>
    </button>
  );
}

// Dışarıdan saldıran adresler: nasıl saldırdıkları, nereye ulaşabildikleri ve hangi ağdan geldikleri.
export function AttackersPage() {
  const { t } = useT();
  const { isAdmin } = useMe();
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("q") ?? "");
  const [open, setOpen] = useState("");
  const [limit, setLimit] = useState(PAGE);
  const [banning, setBanning] = useState("");
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "all";
  const nets = params.get("view") === "net";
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
  const find = (v: string) => {
    setLimit(PAGE);
    setSearch(v);
  };
  const devs = useDevices().data?.data ?? NO_DEVICES;
  const names = useMemo(() => new Map(devs.map((d) => [d.devid, deviceName(d)])), [devs]);
  const device = (id: string) => names.get(id) ?? id;
  const api = new URLSearchParams({ days: String(days) });
  for (const d of filter.devids) api.append("devid", d);
  const q = useQuery({ queryKey: ["attackers", api.toString()], queryFn: () => apiGet<Envelope<Attackers>>("/api/attackers", api), placeholderData: keepPreviousData, retry: false });
  const data = q.data?.data;
  const all = data?.attackers ?? NONE;
  const count = (x: Tab) => (x === "all" ? data?.total : data?.counts[x]) ?? 0;
  const inThis = all.filter((a) => inTab(a, tab));
  const rows = inThis.filter((a) => matches(a, search, [a.cc ? countryName(a.cc) : "", ...a.devids.map(device)]));
  const groups = nets ? byNet(rows) : [];
  const size = nets ? groups.length : rows.length;
  const kpi = (n: number) => (data ? formatInt(n) : "–");
  const cut = !!data && data.total > all.length;

  const exportCsv = () => {
    const cols: [TKey, (a: Attacker) => string][] = [
      ["attackers.col.ip", (a) => a.ip],
      ["attackers.col.net", (a) => a.net],
      ["attackers.col.country", (a) => (a.cc ? countryName(a.cc) : "")],
      ["attackers.col.org", (a) => a.org],
      ["attackers.col.level", (a) => t(levelKey(a.level))],
      ["attackers.col.reach", (a) => t(reachKey(a.reach, a.methods))],
      ["attackers.col.method", (a) => a.methods.map((m) => t(`attackers.by.${m}`)).join("; ")],
      ["attackers.col.denied", (a) => String(a.denied)],
      ["attackers.col.attacks", (a) => String(a.attacks)],
      ["attackers.col.fails", (a) => String(a.fails)],
      ["attackers.col.ports", (a) => a.ports.join(" ")],
      ["attackers.signatures", (a) => a.signatures.join("; ")],
      ["attackers.banned", (a) => t(a.banned ? "attackers.yes" : "attackers.no")],
      ["attackers.col.first", (a) => formatDateTime(a.first)],
      ["attackers.col.last", (a) => formatDateTime(a.last)],
    ];
    downloadText(`kyr-${t("attackers.file")}.csv`, toCsv(cols.map(([k]) => t(k)), rows.map((a) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(a)])))));
  };

  const origin = (cc: string, org: string) => (
    <span className="ml-5.5 block text-xs text-muted">{[cc && country(cc), org].filter(Boolean).join(" · ") || "–"}</span>
  );
  const banCell = (what: string, banned: boolean) => isAdmin && (
    <TableCell className="text-right align-top">
      {!banned && <Button variant="outline" size="sm" aria-label={`${t("bans.ban")}: ${what}`} onClick={() => setBanning(what)}>{t("bans.ban")}</Button>}
    </TableCell>
  );

  const addressRow = (a: Attacker) => (
    <Fragment key={a.ip}>
      <TableRow data-testid="attacker-row">
        <TableCell className="min-w-52 align-top"><Toggle id={a.ip} open={open === a.ip} onOpen={setOpen} />{origin(a.cc, a.org)}</TableCell>
        <TableCell className="min-w-36 align-top text-sm"><Status level={a.level} reach={a.reach} methods={a.methods} banned={a.banned ? t("attackers.banned") : ""} /></TableCell>
        <TableCell className="align-top text-sm"><Methods list={a.methods} />{a.lists.length > 0 && <span className="block text-xs text-danger-text">{t("attackers.listed")}</span>}</TableCell>
        <TableCell className="num text-right align-top">{formatInt(tries(a))}</TableCell>
        <TableCell className="max-w-72 align-top text-sm">
          {a.signatures.length > 0 && <span className="block break-words">{a.signatures.slice(0, 2).join(", ")}{a.signatures.length > 2 && ` +${a.signatures.length - 2}`}</span>}
          {a.users.length > 0 && <span className="block break-words">{t("attackers.users", { list: `${a.users.slice(0, 3).join(", ")}${a.users.length > 3 ? " …" : ""}` })}</span>}
          {a.ports.length > 0 && <span className="block text-muted">{t("attackers.portsLine", { n: many(a.ports.length), list: portText(a.ports) })}</span>}
          {a.targets > 1 && <span className="block text-muted">{t("attackers.targetsLine", { n: many(a.targets) })}</span>}
        </TableCell>
        <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(a.last)}</TableCell>
        {banCell(a.ip, a.banned)}
      </TableRow>
      {open === a.ip && (
        <TableRow className="bg-surface-2/40 hover:bg-surface-2/40">
          <TableCell colSpan={7}><DetailBox a={a} days={days} devids={filter.devids} device={device} /></TableCell>
        </TableRow>
      )}
    </Fragment>
  );

  const netRow = (n: Net) => (
    <Fragment key={n.net}>
      <TableRow data-testid="net-row">
        <TableCell className="min-w-52 align-top"><Toggle id={n.net} open={open === n.net} onOpen={setOpen} />{origin(n.cc, n.org)}</TableCell>
        <TableCell className="min-w-36 align-top text-sm"><Status level={n.level} reach={n.reach} methods={n.methods} banned={n.banned > 0 ? t("attackers.bannedOf", { n: n.banned, all: n.list.length }) : ""} /></TableCell>
        <TableCell className="align-top text-sm"><Methods list={n.methods} /></TableCell>
        <TableCell className="num text-right align-top">{formatInt(n.tries)}</TableCell>
        <TableCell className="num text-right align-top">{formatInt(n.list.length)}</TableCell>
        <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(n.last)}</TableCell>
        {banCell(n.net, n.banned === n.list.length)}
      </TableRow>
      {open === n.net && (
        <TableRow className="bg-surface-2/40 hover:bg-surface-2/40">
          <TableCell colSpan={7}>
            <ul className="m-0 grid list-none gap-1 p-0 pl-5.5 text-sm" data-testid="net-detail">
              {n.list.slice(0, 50).map((a) => (
                <li key={a.ip}><IpLink ip={a.ip} /> <span className="text-muted">· {a.methods.map((m) => t(`attackers.by.${m}`)).join(", ")} · <span className="num">{formatInt(tries(a))}</span> · {formatDateTime(a.last)}</span></li>
              ))}
            </ul>
            <Button variant="outline" size="sm" className="mt-2 ml-5.5" onClick={() => { find(n.net); put("view", "", ""); }}>{t("attackers.showAddresses")}</Button>
          </TableCell>
        </TableRow>
      )}
    </Fragment>
  );

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={Crosshair}
        title={t("nav.attackers")}
        summary={t("attackers.summary")}
        actions={
          <NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => put("days", e.target.value, "7")}>
            {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
          </NativeSelect>
        }
      />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Crosshair} onClick={() => put("tab", "all", "all")} label={t("attackers.kpi.all")} value={`${kpi(data?.total ?? 0)}${data?.more ? "+" : ""}`} />
        <StatCard icon={DoorOpen} tone={data?.counts.in ? "danger" : "success"} onClick={() => put("tab", "in", "all")} label={t("attackers.kpi.in")} value={kpi(count("in"))} />
        <StatCard icon={Ban} tone="success" label={t("attackers.kpi.banned")} value={kpi(data?.counts.banned ?? 0)} />
        <StatCard icon={Network} tone="neutral" label={t("attackers.kpi.nets")} value={kpi(data?.counts.nets ?? 0)} />
      </div>
      <Distribution
        title={t("attackers.byMethod")}
        items={(["exploit", "password", "scan"] as const).map((x, i) => ({ label: t(`attackers.tab.${x}`), value: count(x), color: ["bg-danger", "bg-warning", "bg-accent"][i], onClick: () => put("tab", x, "all") }))}
      />
      <Tabs value={tab} onValueChange={(v) => put("tab", v, "all")}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.attackers")}>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`attackers.tab.${x}`)}
                {data && <span className="num ml-1.5 text-xs text-muted">{formatInt(count(x))}</span>}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="flex flex-wrap items-center gap-2">
            <div className="w-36">
            <NativeSelect aria-label={t("attackers.view")} value={nets ? "net" : ""} onChange={(e) => put("view", e.target.value, "")}>
              <option value="">{t("attackers.view.ip")}</option>
              <option value="net">{t("attackers.view.net")}</option>
            </NativeSelect>
            </div>
            <Input type="search" value={search} onChange={(e) => find(e.target.value)} aria-label={t("attackers.search")} placeholder={t("attackers.search")} className="w-64" />
            <Button variant="outline" size="sm" disabled={rows.length === 0} onClick={exportCsv}>
              <Download size={14} aria-hidden="true" />
              {t("policies.csv")}
            </Button>
          </div>
        </div>
        <TabsContent value={tab}>
          <Panel
            title={t(`attackers.tab.${tab}`)}
            description={`${t(`attackers.desc.${tab}`)}${cut ? ` ${t("attackers.cut", { n: formatInt(all.length) })}` : ""}`}
            testId="attackers"
            isLoading={q.isLoading}
            error={q.data ? null : q.error}
            onRetry={() => void q.refetch()}
            empty={rows.length === 0}
            emptyText={t(inThis.length > 0 ? "attackers.noMatch" : all.length === 0 ? "attackers.none" : `attackers.empty.${tab}`)}
            bodyClassName="overflow-x-auto p-0 pt-3"
          >
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t(nets ? "attackers.col.net" : "attackers.col.ip")}</TableHead>
                  <TableHead>{t("attackers.col.status")}</TableHead>
                  <TableHead>{t("attackers.col.method")}</TableHead>
                  <TableHead className="text-right">{t("attackers.col.tries")}</TableHead>
                  {nets ? <TableHead className="text-right">{t("attackers.col.addresses")}</TableHead> : <TableHead>{t("attackers.col.what")}</TableHead>}
                  <TableHead>{t("attackers.col.last")}</TableHead>
                  {isAdmin && <TableHead><span className="sr-only">{t("bans.ban")}</span></TableHead>}
                </TableRow>
              </TableHeader>
              <TableBody>{nets ? groups.slice(0, limit).map(netRow) : rows.slice(0, limit).map(addressRow)}</TableBody>
            </Table>
            {size > limit && (
              <div className="p-3 text-center">
                <Button variant="outline" size="sm" onClick={() => setLimit(limit + PAGE)}>{t("attackers.more", { n: formatInt(size - limit) })}</Button>
              </div>
            )}
          </Panel>
          {!!data?.skipped && (
            <p className="m-0 mt-2 flex items-start gap-1.5 text-xs text-muted"><ShieldCheck size={14} aria-hidden="true" className="mt-px shrink-0" />{t("attackers.skipped", { n: formatInt(data.skipped) })}</p>
          )}
        </TabsContent>
      </Tabs>
      {banning && <BanForm ips={banning} onClose={() => { setBanning(""); void q.refetch(); }} />}
    </section>
  );
}
