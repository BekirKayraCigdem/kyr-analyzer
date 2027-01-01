import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useSearchParams } from "react-router";
import { Radar, ScanSearch, ShieldCheck, ShieldAlert } from "lucide-react";
import { apiGet, apiPost } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { Input } from "../../components/ui/input";
import { PageHeader } from "../../components/ui/page-header";
import { Segmented } from "../../components/ui/segmented";
import { EmptyState } from "../../components/ui/states";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { Tabs, TabsContent, TabsList, TabsTrigger } from "../../components/ui/tabs";
import { toast } from "../../components/ui/toaster";
import { ProgressCircle } from "../../components/ui/viz/ProgressCircle";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { formatAgo, formatDateTime } from "../../lib/format";
import { SEVERITY_VAR } from "../../lib/severity";
import { useNow } from "../../lib/useNow";
import { useHostName } from "../ip/HostNames";
import { current as measured, expectedLabel, formatObserved, isActive, kindFull, statusKey, subject, type AnomalyList } from "./anomaly";
import { AnomalySheet } from "./AnomalySheet";
import { Entities } from "./Entities";
import { TACTICS, tacticKey, techniqueOf, type Tactic } from "./mitre";
import { Quality } from "./Quality";
import { SecurityLists } from "./SecurityLists";
import { Suggestions } from "./Suggestions";

type View = "active" | "closed" | "all";
const PAGE_TABS = ["findings", "entities", "quality", "lists"] as const;

const riskLevel = (r: number) => (r >= 60 ? "high" : r >= 25 ? "mid" : "low");
const RISK_COLOR = { low: "var(--success)", mid: SEVERITY_VAR.medium, high: SEVERITY_VAR.critical } as const;

const RANK: Record<string, number> = { critical: 4, high: 3, medium: 2, low: 1 };

