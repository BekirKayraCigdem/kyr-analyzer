import { useMemo } from "react";
import { Activity, Cpu, Router, TriangleAlert, Unplug } from "lucide-react";
import { Link, useSearchParams } from "react-router";
import type { Device } from "../../api/types";
import { CopyBlock } from "../../components/CopyBlock";
import { Panel } from "../../components/Panel";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { Badge } from "../../components/ui/badge";
import { PageHeader } from "../../components/ui/page-header";
import { StatCard } from "../../components/ui/stat-card";
import { Table, TableBody, TableCell, TableHead, TableHeader, TableRow } from "../../components/ui/table";
import { SparkArea } from "../../components/ui/viz/SparkArea";
import { useT, type TKey } from "../../i18n";
import { cn } from "../../lib/cn";
import { filterToSearch } from "../../lib/filter";
import { formatAgo, formatCount, formatDateTime, formatDuration, formatInt, formatPercent } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { vendorName } from "../../lib/vendor";
import { deviceName, statusOf, type DevStatus } from "../dashboard/deviceStatus";
import { useDevices } from "../devices/useDevices";
import { CoveragePanel } from "./CoveragePanel";
import { FlowChart, SessionChart, UsageChart } from "./charts";
import { flowRows, sortDevices, usageTone, type DevicePerf, type HealthData, type PerfData } from "./health";

const STATUS: Record<DevStatus, { key: TKey; variant: "success" | "warning" | "danger" }> = {
  online: { key: "dash.dev.online", variant: "success" },
  silent: { key: "dash.dev.silent", variant: "warning" },
  blocked: { key: "dash.dev.blocked", variant: "danger" },
};
const PERF_CLI = "config system global\n    set sys-perf-log-interval 5\nend";
const NO_DEVICES: Device[] = [];

// Cihazın göndermediği değer 0 değil "–" görünür.
function Usage({ v }: { v: number | undefined }) {
  return <TableCell className={cn("num text-right", v === undefined ? "text-muted" : usageTone(v))}>{v === undefined ? "–" : formatPercent(v)}</TableCell>;
}

function NoPerf({ device }: { device: Device }) {
  const { t } = useT();
  if (device.vendor === "paloalto") return <p className="m-0 text-sm text-muted">{t("health.perf.pan")}</p>;
  if (device.vendor !== "fortinet") return <p className="m-0 text-sm text-muted">{t("health.perf.none")}</p>;
  return (
    <div className="grid gap-3 text-sm">
      <p className="m-0 text-muted">{t("health.perf.fgt")}</p>
      <CopyBlock text={PERF_CLI} label={t("health.perf")} />
    </div>
  );
}

