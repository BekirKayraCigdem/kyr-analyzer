import { useState } from "react";
import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Radar, ScanSearch, ShieldCheck } from "lucide-react";
import { apiGet, apiPost } from "../../api/client";
import type { Device, Envelope } from "../../api/types";
import { useMe } from "../../app/useMe";
import { Panel } from "../../components/Panel";
import { SeverityBadge } from "../../components/SeverityBadge";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { PageHeader } from "../../components/ui/page-header";
import { Segmented } from "../../components/ui/segmented";
import { EmptyState } from "../../components/ui/states";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { toast } from "../../components/ui/toaster";
import { ProgressCircle } from "../../components/ui/viz/ProgressCircle";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatAgo, formatDateTime } from "../../lib/format";
import { SEVERITY_VAR } from "../../lib/severity";
import { useNow } from "../../lib/useNow";
import { expectedLabel, formatObserved, isActive, kindTitle, statusKey, subject, type AnomalyList } from "./anomaly";
import { AnomalySheet } from "./AnomalySheet";

type View = "active" | "closed" | "all";

const riskLevel = (r: number) => (r >= 60 ? "high" : r >= 25 ? "mid" : "low");
const RISK_COLOR = { low: "var(--success)", mid: SEVERITY_VAR.medium, high: SEVERITY_VAR.critical } as const;

export function AnomaliesPage() {
  const { t, lang } = useT();
  const { isAdmin } = useMe();
  const qc = useQueryClient();
  const now = useNow(30_000);
  const [view, setView] = useState<View>("active");
  const [selected, setSelected] = useState<string | null>(null);
  const q = useOverviewQuery<AnomalyList>("/api/anomalies");
  const devices = useQuery({ queryKey: ["devices"], queryFn: () => apiGet<Envelope<Device[]>>("/api/devices") });
  const scan = useMutation({
    mutationFn: () => apiPost("/api/anomalies/scan"),
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["overview", "/api/anomalies"] });
      toast.success(t("anom.scanDone"));
    },
    onError: (e) => toast.error(translateServerMessage(e.message, lang)),
  });

  const data = q.data?.data;
  const items = data?.items ?? [];
  const active = items.filter(isActive);
  const count = (sev: string) => active.filter((a) => a.severity === sev).length;
  const rows = view === "all" ? items : items.filter((a) => isActive(a) === (view === "active"));
  const current = items.find((a) => a.id === selected);
  const devName = (id: string) => devices.data?.data?.find((d) => d.devid === id)?.devname || id || "—";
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
          <StatCard key={s} data-testid={`anom-${s}`} label={t("anom.activeSev", { sev: t(`sev.${s}`) })} value={data ? count(s) : "–"} />
        ))}
      </div>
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
          <EmptyState icon={<ShieldCheck size={24} />} title={t(view === "active" ? "anom.emptyActive" : "anom.empty")} body={t("anom.emptyBody")} />
        ) : (
          <Table>
            <TableHeader>
              <TableRow>
                <TableHead>{t("anom.colSev")}</TableHead>
                <TableHead>{t("anom.colWhat")}</TableHead>
                <TableHead>{t("anom.observed")}</TableHead>
                <TableHead>{t("anom.last")}</TableHead>
                <TableHead>{t("common.status")}</TableHead>
              </TableRow>
            </TableHeader>
            <TableBody>
              {rows.map((a) => {
                const exp = expectedLabel(a.kind);
                const on = subject(a.kind, a.entity);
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
                        {kindTitle(a.kind, t)}
                      </button>
                      <div className="text-xs text-muted">{on ? `${on} · ${devName(a.devid)}` : devName(a.devid)}</div>
                    </TableCell>
                    <TableCell className="whitespace-nowrap">
                      <span className="num font-medium">{formatObserved(a.kind, a.observed)}</span>
                      {exp && <div className="num text-xs text-muted">{`${t(exp)}: ${formatObserved(a.kind, a.expected)}`}</div>}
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
      {current && <AnomalySheet key={current.id} item={current} device={devName(current.devid)} isAdmin={isAdmin} onClose={() => setSelected(null)} />}
    </section>
  );
}
