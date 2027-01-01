import { useMemo, useState } from "react";
import { CircleCheck, CircleOff, Plus, Router, ServerCrash } from "lucide-react";
import { useNavigate } from "react-router";
import type { Device } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { useMe } from "../../app/useMe";
import { Button } from "../../components/ui/button";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { DataTableCard, TableFooter } from "../../components/ui/data-table";
import { PageHeader } from "../../components/ui/page-header";
import { StatCard } from "../../components/ui/stat-card";
import { Toolbar } from "../../components/ui/toolbar";
import { Skeleton } from "../../components/ui/skeleton";
import { EmptyState, ErrorState } from "../../components/ui/states";
import { CategoryBar } from "../../components/ui/viz/CategoryBar";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { cn } from "../../lib/cn";
import { filterToSearch } from "../../lib/filter";
import { formatCount, formatInt, formatTime } from "../../lib/format";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { useNow } from "../../lib/useNow";
import { statusOf, type DevStatus } from "../dashboard/deviceStatus";
import { BlockDialog, type BlockRequest } from "../dashboard/BlockDialog";
import { AcceptModeControl } from "./AcceptModeControl";
import { bucketActivity, hourStartOf, trackerBlocks } from "./activity";
import { DeleteDeviceDialog } from "./DeleteDeviceDialog";
import { DeviceDialog } from "./DeviceDialog";
import { DeviceTable, type TrackerSource } from "./DeviceTable";
import { UdpWarning } from "./UdpWarning";
import { UnknownSenders } from "./UnknownSenders";
import { useAcceptMode, useDeviceActivity, useDevices } from "./useDevices";

const NO_DEVICES: Device[] = [];
const DAY_MS = 86_400_000;

// Özet çubuğu: durum, etiket anahtarı ve Tailwind arka plan sınıfı (CategoryBar + gösterge aynı rengi paylaşır).
const SUMMARY: { status: DevStatus; label: TKey; bg: string }[] = [
  { status: "online", label: "dash.dev.online", bg: "bg-success" },
  { status: "silent", label: "dash.dev.silent", bg: "bg-warning" },
  { status: "blocked", label: "dash.dev.blocked", bg: "bg-danger" },
];

const SUMMARY_ICON = { online: CircleCheck, silent: CircleOff, blocked: ServerCrash } as const;

function useStatusCounts(rows: Device[], now: number) {
  return useMemo(() => {
    const c: Record<DevStatus, number> = { online: 0, silent: 0, blocked: 0 };
    for (const d of rows) c[statusOf(d, now)]++;
    return c;
  }, [rows, now]);
}

// Toplam + durum başına KPI kartları (CategoryBar göstergesi yerine).
function StatusCards({ rows, counts, loading }: { rows: Device[]; counts: Record<DevStatus, number>; loading: boolean }) {
  const { t } = useT();
  const n = (v: number) => (loading ? "–" : formatCount(v));
  return (
    <div className="grid grid-cols-2 gap-3 lg:grid-cols-4">
      <StatCard icon={Router} label={t("nav.devices")} value={n(rows.length)} />
      {SUMMARY.map((s) => (
        <StatCard key={s.status} data-status={s.status} icon={SUMMARY_ICON[s.status]} tone={s.status === "online" ? "success" : counts[s.status] > 0 ? "warning" : "neutral"} label={t(s.label)} value={n(counts[s.status])} />
      ))}
    </div>
  );
}

function StatusSummary({ rows, counts, loading }: { rows: Device[]; counts: Record<DevStatus, number>; loading: boolean }) {
  const { t } = useT();
  return (
    <Card data-testid="device-summary" className="min-w-0 overflow-hidden">
      <CardHeader>
        <CardTitle>{t("devices.sum.title")}</CardTitle>
        {rows.length > 0 && <span className="num text-xs text-muted">{t("devices.sum.total", { n: formatCount(rows.length) })}</span>}
      </CardHeader>
      <div className="grid gap-3 p-4">
        {loading ? (
          <Skeleton className="h-2 w-full" />
        ) : (
          <div role="img" aria-label={t("devices.sum.bar")}>
            <CategoryBar values={SUMMARY.map((s) => counts[s.status])} colors={SUMMARY.map((s) => s.bg)} labels={SUMMARY.map((s) => `${t(s.label)}: ${counts[s.status]}`)} />
          </div>
        )}
      </div>
    </Card>
  );
}