function Detail({ device, health, perf, perfQ, now, logsHref }: { device: Device; health: HealthData; perf: DevicePerf | undefined; perfQ: { step: number; loading: boolean; error: Error | null; retry: () => void }; now: number; logsHref: string }) {
  const { t } = useT();
  const h = health.devices[device.devid];
  const range = { from: health.from, to: Math.min(health.to, now) };
  if (!h) return null;
  return (
    <section aria-label={t("health.detail", { name: deviceName(device) })} data-testid="health-detail" className="grid gap-4 lg:grid-cols-2">
      <Panel
        title={t("health.flow", { name: deviceName(device) })}
        description={t("health.flow.desc")}
        testId="health-flow"
        className="lg:col-span-2"
        aside={<Link to={logsHref} className="text-sm">{t("dash.dev.showLogs")}</Link>}
      >
        <FlowChart rows={flowRows(h, health, now)} gaps={h.gaps} range={range} step={health.step} label={t("health.flow", { name: deviceName(device) })} />
      </Panel>
      <CoveragePanel device={device} now={now} />
      <Panel title={t("health.perf")} testId="health-perf" isLoading={perfQ.loading} error={perfQ.error} onRetry={perfQ.retry} description={perf?.boot ? t("health.boot", { time: formatDateTime(perf.boot) }) : undefined}>
        {perf ? (
          <div className="grid gap-4">
            <UsageChart perf={perf} step={perfQ.step} range={range} />
            <SessionChart perf={perf} step={perfQ.step} range={range} />
          </div>
        ) : (
          <NoPerf device={device} />
        )}
      </Panel>
      <Panel title={t("health.gaps")} testId="health-gaps" description={t("health.gaps.desc", { n: formatDuration(health.min_gap) })} empty={h.gaps.length === 0} emptyText={device.status === "blocked" ? t("health.gaps.blocked") : t("health.gaps.none")} bodyClassName="p-0 pt-3">
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("health.gap.from")}</TableHead>
              <TableHead>{t("health.gap.to")}</TableHead>
              <TableHead className="text-right">{t("health.gap.len")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {h.gaps.map((g) => (
              <TableRow key={g.from}>
                <TableCell className="num">{formatDateTime(g.from)}</TableCell>
                <TableCell className="num">{g.open ? <Badge variant="warning">{t("health.gap.open")}</Badge> : formatDateTime(g.to)}</TableCell>
                <TableCell className="num text-right">{formatDuration(g.to - g.from)}</TableCell>
              </TableRow>
            ))}
          </TableBody>
        </Table>
        {h.gap_count > h.gaps.length && <p className="m-0 px-4 py-3 text-xs text-muted">{t("health.gaps.more", { n: formatInt(h.gaps.length), total: formatInt(h.gap_count) })}</p>}
      </Panel>
    </section>
  );
}

