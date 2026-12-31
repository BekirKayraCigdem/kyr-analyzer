import { Fragment, useMemo, useState } from "react";
import { keepPreviousData, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { ChevronDown, ChevronRight, Download, ListChecks } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import { apiGet, apiPost } from "../../api/client";
import type { Device, Envelope, TopRow } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Input } from "../../components/ui/input";
import { NativeSelect } from "../../components/ui/native-select";
import { PageHeader } from "../../components/ui/page-header";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { toast } from "../../components/ui/toaster";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { downloadText, toCsv } from "../../lib/csv";
import { formatBytes, formatDateTime, formatInt } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { deviceName } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { IpLink } from "../ip/IpLink";
import { changesParams, inTab, matches, PERIODS, policyTitle, sortFor, TABS, usageParams, why, type Finding, type Policies, type Policy, type Tab } from "./policies";

const NO_DEVICES: Device[] = [];
const NO_POLICIES: Policy[] = [];
const VARIANT: Record<Finding, "danger" | "warning" | "neutral"> = { unused: "danger", broad: "warning", low: "neutral" };
const DIMS = [["srcip", "policies.use.src"], ["dstip", "policies.use.dst"], ["service", "policies.use.service"]] as const;

function UseList({ p, dim, title }: { p: Policy; dim: (typeof DIMS)[number][0]; title: string }) {
  const { t, lang } = useT();
  const params = usageParams(p);
  for (const f of ["type:traffic", "subtype:forward"]) params.append("f", f);
  params.set("dim", dim);
  params.set("metric", "sessions");
  params.set("limit", "8");
  const q = useQuery({ queryKey: ["policy-use", params.toString()], queryFn: () => apiGet<Envelope<TopRow[]>>("/api/stats/top", params), staleTime: 300_000, retry: false });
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
              <span className="min-w-0 break-all">{dim === "service" ? r.key || "–" : <IpLink ip={r.key} />}</span>
              <span className="num text-muted">{formatInt(r.sessions)}</span>
            </li>
          ))}
        </ul>
      )}
    </div>
  );
}

function Detail({ p }: { p: Policy }) {
  const { t } = useT();
  const now = useNow(60_000);
  const logs = usageParams(p);
  const facts: [TKey, string][] = [
    ["policies.f.if", p.srcifs.length || p.dstifs.length ? `${p.srcifs.join(", ") || "–"} → ${p.dstifs.join(", ") || "–"}` : ""],
    ["policies.f.services", p.services.join(", ")],
    ["policies.f.first", formatDateTime(p.first)],
    ["policies.f.blocked", p.blocked ? formatInt(p.blocked) : ""],
  ];
  return (
    <div className="grid gap-4 py-1" data-testid="policy-detail">
      <dl className="m-0 flex flex-wrap gap-x-8 gap-y-2">
        {facts.filter(([, v]) => v).map(([k, v]) => (
          <div key={k} className="min-w-0 max-w-xl">
            <dt className="text-xs text-muted">{t(k)}</dt>
            <dd className="m-0 break-words text-sm">{v}</dd>
          </div>
        ))}
      </dl>
      <div className="grid gap-4 sm:grid-cols-2 lg:grid-cols-3">
        {DIMS.map(([dim, k]) => <UseList key={dim} p={p} dim={dim} title={t(k)} />)}
      </div>
      <p className="m-0 text-xs text-muted">
        {t("policies.use.note")} <Link to={`/logs?${logs.toString()}`}>{t("policies.use.logs")}</Link>
        {" · "}
        <Link to={`/changes?${changesParams(p, now).toString()}`}>{t("policies.changes")}</Link>
      </p>
    </div>
  );
}

