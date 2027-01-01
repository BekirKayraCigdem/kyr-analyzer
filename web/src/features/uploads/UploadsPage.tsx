import { Fragment, useMemo, useState, type ReactNode } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, Download, MonitorUp, ShieldAlert, Sparkles, Upload } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { BarList } from "../../components/ui/viz/BarList";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadText, toCsv } from "../../lib/csv";
import { formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { kindTitle } from "../anomalies/anomaly";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { PERIODS } from "../exposed/exposed";
import { countryFlag, countryName } from "../ip/country";
import { IpLink } from "../ip/IpLink";
import { change, channelKey, fillDays, has, isRisky, TABS, uploadLogs, type Day, type Dest, type Detail, type FileEvent, type Files, type Host, type Named, type Tab, type Uploads } from "./uploads";

const NO_DEVICES: Device[] = [];
const country = (cc: string) => `${countryFlag(cc)} ${countryName(cc)}`.trim();
const dayText = (ms: number) => new Date(ms).toISOString().slice(0, 10).split("-").reverse().join(".");

function DayBars({ list, days, label, tall = false }: { list: Day[]; days: number; label: string; tall?: boolean }) {
  const { t } = useT();
  const all = fillDays(list, days, useNow(60_000));
  const max = Math.max(1, ...all.map((d) => d.bytes));
  const top = all.reduce((a, b) => (b.bytes > a.bytes ? b : a));
  return (
    <div role="img" aria-label={`${label}. ${t("uploads.peak", { day: dayText(top.day), size: formatBytes(top.bytes) })}`}>
      <div className={`flex ${tall ? "h-44" : "h-24"} items-end gap-0.5 border-b border-border`}>
        {all.map((d) => (
          <div key={d.day} title={`${dayText(d.day)}: ${formatBytes(d.bytes)}`} className="flex h-full flex-1 items-end">
            <div className="w-full rounded-t-sm bg-accent" style={{ height: `${(d.bytes / max) * 100}%` }} />
          </div>
        ))}
      </div>
      <div className="num flex justify-between text-xs text-muted" aria-hidden="true">
        <span>{dayText(all[0].day)}</span>
        <span>{t("uploads.peak", { day: dayText(top.day), size: formatBytes(top.bytes) })}</span>
        <span>{dayText(all[all.length - 1].day)}</span>
      </div>
    </div>
  );
}

function Channels({ list }: { list: Named[] }) {
  const { t } = useT();
  return (
    <>
      {list.slice(0, 3).map((c) => (
        <span key={c.name} className="block whitespace-nowrap">
          <span className={isRisky(c.name) ? "font-medium" : ""}>{t(channelKey(c.name))}</span> <span className="num text-xs text-muted">{formatBytes(c.bytes)}</span>
        </span>
      ))}
    </>
  );
}

function Change({ bytes, prev, hasPrev }: { bytes: number; prev: number; hasPrev: boolean }) {
  const { t } = useT();
  const c = change(bytes, prev, hasPrev);
  if (c) return <span className={c.up ? "font-medium" : "text-muted"}>{c.text}</span>;
  return <span className="text-muted">{hasPrev && bytes > 0 ? t("uploads.noPrev") : "–"}</span>;
}

function DestName({ d }: { d: Dest }) {
  const { t } = useT();
  if (!d.key) return <span className="text-muted">{t("uploads.small")}</span>;
  return (
    <>
      <span className="break-words font-medium">{d.org || <IpLink ip={d.ips[0] ?? d.key} />}</span>
      {d.new && <Badge variant="warning" className="ml-1.5">{t("uploads.new")}</Badge>}
      {d.org && (
        <span className="block text-xs">
          {d.ips.slice(0, 2).map((ip, i) => <Fragment key={ip}>{i > 0 && ", "}<IpLink ip={ip} /></Fragment>)}
          {d.ips.length > 2 && " …"}
        </span>
      )}
    </>
  );
}

function HostDetail({ h, days, devids, device }: { h: Host; days: number; devids: string[]; device: (id: string) => string }) {
  const { t, lang } = useT();
  const now = useNow(60_000);
  const params = new URLSearchParams({ ip: h.ip, days: String(days) });
  for (const d of devids) params.append("devid", d);
  const q = useQuery({ queryKey: ["upload-detail", params.toString()], queryFn: () => apiGet<Envelope<Detail>>("/api/uploads/detail", params), staleTime: 60_000, retry: false });
  const d = q.data?.data;
  return (
    <div className="grid gap-4 py-1" data-testid="upload-detail">
      {h.anomalies.length > 0 && (
        <div className="text-sm">
          <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t("accounts.findings")}</h3>
          {h.anomalies.map((a) => <div key={a.id}>{kindTitle(a.kind, t)}{a.details.org && ` · ${a.details.org}`}<span className="text-muted"> · {formatBytes(a.observed)} · {formatDateTime(a.first_seen)}</span></div>)}
          <Link to="/anomalies">{t("accounts.openFindings")}</Link>
        </div>
      )}
      {q.isLoading ? (
        <p className="m-0 text-sm text-muted">{t("common.loading")}</p>
      ) : q.error || !d ? (
        <p role="alert" className="m-0 text-sm text-danger-text">{translateServerMessage(q.error?.message ?? "", lang)}</p>
      ) : (
        <>
          <div className="max-w-3xl">
            <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t("uploads.daily")}</h3>
            <DayBars list={d.daily} days={days} label={t("uploads.daily")} />
          </div>
          <div className="min-w-0">
            <h3 className="m-0 mb-1 text-xs font-medium text-muted">{t("uploads.destsOf")}</h3>
            <div className="max-h-80 overflow-auto rounded-control border border-border">
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("uploads.col.dest")}</TableHead>
                    <TableHead>{t("uploads.col.channel")}</TableHead>
                    <TableHead>{t("uploads.col.countries")}</TableHead>
                    <TableHead className="text-right">{t("uploads.col.sent")}</TableHead>
                    <TableHead>{t("uploads.col.last")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {d.dests.map((x) => (
                    <TableRow key={x.key} data-testid="dest-row">
                      <TableCell className="align-top text-sm"><DestName d={x} /></TableCell>
                      <TableCell className="align-top text-sm"><Channels list={x.channels} /></TableCell>
                      <TableCell className="align-top text-sm">{x.countries.map(country).join(", ") || "–"}</TableCell>
                      <TableCell className="num text-right align-top">{formatBytes(x.bytes)}</TableCell>
                      <TableCell className="num whitespace-nowrap align-top text-sm">{formatDateTime(x.last)}</TableCell>
                    </TableRow>
                  ))}
                </TableBody>
              </Table>
            </div>
            <p className="m-0 mt-1 text-xs text-muted">{t("uploads.seenOn", { list: h.devids.map(device).join(", ") })} <Link to={uploadLogs(h.ip, days, now)}>{t("policies.use.logs")}</Link></p>
          </div>
        </>
      )}
    </div>
  );
}

