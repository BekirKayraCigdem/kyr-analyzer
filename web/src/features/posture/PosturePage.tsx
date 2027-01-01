import { useMemo } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ShieldCheck } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { Badge } from "../../components/ui/badge";
import { NativeSelect } from "../../components/ui/native-select";
import { InfoText } from "../../components/ui/info-text";
import { PageHeader } from "../../components/ui/page-header";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { ProgressCircle } from "../../components/ui/viz/ProgressCircle";
import { useT } from "../../i18n";
import { formatInt, formatMax1 } from "../../lib/format";
import { SEVERITY_VAR } from "../../lib/severity";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import type { Accounts } from "../accounts/accounts";
import type { EntityRisk } from "../anomalies/Entities";
import { kindTitle, subject } from "../anomalies/anomaly";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { blindDevices, useCoverage } from "../health/coverage";
import { INCIDENTS, keyText, typeKey, type Incident } from "../incidents/incident";
import { useHostName } from "../ip/HostNames";
import { IpLink } from "../ip/IpLink";
import { fillHistory, LEVEL_COLOR, LEVEL_VARIANT, reasonDo, reasonLink, reasonTitle, weekChange, type Day, type Level, type Posture } from "./posture";

const NO_DEVICES: Device[] = [];
const PERIODS = [30, 90] as const;
const REFRESH = 60_000;
const WEEK = 7 * 86_400_000;
const RANK: Record<string, number> = { critical: 4, high: 3, medium: 2, low: 1 };
const dayText = (d: string) => d.split("-").reverse().join(".");

function History({ list, days, now }: { list: Day[]; days: number; now: number }) {
  const { t } = useT();
  const all = fillHistory(list, days, new Date(now).toISOString().slice(0, 10));
  const first = list[0];
  const last = list[list.length - 1];
  return (
    <div role="img" aria-label={first ? t("posture.historyAria", { from: dayText(first.day), a: first.score, to: dayText(last.day), b: last.score }) : t("posture.history")}>
      <div className="relative flex h-28 items-end gap-0.5 border-b border-border">
        <span aria-hidden="true" className="absolute inset-x-0 top-0 border-t border-dashed border-border" />
        <span aria-hidden="true" className="absolute inset-x-0 top-1/2 border-t border-dashed border-border" />
        {all.map((d) => (
          <div key={d.day} title={`${dayText(d.day)}: ${d.score ?? t("posture.noRecord")}`} className="relative flex h-full flex-1 items-end">
            {d.score !== null && <div data-testid="posture-day" className="w-full rounded-t-sm bg-accent" style={{ height: `${Math.max(1, d.score)}%` }} />}
          </div>
        ))}
      </div>
      <div className="num flex justify-between text-xs text-muted" aria-hidden="true">
        <span>{dayText(all[0].day)}</span>
        <span>{t("posture.scaleNote")}</span>
        <span>{dayText(all[all.length - 1].day)}</span>
      </div>
    </div>
  );
}

function Bar({ value, color }: { value: number; color: string }) {
  return (
    <span aria-hidden="true" className="block h-1.5 w-full overflow-hidden rounded-full bg-surface-2">
      <span className="block h-full rounded-full" style={{ width: `${Math.min(100, value)}%`, background: color }} />
    </span>
  );
}

function LevelBadge({ level }: { level: Level }) {
  const { t } = useT();
  return <Badge variant={LEVEL_VARIANT[level]}>{t(`posture.level.${level}`)}</Badge>;
}

const minus = (p: number) => (p > 0 ? `−${formatMax1(p)}` : "0");
const row = "flex items-center justify-between gap-3";
const list = "m-0 grid list-none grid-cols-1 gap-2.5 p-0 text-sm";