// Loglarda görülen güvenlik duvarı kurallarını kullanımına göre ayırır; güvenlik duvarında hiçbir şey değiştirmez.
export function PoliciesPage() {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const qc = useQueryClient();
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState("");
  const [open, setOpen] = useState("");
  const tab: Tab = TABS.find((x) => x === params.get("tab")) ?? "unused";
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
  const q = useQuery({ queryKey: ["policies", api.toString()], queryFn: () => apiGet<Envelope<Policies>>("/api/policies", api), placeholderData: keepPreviousData, retry: false });
  const mark = useMutation({
    mutationFn: ({ p, done }: { p: Policy; done: boolean }) => apiPost("/api/policies/mark", { devid: p.devid, vd: p.vd, key: p.key, finding: p.finding, done }),
    onSuccess: (_, v) => toast.success(t(v.done ? "policies.marked" : "policies.unmarked")),
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
    onSettled: () => qc.invalidateQueries({ queryKey: ["policies"] }),
  });
  const d = q.data?.data;
  const all = d?.policies ?? NO_POLICIES;
  const multiVd = useMemo(() => new Set(all.map((p) => `${p.devid}|${p.vd}`)).size > new Set(all.map((p) => p.devid)).size, [all]);
  const count = (x: Tab) => all.filter((p) => inTab(p, x)).length;
  const inThis = all.filter((p) => inTab(p, tab));
  const rows = sortFor(inThis.filter((p) => matches(p, search, device(p.devid))), tab);
  // Kaydı dönemden kısa olan cihazda hiçbir kural "kullanılmıyor" çıkamaz; boş liste yanlış anlaşılmasın.
  const short = (d?.devices ?? []).filter((x) => x.days < (d?.days ?? days));

  const counts = tab !== "unused"; // kullanılmayan kuralın dönem sayıları hep sıfırdır

  const exportCsv = () => {
    const cols: [TKey, (p: Policy) => string][] = [
      ["policies.col.rule", (p) => p.name],
      ["policies.col.id", (p) => (p.id ? String(p.id) : p.key)],
      ["policies.col.device", (p) => device(p.devid)],
      ["policies.col.vd", (p) => p.vd],
      ["policies.col.finding", (p) => (p.finding ? t(`policies.tab.${p.finding}`) : "")],
      ["policies.col.why", (p) => why(p, t)],
      ["policies.col.last", (p) => formatDateTime(p.last)],
      ["policies.col.sessions", (p) => String(p.sessions)],
      ["policies.col.srcs", (p) => String(p.srcs)],
      ["policies.col.dsts", (p) => String(p.dsts)],
      ["policies.col.ports", (p) => String(p.ports)],
      ["policies.col.bytes", (p) => String(p.bytes)],
      ["policies.f.services", (p) => p.services.join(", ")],
      ["policies.col.done", (p) => (p.done ? `${formatDateTime(p.done)} ${p.done_by}` : "")],
    ];
    downloadText(`kyr-${t("policies.file")}.csv`, toCsv(cols.map(([k]) => t(k)), rows.map((p) => Object.fromEntries(cols.map(([k, get]) => [t(k), get(p)])))));
  };

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={ListChecks}
        title={t("nav.policies")}
        summary={t("policies.summary")}
        actions={
          <NativeSelect aria-label={t("policies.period")} value={days} onChange={(e) => put("days", e.target.value, "30")}>
            {PERIODS.map((x) => <option key={x} value={x}>{t("policies.lastDays", { n: x })}</option>)}
          </NativeSelect>
        }
      />
      <p className="m-0 rounded-control border border-border bg-surface-2 px-3 py-2 text-sm text-muted">{t("policies.limits")}</p>
      {short.length > 0 && (
        <p role="status" className="m-0 rounded-control border border-warning/40 bg-warning/10 px-3 py-2 text-sm">
          {t("policies.short", { list: short.map((x) => t("policies.shortItem", { device: device(x.devid), n: x.days })).join(", "), n: d?.days ?? days })}
        </p>
      )}
      <Tabs value={tab} onValueChange={(v) => put("tab", v, "unused")}>
        <div className="flex flex-wrap items-center justify-between gap-2">
          <TabsList aria-label={t("nav.policies")}>
            {TABS.map((x) => (
              <TabsTrigger key={x} value={x}>
                {t(`policies.tab.${x}`)}
                {d && <span className="num ml-1.5 text-xs text-muted">{formatInt(count(x))}</span>}
              </TabsTrigger>
            ))}
          </TabsList>
          <div className="flex flex-wrap items-center gap-2">
            <Input type="search" value={search} onChange={(e) => setSearch(e.target.value)} aria-label={t("policies.search")} placeholder={t("policies.search")} className="w-64" />
            <Button variant="outline" size="sm" disabled={rows.length === 0} onClick={exportCsv}>
              <Download size={14} aria-hidden="true" />
              {t("policies.csv")}
            </Button>
          </div>
        </div>
        <TabsContent value={tab}>
          <Panel
            title={t(`policies.tab.${tab}`)}
            description={t(`policies.desc.${tab}`, { n: d?.days ?? days })}
            testId="policies"
            isLoading={q.isLoading}
            error={q.data ? null : q.error}
            onRetry={() => void q.refetch()}
            empty={rows.length === 0}
            emptyText={t(inThis.length > 0 ? "policies.noMatch" : all.length === 0 ? "policies.none" : `policies.empty.${tab}`)}
            bodyClassName="overflow-x-auto p-0 pt-3"
          >
            <Table>
              <TableHeader>
                <TableRow>
                  <TableHead>{t("policies.col.rule")}</TableHead>
                  <TableHead>{t("policies.col.device")}</TableHead>
                  <TableHead>{t("policies.col.why")}</TableHead>
                  <TableHead>{t("policies.col.last")}</TableHead>
                  {counts && (["sessions", "srcs", "dsts", "ports", "bytes"] as const).map((k) => <TableHead key={k} className="text-right">{t(`policies.col.${k}`)}</TableHead>)}
                  {isAdmin && tab !== "all" && <TableHead><span className="sr-only">{t("policies.mark")}</span></TableHead>}
                </TableRow>
              </TableHeader>
              <TableBody>
                {rows.map((p) => {
                  const id = `${p.devid}|${p.vd}|${p.key}`;
                  const on = open === id;
                  const title = policyTitle(p, t);
                  const Chevron = on ? ChevronDown : ChevronRight;
                  return (
                    <Fragment key={id}>
                      <TableRow data-testid="policy-row">
                        <TableCell className="min-w-44">
                          <button type="button" aria-expanded={on} onClick={() => setOpen(on ? "" : id)} className="flex cursor-pointer items-start gap-1.5 rounded border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">
                            <Chevron size={16} aria-hidden="true" className="mt-0.5 shrink-0 text-muted" />
                            <span className="break-words">{title}</span>
                          </button>
                          {p.id > 0 && p.name && <span className="num ml-5.5 block text-xs text-muted">{t("policies.no", { id: p.key })}</span>}
                        </TableCell>
                        <TableCell className="text-sm">
                          {device(p.devid)}
                          {multiVd && p.vd && <span className="block text-xs text-muted">{p.vd}</span>}
                        </TableCell>
                        <TableCell className="min-w-52 text-sm">
                          {(tab === "all" || tab === "done") && p.finding && <Badge variant={VARIANT[p.finding]} className="mr-1.5">{t(`policies.tab.${p.finding}`)}</Badge>}
                          <span className="text-muted">{why(p, t)}</span>
                          {p.done > 0 && <span className="block text-xs text-muted">{t("policies.doneBy", { user: p.done_by, at: formatDateTime(p.done) })}</span>}
                        </TableCell>
                        <TableCell className="num whitespace-nowrap text-sm">{formatDateTime(p.last)}</TableCell>
                        {counts && [p.sessions, p.srcs, p.dsts, p.ports].map((n, i) => <TableCell key={i} className="num text-right">{formatInt(n)}</TableCell>)}
                        {counts && <TableCell className="num whitespace-nowrap text-right">{p.bytes ? formatBytes(p.bytes) : "–"}</TableCell>}
                        {isAdmin && tab !== "all" && (
                          <TableCell className="text-right">
                            <Button variant="outline" size="sm" disabled={mark.isPending} aria-label={t(p.done ? "policies.undoOf" : "policies.markOf", { name: title })} onClick={() => mark.mutate({ p, done: !p.done })}>
                              {t(p.done ? "policies.undo" : "policies.mark")}
                            </Button>
                          </TableCell>
                        )}
                      </TableRow>
                      {on && (
                        <TableRow className="bg-surface-2/40 hover:bg-surface-2/40">
                          <TableCell colSpan={10}><Detail p={p} /></TableCell>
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