export function AnomaliesPage() {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const qc = useQueryClient();
  const now = useNow(30_000);
  const [view, setView] = useState<View>("active");
  const [selected, setSelected] = useState<string | null>(null);
  const [tactic, setTactic] = useState<Tactic | null>(null);
  const [params, setParams] = useSearchParams();
  const [search, setSearch] = useState(params.get("q") ?? "");
  const tab = PAGE_TABS.find((x) => x === params.get("tab")) ?? "findings";
  const setTab = (v: string) =>
    setParams((p) => {
      const n = new URLSearchParams(p);
      if (v === "findings") n.delete("tab");
      else n.set("tab", v);
      return n;
    }, { replace: true });
  // Karneden kuralın kayıtlarına inilir: karnenin dönemi (30 gün) ve kapanan kayıtlar da açılır.
  const openKind = (kind: string) => {
    setSearch(kindFull(kind, t));
    setTactic(null);
    setView("all");
    setParams((p) => {
      const n = new URLSearchParams(p);
      for (const k of ["tab", "q", "from", "to"]) n.delete(k);
      n.set("range", "30d");
      return n;
    });
  };
  const q = useOverviewQuery<AnomalyList>("/api/anomalies");
  const devices = useQuery({ queryKey: ["devices"], queryFn: () => apiGet<Envelope<Device[]>>("/api/devices") });
  const scan = useMutation({
    mutationFn: () => apiPost("/api/anomalies/scan"),
    onSuccess: async () => {
      await Promise.all([qc.invalidateQueries({ queryKey: ["overview", "/api/anomalies"] }), qc.invalidateQueries({ queryKey: ["overview", "/api/risk/entities"] })]);
      toast.success(t("anom.scanDone"));
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });

  const data = q.data?.data;
  const items = data?.items ?? [];
  const active = items.filter(isActive);
  const count = (sev: string) => active.filter((a) => a.severity === sev).length;
  const inView = view === "all" ? items : items.filter((a) => isActive(a) === (view === "active"));
  const current = items.find((a) => a.id === selected);
  const lastScan = data?.failed ? 0 : (data?.last_scan ?? 0); // yarım kalan taramada görülmemek bir şey söylemez
  const hostName = useHostName();
  const devName = (id: string) => devices.data?.data?.find((d) => d.devid === id)?.devname || id || "—";
  const needle = search.trim().toLocaleLowerCase(lang);
  const rows = inView.filter(
    (a) =>
      (!tactic || techniqueOf(a.kind)?.tactic === tactic) &&
      (!needle || [kindFull(a.kind, t), a.entity, hostName(a.entity), devName(a.devid), techniqueOf(a.kind)?.id ?? "", a.note].some((x) => x.toLocaleLowerCase(lang).includes(needle))),
  ).sort((a, b) => (view === "active" ? (RANK[b.severity] ?? 0) - (RANK[a.severity] ?? 0) : 0) || b.last_seen - a.last_seen); // açık işte ağır olan üstte
  const filtered = tactic !== null || needle !== "";
  const level = riskLevel(data?.risk ?? 0);

  let summary: string | undefined;
  if (data && !data.enabled) summary = t("anom.disabled");
  else if (data) summary = data.last_scan > 0 ? t("anom.lastScan", { ago: formatAgo(data.last_scan, now) }) : t("anom.noScan");

  return (
    <section className="page grid content-start gap-4">
      <PageHeader
        icon={Radar}
        title={t("anom.title")}
        summary={summary}
        actions={
          isAdmin && (
            <Button variant="outline" size="sm" disabled={scan.isPending || !data?.enabled} onClick={() => scan.mutate()}>
              <ScanSearch size={14} aria-hidden="true" />
              {scan.isPending ? t("anom.scanning") : t("anom.scan")}
            </Button>
          )
        }
      />
      {data?.failed && <FormError>{t("anom.scanFailed")}</FormError>}
      <div className="grid gap-3 sm:grid-cols-2 lg:grid-cols-5">
        <div className="flex items-center gap-4 rounded-card border border-border bg-surface p-4">
          <ProgressCircle value={data?.risk ?? 0} size={64} color={RISK_COLOR[level]} aria-label={t("anom.risk")}>
            <span className="num text-lg font-semibold">{data ? data.risk : "–"}</span>
          </ProgressCircle>
          <div className="min-w-0">
            <div className="text-sm text-muted">{t("anom.risk")}</div>
            <div className="font-semibold">{data ? t(`anom.risk.${level}`) : "—"}</div>
          </div>
        </div>
        {(["critical", "high", "medium", "low"] as const).map((s) => (
          <StatCard key={s} icon={ShieldAlert} tone={count(s) === 0 ? "neutral" : s === "critical" || s === "high" ? "danger" : s === "medium" ? "warning" : "accent"} data-testid={`anom-${s}`} label={t("anom.activeSev", { sev: t(`sev.${s}`) })} value={data ? count(s) : "–"} />
        ))}
      </div>
      <Tabs value={tab} onValueChange={setTab}>
        <TabsList aria-label={t("anom.title")}>
          {PAGE_TABS.map((x) => <TabsTrigger key={x} value={x}>{t(`anom.tab.${x}`)}</TabsTrigger>)}
        </TabsList>
        <TabsContent value="findings" className="grid gap-4">
          {isAdmin && data?.enabled && <Suggestions />}
          <section aria-label={t("mitre.title")} className="grid grid-cols-[repeat(auto-fit,minmax(130px,1fr))] gap-2">
            {TACTICS.map((x) => {
              const n = active.filter((a) => techniqueOf(a.kind)?.tactic === x).length;
              return (
                <button
                  key={x}
                  type="button"
                  aria-pressed={tactic === x}
                  onClick={() => setTactic(tactic === x ? null : x)}
                  className={cn(
                    "flex h-auto items-center justify-between gap-2 rounded-control border bg-surface px-3 py-2 text-left text-xs shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent",
                    tactic === x ? "border-accent ring-2 ring-accent/30" : "border-border",
                    n ? "text-fg" : "text-muted",
                  )}
                >
                  <span>{t(tacticKey(x))}</span>
                  <strong className={cn("num text-sm", n > 0 && "text-danger-text")}>{n}</strong>
                </button>
              );
            })}
          </section>
          <Input type="search" aria-label={t("anom.search")} placeholder={t("anom.search")} value={search} onChange={(e) => setSearch(e.target.value)} className="max-w-sm" />
          <Panel
            title={t("anom.list")}
            testId="anomaly-list"
            isLoading={q.isLoading}
            error={q.error}
            onRetry={() => void q.refetch()}
            bodyClassName="p-0 pt-3"
            aside={
              <Segmented<View>
                label={t("anom.view")}
                value={view}
                onChange={setView}
                options={[
                  { value: "active", label: t("anom.view.active") },
                  { value: "closed", label: t("anom.view.closed") },
                  { value: "all", label: t("anom.view.all") },
                ]}
              />
            }
          >
            {rows.length === 0 ? (
              <EmptyState icon={<ShieldCheck size={24} />} title={t(filtered ? "anom.noMatch" : view === "active" ? "anom.emptyActive" : "anom.empty")} body={t(filtered ? "anom.noMatchBody" : "anom.emptyBody")} />
            ) : (
              <Table>
                <TableHeader>
                  <TableRow>
                    <TableHead>{t("anom.colSev")}</TableHead>
                    <TableHead>{t("anom.colWhat")}</TableHead>
                    <TableHead>ATT&amp;CK</TableHead>
                    <TableHead>{t("anom.observed")}</TableHead>
                    <TableHead>{t("anom.last")}</TableHead>
                    <TableHead>{t("common.status")}</TableHead>
                  </TableRow>
                </TableHeader>
                <TableBody>
                  {rows.map((a) => {
                    const exp = expectedLabel(a.kind);
                    const on = subject(a.kind, a.entity);
                    const cur = measured(a, lastScan);
                    return (
                      <TableRow key={a.id} className="cursor-pointer" onClick={() => setSelected(a.id)}>
                        <TableCell><SeverityBadge level={a.severity} /></TableCell>
                        <TableCell className="min-w-52">
                          <button
                            type="button"
                            className="border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent"
                            onClick={(e) => {
                              e.stopPropagation();
                              setSelected(a.id);
                            }}
                          >
                            {kindFull(a.kind, t)}
                          </button>
                          <div className="text-xs text-muted">{[on, on && hostName(on), devName(a.devid)].filter(Boolean).join(" · ")}</div>
                        </TableCell>
                        <TableCell className="whitespace-nowrap text-xs text-muted">{techniqueOf(a.kind)?.id ?? "—"}</TableCell>
                        <TableCell className="whitespace-nowrap">
                          <span className="num font-medium">{formatObserved(a.kind, a.observed)}</span>
                          {exp && <div className="num text-xs text-muted">{`${t(exp)}: ${formatObserved(a.kind, a.expected)}`}</div>}
                          {cur && <div className="num text-xs text-muted">{cur.gone ? t("anom.nowGone") : `${t("anom.now")}: ${formatObserved(a.kind, cur.value)}`}</div>}
                        </TableCell>
                        <TableCell className="whitespace-nowrap">
                          <time title={formatDateTime(a.last_seen)} className="num text-sm">{formatAgo(a.last_seen, now)}</time>
                        </TableCell>
                        <TableCell>
                          <Badge variant={a.status === "open" ? "danger" : a.status === "ack" ? "warning" : "neutral"}>{t(statusKey(a.status))}</Badge>
                        </TableCell>
                      </TableRow>
                    );
                  })}
                </TableBody>
              </Table>
            )}
          </Panel>
        </TabsContent>
        <TabsContent value="entities"><Entities /></TabsContent>
        <TabsContent value="quality"><Quality now={now} onOpen={openKind} /></TabsContent>
        <TabsContent value="lists"><SecurityLists isAdmin={isAdmin} /></TabsContent>
      </Tabs>
      {current && <AnomalySheet key={current.id} item={current} lastScan={lastScan} device={devName(current.devid)} isAdmin={isAdmin} onClose={() => setSelected(null)} />}
    </section>
  );
}