export function DevicesPage() {
  const { t, lang } = useT();
  const { filter } = useGlobalFilter();
  const navigate = useNavigate();
  const now = useNow(30_000);
  const devs = useDevices();
  const activity = useDeviceActivity(now);
  // Engelle / engeli kaldır: Pano ile aynı onay penceresi (cihazı ve sonucu adıyla söyler).
  const [block, setBlock] = useState<BlockRequest | null>(null);
  const { isAdmin } = useMe();
  const [dialog, setDialog] = useState<{ kind: "add" } | { kind: "edit" | "delete"; device: Device } | null>(null);
  const acceptMode = useAcceptMode();
  const rows = devs.data?.data ?? NO_DEVICES;
  const counts = useStatusCounts(rows, now);

  const endHour = hourStartOf(now);
  const buckets = useMemo(() => bucketActivity(activity.data?.data ?? [], endHour), [activity.data, endHour]);
  const tracker = useMemo<TrackerSource>(
    () => ({
      state: activity.data ? "ready" : activity.isError ? "error" : "loading",
      blocks: (d) =>
        d.key_type === "ip"
          ? []
          : trackerBlocks(d, buckets.get(d.devid), endHour, (s) => formatTime(s, 3_600_000, 2 * DAY_MS), (key, vars) => t(key, vars), formatCount),
    }),
    [activity.data, activity.isError, buckets, endHour, t],
  );

  const select = (devid: string) => {
    const p = filterToSearch(filter);
    p.delete("devid");
    p.append("devid", devid);
    navigate({ pathname: "/", search: `?${p.toString()}` });
  };

  let body;
  if (devs.error && !devs.data) body = <ErrorState message={translateServerMessage(devs.error.message, lang)} onRetry={() => void devs.refetch()} />;
  else if (devs.isLoading) {
    body = (
      <div role="status" className="grid gap-2 p-4">
        <span className="sr-only">{t("common.loading")}</span>
        {Array.from({ length: 4 }, (_, i) => (
          <Skeleton key={i} className="h-9 w-full" />
        ))}
      </div>
    );
  } else if (rows.length === 0) body = <EmptyState icon={<Router size={24} />} title={t("dev.none")} />;
  else
    body = (
      <>
        {activity.isError && !activity.data && (
          <p role="status" className="m-0 flex items-center gap-2 px-4 pb-2 text-xs text-muted">
            <span>{t("devices.track.error")}</span>
            <Button variant="ghost" size="sm" className="h-6 px-2" onClick={() => void activity.refetch()}>
              {t("common.retryShort")}
            </Button>
          </p>
        )}
        <DeviceTable
          rows={rows}
          now={now}
          onSelect={select}
          tracker={tracker}
          actions={
            isAdmin
              ? {
                  onEdit: (device) => setDialog({ kind: "edit", device }),
                  onToggleBlock: (d) => setBlock({ devices: [d], action: d.status === "blocked" ? "unblock" : "block", origin: { kind: "row", id: d.devid } }),
                  onDelete: (device) => setDialog({ kind: "delete", device }),
                }
              : undefined
          }
        />
      </>
    );

  return (
    <section className="page overview grid gap-4">
      <PageHeader icon={Router} title={t("nav.devices")} summary={devs.data ? t("devices.summary", { n: formatInt(rows.length), online: formatInt(counts.online) }) : undefined} />
      <UdpWarning devices={rows} />
      <StatusCards rows={rows} counts={counts} loading={devs.isLoading} />
      <Toolbar
        end={
          <AdminOnly>
            <Button onClick={() => setDialog({ kind: "add" })}>
              <Plus size={16} aria-hidden="true" />
              {t("devices.add")}
            </Button>
          </AdminOnly>
        }
      >
        <AcceptModeControl devices={rows} />
      </Toolbar>
      <StatusSummary rows={rows} counts={counts} loading={devs.isLoading} />
      <DataTableCard data-testid="devices">
        <CardHeader className="pb-3">
          <CardTitle>{t("nav.devices")}</CardTitle>
        </CardHeader>
        {body}
        {rows.length > 0 && <TableFooter text={t("devices.sum.total", { n: formatCount(rows.length) })} />}
      </DataTableCard>
      <UnknownSenders />
      <BlockDialog
        request={block}
        onCancel={() => setBlock(null)}
        onConfirm={() => setBlock(null)}
        returnFocus={(r) => {
          const id = r.origin.kind === "row" ? r.origin.id : "";
          document.querySelector<HTMLElement>(`[data-block-for="${CSS.escape(id)}"]`)?.focus();
        }}
      />
      {dialog?.kind === "add" && <DeviceDialog onClose={() => setDialog(null)} />}
      {dialog?.kind === "edit" && <DeviceDialog device={dialog.device} onClose={() => setDialog(null)} />}
      {dialog?.kind === "delete" && <DeleteDeviceDialog device={dialog.device} acceptMode={acceptMode} onClose={() => setDialog(null)} />}
    </section>
  );
}