export function HealthPage() {
  const { t } = useT();
  const now = useNow(30_000);
  const { filter } = useGlobalFilter();
  const [params, setParams] = useSearchParams();
  const devs = useDevices();
  const q = useOverviewQuery<HealthData>("/api/device-health");
  const p = useOverviewQuery<PerfData>("/api/device-perf");
  const health = q.data?.data;
  const perf = p.data?.data?.devices;
  const all = devs.data?.data ?? NO_DEVICES;
  const rows = useMemo(
    () => sortDevices(all.filter((d) => filter.devids.length === 0 || filter.devids.includes(d.devid)), health?.devices),
    [all, filter.devids, health],
  );
  const selected = rows.find((d) => d.devid === params.get("dev")) ?? rows[0];
  const select = (devid: string) =>
    setParams((prev) => {
      const n = new URLSearchParams(prev);
      n.set("dev", devid);
      return n;
    });
  const logs = (devid: string) => {
    const s = filterToSearch(filter);
    s.delete("devid");
    s.append("devid", devid);
    return `/logs?${s.toString()}`;
  };

  const active = rows.filter((d) => d.status !== "blocked");
  const online = active.filter((d) => statusOf(d, now) === "online").length;
  const broken = rows.filter((d) => (health?.devices[d.devid]?.gap_count ?? 0) > 0).length;
  const errors = rows.reduce((n, d) => n + (health?.devices[d.devid]?.errors ?? 0), 0);
  const top = rows.filter((d) => perf?.[d.devid]).sort((a, b) => perf![b.devid].cpu - perf![a.devid].cpu)[0];
  const n = (v: number) => (health ? formatInt(v) : "–");

  return (
    <section className="page grid gap-4">
      <PageHeader icon={Activity} title={t("nav.health")} summary={t("health.summary")} />
      <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
        <StatCard icon={Router} tone={devs.data && online < active.length ? "warning" : "success"} label={t("dash.dev.online")} value={devs.data ? `${formatInt(online)} / ${formatInt(active.length)}` : "–"} />
        <StatCard icon={Unplug} tone={broken ? "warning" : "success"} label={t("health.kpi.gaps")} value={n(broken)} />
        <StatCard icon={Cpu} label={top ? t("health.kpi.cpuOf", { name: deviceName(top) }) : t("health.kpi.cpu")} value={top ? formatPercent(perf![top.devid].cpu) : "–"} />
        <StatCard icon={TriangleAlert} tone={errors ? "warning" : "success"} label={t("health.kpi.errors")} value={n(errors)} />
      </div>
      <Panel
        title={t("nav.devices")}
        description={t("health.table.desc")}
        testId="health-devices"
        isLoading={devs.isLoading || q.isLoading}
        error={(devs.data ? null : devs.error) ?? (q.data ? null : q.error)}
        onRetry={() => void Promise.all([devs.refetch(), q.refetch()])}
        empty={rows.length === 0}
        emptyText={t("dev.none")}
        bodyClassName="overflow-x-auto p-0 pt-3"
      >
        <Table>
          <TableHeader>
            <TableRow>
              <TableHead>{t("health.col.device")}</TableHead>
              <TableHead>{t("health.col.status")}</TableHead>
              <TableHead>{t("dash.dev.colLast")}</TableHead>
              <TableHead>{t("health.col.flow")}</TableHead>
              <TableHead className="text-right">{t("health.col.silent")}</TableHead>
              <TableHead className="text-right">{t("health.cpu")}</TableHead>
              <TableHead className="text-right">{t("health.mem")}</TableHead>
              <TableHead className="text-right">{t("health.sessions")}</TableHead>
              <TableHead className="text-right">{t("health.col.uptime")}</TableHead>
            </TableRow>
          </TableHeader>
          <TableBody>
            {rows.map((d) => {
              const h = health?.devices[d.devid];
              const pf = perf?.[d.devid];
              const st = STATUS[statusOf(d, now)];
              const on = d.devid === selected?.devid;
              return (
                <TableRow key={d.devid} data-testid="health-row" className={cn("cursor-pointer", on && "bg-surface-2")} onClick={() => select(d.devid)}>
                  <TableCell>
                    <button type="button" aria-pressed={on} className="grid gap-0.5 border-0 bg-transparent p-0 text-left text-sm font-medium text-fg shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent">
                      {deviceName(d)}
                      {vendorName(d.vendor) && <span className="text-xs font-normal text-muted">{vendorName(d.vendor)}</span>}
                    </button>
                  </TableCell>
                  <TableCell><Badge variant={st.variant}>{t(st.key)}</Badge></TableCell>
                  <TableCell className="num whitespace-nowrap text-muted">{formatAgo(d.last_seen, now)}</TableCell>
                  <TableCell className="w-40 min-w-32">
                    {h && h.points.length > 1 ? <SparkArea data={flowRows(h, health!, now).map((r) => r.logs)} height={28} aria-label={t("health.flow", { name: deviceName(d) })} /> : <span className="text-muted">–</span>}
                  </TableCell>
                  <TableCell className={cn("num whitespace-nowrap text-right", h?.silent ? "text-warning-text" : "text-muted")}>
                    {h?.silent ? t("health.silentOf", { time: formatDuration(h.silent), n: formatInt(h.gap_count) }) : "–"}
                  </TableCell>
                  <Usage v={pf?.cpu} />
                  <Usage v={pf?.mem} />
                  <TableCell className={cn("num text-right", !pf && "text-muted")}>{pf ? formatCount(pf.sessions) : "–"}</TableCell>
                  <TableCell className={cn("num whitespace-nowrap text-right", !pf?.boot && "text-muted")}>{pf?.boot ? formatDuration(now - pf.boot) : "–"}</TableCell>
                </TableRow>
              );
            })}
          </TableBody>
        </Table>
      </Panel>
      {selected && health && (
        <Detail
          key={selected.devid}
          device={selected}
          health={health}
          perf={perf?.[selected.devid]}
          perfQ={{ step: p.data?.data?.step ?? 0, loading: p.isLoading, error: p.data ? null : p.error, retry: () => void p.refetch() }}
          now={now}
          logsHref={logs(selected.devid)}
        />
      )}
    </section>
  );
}