// Güvenlik durumu: tek puan, puanı düşüren nedenler ve önce bakılacak olay, cihaz ve hesaplar.
export function PosturePage() {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const now = useNow(REFRESH);
  const hostName = useHostName();
  const [params, setParams] = useSearchParams();
  const days = PERIODS.find((x) => String(x) === params.get("days")) ?? 30;
  const devs = useDevices().data?.data ?? NO_DEVICES;
  const names = useMemo(() => new Map(devs.map((d) => [d.devid, deviceName(d)])), [devs]);
  const device = (id: string) => names.get(id) ?? id;
  const blind = blindDevices(devs, useCoverage().data?.data, now).filter((x) => filter.devids.length === 0 || filter.devids.includes(x.devid));

  const get = <T,>(path: string, extra: Record<string, string>) => {
    const p = new URLSearchParams(extra);
    for (const d of filter.devids) p.append("devid", d);
    return { queryKey: ["posture", path, p.toString()], queryFn: () => apiGet<Envelope<T>>(path, p), placeholderData: keepPreviousData, refetchInterval: REFRESH, retry: false };
  };
  // Yan listeler, bağlandıkları sayfalarla aynı uçlardan ve son 7 günden okunur: puanlar her yerde aynı çıkar.
  const at = Math.floor(now / REFRESH) * REFRESH;
  const span = { from: String(at - WEEK), to: String(at) };
  const q = useQuery(get<Posture>("/api/posture", { days: String(days) }));
  const inc = useQuery(get<Incident[]>(INCIDENTS, span));
  const ent = useQuery(get<EntityRisk[]>("/api/risk/entities", span));
  const acc = useQuery(get<Accounts>("/api/accounts", { days: "7" }));

  const d = q.data?.data;
  const open = (inc.data?.data ?? []).filter((x) => x.status !== "closed").sort((a, b) => (RANK[b.severity] ?? 0) - (RANK[a.severity] ?? 0) || b.last_seen - a.last_seen);
  const hosts = (ent.data?.data ?? []).filter((x) => x.internal).slice(0, 5);
  const users = (acc.data?.data?.accounts ?? []).filter((x) => x.anomalies.length > 0).slice(0, 5);
  const diff = d ? weekChange(d.history, d.score) : null;
  const to = (path: string) => {
    const p = new URLSearchParams(path.split("?")[1]);
    for (const x of filter.devids) p.append("devid", x);
    return `${path.split("?")[0]}${p.size ? `?${p.toString()}` : ""}`;
  };
  const more = (path: string) => <Link to={to(path)} className="shrink-0 text-sm">{t("posture.showAll")}</Link>;
  const score = (n: number) => <strong className="num shrink-0">{n}</strong>;

  return (
    <section className="page grid content-start gap-4">
      <PageHeader icon={ShieldCheck} title={t("nav.posture")} summary={t("posture.summary")} />
      {blind.length > 0 && (
        <p role="note" data-testid="posture-blind" className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm">
          {t("posture.blind", { names: blind.map(deviceName).join(", ") })} <Link to={`/health?dev=${encodeURIComponent(blind[0].devid)}`}>{t("posture.blindLink")}</Link>
        </p>
      )}
      <div className="grid gap-4 lg:grid-cols-[1fr_2fr]">
        <Panel title={t("posture.score")} testId="posture-score" isLoading={q.isLoading} error={d ? null : q.error} onRetry={() => void q.refetch()} empty={!!d && !d.has_data} emptyText={t("posture.noData")}>
          {d && (
            <div className="flex flex-wrap items-center gap-5">
              <ProgressCircle value={d.score} size={128} stroke={11} color={LEVEL_COLOR[d.level]} aria-label={t("posture.score")}>
                <span className="num text-4xl font-semibold tracking-tight">{d.score}</span>
              </ProgressCircle>
              <div className="grid min-w-40 flex-1 content-center justify-items-start gap-2 text-sm">
                <LevelBadge level={d.level} />
                {d.critical && <span>{t("posture.critical")}</span>}
                <span className="text-muted">{diff === null ? t("posture.noWeek") : diff === 0 ? t("posture.same") : t(diff > 0 ? "posture.up" : "posture.down", { n: Math.abs(diff) })}</span>
                {!d.scanning && <span role="status" className="text-warning-text">{t("posture.scanOff")}</span>}
              </div>
            </div>
          )}
        </Panel>
        <Panel
          title={t("posture.history")}
          description={t("posture.historyDesc")}
          isLoading={q.isLoading}
          error={d ? null : q.error}
          empty={!!d && d.history.length === 0}
          emptyText={t(filter.devids.length > 1 ? "posture.historyMulti" : "posture.historyNone")}
          aside={
            <div className="shrink-0"><NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => setParams((p) => { const n = new URLSearchParams(p); if (e.target.value === "30") n.delete("days"); else n.set("days", e.target.value); return n; }, { replace: true })}>
              {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
            </NativeSelect></div>
          }
        >
          {d && <History list={d.history} days={days} now={now} />}
        </Panel>
      </div>
      {d?.has_data && (
        <>
          <Panel title={t("posture.areas")} description={t("posture.areasDesc")} testId="posture-areas">
            <ul className="m-0 grid list-none gap-x-8 gap-y-4 p-0 sm:grid-cols-2 lg:grid-cols-3">
              {d.areas.map((a) => (
                <li key={a.name} className="grid gap-1.5 text-sm">
                  <span className={row}>
                    <span className="font-medium">{t(`posture.area.${a.name}`)}</span>
                    <span className="num text-muted">{t("posture.lost", { p: minus(a.points), max: a.max })}</span>
                  </span>
                  <Bar value={(a.points / a.max) * 100} color={a.points / a.max >= 0.5 ? SEVERITY_VAR.high : SEVERITY_VAR.medium} />
                </li>
              ))}
            </ul>
          </Panel>
          <Panel title={t("posture.reasons")} description={t("posture.reasonsDesc")} testId="posture-reasons" empty={d.reasons.length === 0} emptyText={t("posture.clean")} bodyClassName="overflow-x-auto p-0 pt-3">
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead className="text-right">{t("posture.col.points")}</TableHead>
                  <TableHead>{t("posture.col.reason")}</TableHead>
                  <TableHead>{t("anom.colSev")}</TableHead>
                  <TableHead className="text-right">{t("posture.col.count")}</TableHead>
                  <TableHead>{t("posture.col.where")}</TableHead>
                  <TableHead><span className="sr-only">{t("posture.open")}</span></TableHead>
                </TableRow>
              </TableHeader>
              <TableBody>
                {d.reasons.map((r) => (
                  <TableRow key={r.kind} data-testid="reason-row">
                    <TableCell className="num text-right align-top text-sm font-semibold">{minus(r.points)}</TableCell>
                    <TableCell className="min-w-72 align-top">
                      <span className="text-sm font-medium">{reasonTitle(r.kind, t)}</span>
                      <InfoText text={reasonDo(r.kind, t)} className="max-w-prose text-xs" />
                    </TableCell>
                    <TableCell className="align-top"><SeverityBadge level={r.severity} /></TableCell>
                    <TableCell className="num text-right align-top text-sm">{formatInt(r.count)}</TableCell>
                    <TableCell className="min-w-44 align-top text-sm">
                      {r.subjects.map((s, i) => {
                        const name = subject(r.kind, s.name);
                        const dev = s.devid ? device(s.devid) : "";
                        return <span key={i} className="block break-words">{name || dev}{name && dev && <span className="text-xs text-muted"> · {dev}</span>}</span>;
                      })}
                      {r.count > r.subjects.length && <span className="block text-xs text-muted">{t("posture.moreSubjects", { n: r.count - r.subjects.length })}</span>}
                    </TableCell>
                    <TableCell className="whitespace-nowrap text-right align-top text-sm"><Link to={reasonLink(r.kind, filter.devids, t)} aria-label={`${t("posture.open")}: ${reasonTitle(r.kind, t)}`}>{t("posture.open")}</Link></TableCell>
                  </TableRow>
                ))}
              </TableBody>
            </Table>
          </Panel>
          <div className="grid gap-4 lg:grid-cols-3">
            <Panel title={t("posture.incidents")} aside={more("/incidents")} testId="posture-incidents" isLoading={inc.isLoading} error={inc.data ? null : inc.error} onRetry={() => void inc.refetch()} empty={open.length === 0} emptyText={t("inc.empty")}>
              <ul className={list}>
                {open.slice(0, 5).map((x) => (
                  <li key={x.id} className={row}>
                    <span className="min-w-0">
                      <Link to={`/incidents/${x.id}`} className="font-medium">{t(typeKey(x.type))}</Link>
                      <span className="block truncate text-xs text-muted">{[`#${x.number}`, keyText(x.subject), hostName(x.subject)].filter(Boolean).join(" · ")}</span>
                    </span>
                    <SeverityBadge level={x.severity} className="shrink-0" />
                  </li>
                ))}
              </ul>
              {open.length > 5 && <p className="m-0 mt-2.5 text-xs text-muted">{t("posture.moreSubjects", { n: open.length - 5 })}</p>}
            </Panel>
            <Panel title={t("posture.hosts")} description={t("posture.riskDesc")} aside={more("/anomalies?tab=entities&range=7d")} testId="posture-hosts" isLoading={ent.isLoading} error={ent.data ? null : ent.error} onRetry={() => void ent.refetch()} empty={hosts.length === 0} emptyText={t("posture.noHosts")}>
              <ul className={list}>
                {hosts.map((x) => (
                  <li key={x.ip} className={row}>
                    <span className="min-w-0">
                      <IpLink ip={x.ip} />
                      <span className="block truncate text-xs text-muted">{x.anomalies.length ? [...new Set(x.anomalies.map((a) => kindTitle(a.kind, t)))].join(", ") : t("posture.attacks", { n: formatInt(x.threats) })}</span>
                    </span>
                    {score(x.score)}
                  </li>
                ))}
              </ul>
            </Panel>
            <Panel title={t("posture.users")} description={t("posture.riskDesc")} aside={more("/accounts?tab=suspect&days=7")} testId="posture-users" isLoading={acc.isLoading} error={acc.data ? null : acc.error} onRetry={() => void acc.refetch()} empty={users.length === 0} emptyText={t("posture.noUsers")}>
              <ul className={list}>
                {users.map((x) => (
                  <li key={x.user} className={row}>
                    <span className="min-w-0">
                      <Link to={to(`/accounts?days=7&q=${encodeURIComponent(x.user)}`)} className="font-medium">{x.name || x.user}</Link>
                      <span className="block truncate text-xs text-muted">{[...new Set(x.anomalies.map((a) => kindTitle(a.kind, t)))].join(", ")}</span>
                    </span>
                    {score(x.score)}
                  </li>
                ))}
              </ul>
            </Panel>
          </div>
          {d.devices.length > 1 && (
            <Panel title={t("posture.devices")} description={t("posture.devicesDesc")} testId="posture-devices" bodyClassName="overflow-x-auto p-0 pt-3">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("anom.device")}</TableHead>
                    <TableHead>{t("posture.score")}</TableHead>
                    <TableHead>{t("common.status")}</TableHead>
                    <TableHead>{t("posture.col.top")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {d.devices.map((x) => (
                    <TableRow key={x.devid} data-testid="posture-device">
                      <TableCell className="text-sm"><Link to={`/posture?devid=${encodeURIComponent(x.devid)}`}>{device(x.devid)}</Link></TableCell>
                      <TableCell className="min-w-40"><span className="flex items-center gap-2.5"><span className="w-24"><Bar value={x.score} color={LEVEL_COLOR[x.level]} /></span>{score(x.score)}</span></TableCell>
                      <TableCell><LevelBadge level={x.level} /></TableCell>
                      <TableCell className="text-sm">{x.top ? reasonTitle(x.top, t) : "–"}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </Panel>
          )}
        </>
      )}
    </section>
  );
}