type Col<R> = { key: TKey; right?: boolean; cell: (r: R) => ReactNode; csv: (r: R) => string };

// Yerel ağdan internete gönderilen veri: kim, nereye, hangi yolla, ne kadar.
export function UploadsPage() {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("q") ?? "");
  const [open, setOpen] = useState("");
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "hosts";
  const days = PERIODS.find((x) => String(x) === params.get("days")) ?? 7;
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
  const q = useQuery({ queryKey: ["uploads", api.toString()], queryFn: () => apiGet<Envelope<Uploads>>("/api/uploads", api), placeholderData: keepPreviousData, retry: false });
  // Dosya kayıtları ham loglardan okunur; yalnız sekmesi açılınca istenir.
  const fq = useQuery({ queryKey: ["upload-files", api.toString()], queryFn: () => apiGet<Envelope<Files>>("/api/uploads/files", api), enabled: tab === "files", placeholderData: keepPreviousData, retry: false });
  const d = q.data?.data;
  const files = fq.data?.data;
  const hasPrev = d?.has_prev ?? false;
  const total = d ? change(d.total, d.prev, hasPrev) : null;
  const channelText = (l: Named[]) => l.map((c) => `${t(channelKey(c.name))} ${formatBytes(c.bytes)}`).join(", ");

  const hostCols: Col<Host>[] = [
    { key: "uploads.col.channel", cell: (h) => <Channels list={h.channels} />, csv: (h) => channelText(h.channels) },
    { key: "uploads.col.sent", right: true, cell: (h) => <strong className="font-semibold">{formatBytes(h.bytes)}</strong>, csv: (h) => String(h.bytes) },
    { key: "uploads.col.change", right: true, cell: (h) => <Change bytes={h.bytes} prev={h.prev} hasPrev={hasPrev} />, csv: (h) => (hasPrev ? String(h.prev) : "") },
    { key: "uploads.col.dests", right: true, cell: (h) => formatInt(h.dests), csv: (h) => String(h.dests) },
    { key: "uploads.col.top", cell: (h) => h.top_dest || "–", csv: (h) => h.top_dest },
    { key: "uploads.col.last", cell: (h) => <span className="num whitespace-nowrap">{formatDateTime(h.last)}</span>, csv: (h) => formatDateTime(h.last) },
  ];
  const destCols: Col<Dest>[] = [
    { key: "uploads.col.dest", cell: (x) => <DestName d={x} />, csv: (x) => x.org || x.key || t("uploads.small") },
    { key: "uploads.col.channel", cell: (x) => <Channels list={x.channels} />, csv: (x) => channelText(x.channels) },
    { key: "uploads.col.countries", cell: (x) => x.countries.slice(0, 3).map(country).join(", ") || "–", csv: (x) => x.countries.map((c) => countryName(c)).join(", ") },
    { key: "uploads.col.sent", right: true, cell: (x) => <strong className="font-semibold">{formatBytes(x.bytes)}</strong>, csv: (x) => String(x.bytes) },
    { key: "uploads.col.change", right: true, cell: (x) => <Change bytes={x.bytes} prev={x.prev} hasPrev={hasPrev} />, csv: (x) => (hasPrev ? String(x.prev) : "") },
    { key: "uploads.col.hosts", right: true, cell: (x) => formatInt(x.hosts), csv: (x) => String(x.hosts) },
    { key: "uploads.col.first", cell: (x) => <span className="num whitespace-nowrap">{x.first > 0 ? formatDateTime(x.first) : "–"}</span>, csv: (x) => (x.first > 0 ? formatDateTime(x.first) : "") },
  ];
  const fileCols: Col<FileEvent>[] = [
    { key: "uploads.col.time", cell: (f) => <span className="num whitespace-nowrap">{formatDateTime(f.ts)}</span>, csv: (f) => formatDateTime(f.ts) },
    { key: "uploads.col.file", cell: (f) => <><span className="break-all font-medium">{f.file || "–"}</span>{(f.size > 0 || f.type) && <span className="block text-xs text-muted">{[f.type, f.size > 0 ? formatBytes(f.size) : ""].filter(Boolean).join(" · ")}</span>}</>, csv: (f) => f.file },
    { key: "uploads.col.sender", cell: (f) => <><IpLink ip={f.ip} /><span className="block text-xs text-muted">{[f.user, f.name].filter(Boolean).join(" · ")}</span></>, csv: (f) => [f.ip, f.user, f.name].filter(Boolean).join(" ") },
    { key: "uploads.col.dest", cell: (f) => <>{f.app || f.host || f.org || <IpLink ip={f.dst} />}<span className="block text-xs text-muted">{[f.app ? f.host || f.org : "", f.cc ? country(f.cc) : ""].filter(Boolean).join(" · ")}</span></>, csv: (f) => [f.app, f.host, f.org, f.dst].filter(Boolean).join(" ") },
    { key: "uploads.col.source", cell: (f) => <>{t(`uploads.src.${f.source}`)}{f.rule && <span className="block text-xs text-muted">{f.rule}</span>}</>, csv: (f) => t(`uploads.src.${f.source}`) },
    { key: "uploads.col.result", cell: (f) => <Badge variant={f.blocked ? "success" : "warning"}>{t(f.blocked ? "uploads.blocked" : "uploads.sent")}</Badge>, csv: (f) => t(f.blocked ? "uploads.blocked" : "uploads.sent") },
  ];
  const hosts = (d?.hosts ?? []).filter((h) => has(search, [h.ip, h.name, h.top_dest, ...h.users]));
  const dests = (d?.dests ?? []).filter((x) => has(search, [x.org, x.key, ...x.ips, ...x.apps, ...x.countries.map((c) => countryName(c))]));
  const events = (files?.files ?? []).filter((f) => has(search, [f.file, f.ip, f.name, f.user, f.app, f.host, f.org, f.dst]));
  const shown = { hosts: hosts.length, dests: dests.length, files: events.length }[tab];
  const all = { hosts: d?.hosts.length ?? 0, dests: d?.dests.length ?? 0, files: files?.files.length ?? 0 };
  const cq = tab === "files" ? fq : q;
  const cut = tab === "files" ? !!files && all.files >= files.limit : all[tab] >= 500;

  const exportCsv = () => {
    const save = <R,>(cols: Col<R>[], rows: R[]) => {
      const head = (c: Col<R>) => t(c.key === "uploads.col.sent" ? "uploads.csv.sent" : c.key === "uploads.col.change" ? "uploads.csv.prev" : c.key);
      downloadText(`kyr-${t("uploads.file")}-${t(`uploads.tab.${tab}`).toLowerCase()}.csv`, toCsv(cols.map(head), rows.map((r) => Object.fromEntries(cols.map((c) => [head(c), c.csv(r)])))));
    };
    if (tab === "hosts") save([{ key: "uploads.col.host", cell: () => null, csv: (h) => h.ip }, { key: "uploads.col.name", cell: () => null, csv: (h) => h.name }, { key: "uploads.col.users", cell: () => null, csv: (h) => h.users.join(", ") }, { key: "accounts.findings", cell: () => null, csv: (h) => h.anomalies.map((a) => kindTitle(a.kind, t)).join("; ") }, ...hostCols], hosts);
    else if (tab === "dests") save(destCols, dests);
    else save(fileCols, events);
  };
  const heads = <R,>(cols: Col<R>[]) => cols.map((c) => <TableHead key={c.key} className={c.right ? "text-right" : ""}>{t(c.key)}</TableHead>);
  const cells = <R,>(cols: Col<R>[], r: R) => cols.map((c) => <TableCell key={c.key} className={`align-top text-sm ${c.right ? "num text-right" : ""}`}>{c.cell(r)}</TableCell>);

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={Upload}
        title={t("nav.uploads")}
        summary={t("uploads.summary")}
        actions={
          <NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => put("days", e.target.value, "7")}>
            {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
          </NativeSelect>
        }
      />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Upload} label={t("uploads.kpi.total")} value={d ? formatBytes(d.total) : "–"} delta={total ? { text: total.text, tone: "flat" } : undefined} deltaLabel={t("uploads.vsPrev")} />
        <StatCard icon={MonitorUp} tone="neutral" label={t("uploads.kpi.hosts")} value={d ? formatInt(d.host_count) : "–"} />
        <StatCard icon={ShieldAlert} tone={d?.hosts.some((h) => h.anomalies.length > 0) ? "danger" : "success"} label={t("uploads.kpi.found")} value={d ? formatInt(d.hosts.filter((h) => h.anomalies.length > 0).length) : "–"} />
        <StatCard icon={Sparkles} tone={d?.dests.some((x) => x.new) ? "warning" : "neutral"} label={t("uploads.kpi.new")} value={d ? formatInt(d.dests.filter((x) => x.new).length) : "–"} />
      </div>
      {d && d.total > 0 && (
        <div className="grid gap-4 lg:grid-cols-[2fr_1fr]">
          <Panel title={t("uploads.daily")} description={t("uploads.dailyDesc")}><DayBars tall list={d.daily} days={days} label={t("uploads.daily")} /></Panel>
          <Panel title={t("uploads.channels")} description={t("uploads.channelsDesc")}>
            <BarList aria-label={t("uploads.channels")} data={d.channels.map((c) => ({ id: c.name, name: t(channelKey(c.name)), value: c.bytes }))} valueFormatter={formatBytes} />
          </Panel>
        </div>
      )}
      <Tabs value={tab} onValueChange={(v) => put("tab", v, "hosts")}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.uploads")}>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`uploads.tab.${x}`)}
                {(x === "files" ? files : d) && <span className="num ml-1.5 text-xs text-muted">{formatInt(all[x])}</span>}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="flex flex-wrap items-center gap-2">
            <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} aria-label={t("uploads.search")} placeholder={t("uploads.search")} className="w-64" />
            <Button variant="outline" size="sm" disabled={shown === 0} onClick={exportCsv}>
              <Download size={14} aria-hidden="true" />
              {t("policies.csv")}
            </Button>
          </div>
        </div>
        <TabsContent value={tab}>
          <Panel
            title={t(`uploads.tab.${tab}`)}
            description={`${t(`uploads.desc.${tab}`)}${cut ? ` ${t("uploads.cut", { n: 500 })}` : ""}`}
            testId="uploads"
            isLoading={cq.isLoading}
            error={cq.data ? null : cq.error}
            onRetry={() => void cq.refetch()}
            empty={shown === 0}
            emptyText={t(all[tab] > 0 ? "uploads.noMatch" : `uploads.none.${tab}`)}
            bodyClassName="overflow-x-auto p-0 pt-3"
          >
            {tab === "hosts" ? (
              <Table>
                <TableHeader><TableRow><TableHead>{t("uploads.col.host")}</TableHead>{heads(hostCols)}</TableRow></TableHeader>
                <TableBody>
                  {hosts.map((h) => {
                    const on = open === h.ip;
                    const Chevron = on ? ChevronDown : ChevronRight;
                    return (
                      <Fragment key={h.ip}>
                        <TableRow data-testid="host-row">
                          <TableCell className="min-w-48 align-top">
                            <button type="button" aria-expanded={on} onClick={() => setOpen(on ? "" : h.ip)} className="flex cursor-pointer items-start gap-1.5 rounded border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
                              <Chevron size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-muted" />
                              <span className="break-all">{h.name || h.ip}</span>
                            </button>
                            {(h.name || h.users.length > 0) && <span className="ml-5.5 block text-xs text-muted">{[h.name ? h.ip : "", ...h.users.slice(0, 2)].filter(Boolean).join(" · ")}</span>}
                            {h.anomalies.length > 0 && <span className="ml-5.5 mt-1 flex flex-wrap gap-1">{[...new Set(h.anomalies.map((a) => a.kind))].map((k) => <Badge key={k} variant="danger">{kindTitle(k, t)}</Badge>)}</span>}
                          </TableCell>
                          {cells(hostCols, h)}
                        </TableRow>
                        {on && <TableRow className="bg-surface-2/40 hover:bg-surface-2/40"><TableCell colSpan={7}><HostDetail h={h} days={days} devids={filter.devids} device={device} /></TableCell></TableRow>}
                      </Fragment>
                    );
                  })}
                </TableBody>
              </Table>
            ) : tab === "dests" ? (
              <Table>
                <TableHeader><TableRow>{heads(destCols)}</TableRow></TableHeader>
                <TableBody>{dests.map((x) => <TableRow key={x.key} data-testid="dest-row">{cells(destCols, x)}</TableRow>)}</TableBody>
              </Table>
            ) : (
              <Table>
                <TableHeader><TableRow>{heads(fileCols)}</TableRow></TableHeader>
                <TableBody>{events.map((f, i) => <TableRow key={i} data-testid="file-row">{cells(fileCols, f)}</TableRow>)}</TableBody>
              </Table>
            )}
          </Panel>
        </TabsContent>
      </Tabs>
    </section>
  );
}
