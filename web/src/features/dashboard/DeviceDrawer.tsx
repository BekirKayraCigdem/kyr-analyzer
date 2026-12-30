import { useMemo } from "react";
import { useQuery } from "@tanstack/react-query";
import { Area, AreaChart, ResponsiveContainer, Tooltip as RTooltip, XAxis, YAxis } from "recharts";
import { Link } from "react-router";
import { apiGet } from "../../api/client";
import type { Device, Envelope, SeriesPoint } from "../../api/types";
import { Badge } from "../../components/ui/badge";
import { Button, buttonVariants } from "../../components/ui/button";
import { Sheet, SheetContent, SheetDescription, SheetTitle } from "../../components/ui/sheet";
import { EmptyState, ErrorState, LoadingState } from "../../components/ui/states";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { filterToSearch } from "../../lib/filter";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { formatAgo, formatBytes, formatCount, formatTick, formatDateTime, formatInt, formatRate, formatTime } from "../../lib/format";
import { buildSeries } from "../../lib/series";
import { vendorName } from "../../lib/vendor";
import { deviceName, statusOf, type DevStatus } from "./deviceStatus";

const STATUS_KEY: Record<DevStatus, TKey> = { online: "dash.dev.online", silent: "dash.dev.silent", blocked: "dash.dev.blocked" };
const STATUS_VARIANT = { online: "success", silent: "warning", blocked: "danger" } as const;
const DAY = 86_400_000;

function Field({ label, children, mono }: { label: string; children: React.ReactNode; mono?: boolean }) {
  return (
    <div className="grid gap-0.5">
      <dt className="text-xs text-muted">{label}</dt>
      <dd className={mono ? "mono m-0 break-all text-sm" : "num m-0 text-sm"}>{children || "–"}</dd>
    </div>
  );
}

function Traffic({ devid }: { devid: string }) {
  const { t, lang } = useT();
  const now = Math.floor(Date.now() / 60_000) * 60_000;
  const params = new URLSearchParams({ from: String(now - DAY), to: String(now), devid });
  const q = useQuery({
    queryKey: ["dash-device-traffic", devid],
    queryFn: () => apiGet<Envelope<SeriesPoint[]>>("/api/stats/timeseries", params),
    retry: false,
  });
  const points = q.data?.data;
  const meta = q.data?.meta;
  const rows = useMemo(() => {
    if (!points) return [];
    const { times, series } = buildSeries(points, meta);
    return times.map((tt, i) => ({ t: tt, logs: series.reduce((a, s) => a + s.data[i], 0) }));
  }, [points, meta]);

  if (q.error) return <ErrorState message={`${t("dash.drawer.trafficError")}: ${translateServerMessage(q.error.message, lang)}`} onRetry={() => void q.refetch()} />;
  if (q.isLoading) return <LoadingState rows={3} />;
  if (!points || points.length === 0) return <EmptyState title={t("dash.drawer.trafficEmpty")} />;
  return (
    <div role="img" aria-label={t("dash.drawer.traffic")} className="h-32 w-full text-xs" data-testid="drawer-traffic">
      <ResponsiveContainer width="100%" height="100%" initialDimension={{ width: 400, height: 128 }}>
        <AreaChart data={rows} margin={{ top: 4, right: 4, bottom: 0, left: 0 }}>
          <XAxis dataKey="t" type="number" scale="time" domain={["dataMin", "dataMax"]} tickFormatter={(v: number) => formatTime(v, meta?.step)} stroke="var(--text-muted)" tickLine={false} axisLine={false} minTickGap={32} />
          <YAxis stroke="var(--text-muted)" tickLine={false} axisLine={false} width={56} tickFormatter={(v: number) => formatTick(v)} />
          <RTooltip
            isAnimationActive={false}
            cursor={{ stroke: "var(--border)" }}
            labelFormatter={(v) => formatDateTime(Number(v))}
            formatter={(v) => [formatInt(Number(v)), t("dash.drawer.logsSeries")]}
            contentStyle={{ background: "var(--surface-2)", border: "1px solid var(--border)", borderRadius: 8, fontSize: 12 }}
          />
          <Area type="monotone" dataKey="logs" stroke="var(--accent)" fill="var(--accent)" fillOpacity={0.12} strokeWidth={1.5} dot={false} isAnimationActive={false} />
        </AreaChart>
      </ResponsiveContainer>
    </div>
  );
}

// Sağdan kayan ayrıntı çekmecesi; Esc kapatır, odak satıra döner.
export function DeviceDrawer({
  device,
  now,
  onClose,
  onRestoreFocus,
  onBlock,
  logsHref,
}: {
  device: Device | undefined;
  now: number;
  onClose: () => void;
  onRestoreFocus: () => void;
  onBlock?: (d: Device) => void;
  logsHref: (devid: string) => string;
}) {
  const { t } = useT();
  const { filter } = useGlobalFilter();
  const d = device;
  const s = d ? statusOf(d, now) : undefined;
  return (
    <Sheet open={!!d} onOpenChange={(o) => !o && onClose()}>
      <SheetContent
        onCloseAutoFocus={(e) => {
          e.preventDefault();
          onRestoreFocus();
        }}
      >
        {d && s && (
          <>
            <div className="grid gap-1 pr-8">
              <SheetTitle className="break-words">{deviceName(d)}</SheetTitle>
              <SheetDescription>{t("dash.drawer.desc")}</SheetDescription>
              <div className="mt-1">
                <Badge variant={STATUS_VARIANT[s]}>{t(STATUS_KEY[s])}</Badge>
              </div>
            </div>
            <dl className="m-0 grid grid-cols-2 gap-x-4 gap-y-3 border-y border-border py-4">
              <Field label={t("dash.dev.colDevid")} mono>{d.devid}</Field>
              <Field label={t("devices.vendor")}>{vendorName(d.vendor)}</Field>
              <Field label={t("devices.colSourceIp")} mono>{d.source_ip}</Field>
              <Field label={t("devices.colTransport")}>{d.transport.toUpperCase()}</Field>
              <Field label={t("devices.colOrigin")}>{d.origin === "manual" ? t("devices.origin.manual") : t("devices.origin.auto")}</Field>
              <Field label={t("devices.colFirstSeen")}>{d.first_seen > 0 ? formatDateTime(d.first_seen) : t("ago.never")}</Field>
              <Field label={t("dash.dev.colLast")}>{d.last_seen > 0 ? `${formatDateTime(d.last_seen)} · ${formatAgo(d.last_seen, now)}` : t("ago.never")}</Field>
              <Field label={t("dash.drawer.logs24")}>{formatCount(d.logs_24h)}</Field>
              <Field label={t("dash.drawer.bytes24")}>{formatBytes(d.bytes_24h)}</Field>
              <Field label={t("devices.colEps")}>{formatRate(d.eps_1h)}</Field>
              {d.note && <Field label={t("dash.drawer.note")}>{d.note}</Field>}
            </dl>
            <section className="grid gap-2" aria-label={t("dash.drawer.traffic")}>
              <h4 className="m-0 text-xs font-medium text-muted">{t("dash.drawer.traffic")}</h4>
              <Traffic devid={d.devid} />
            </section>
            <div className="mt-auto flex flex-wrap gap-2 pt-2">
              <Link to={logsHref(d.devid)} className={buttonVariants({ variant: "outline" })} onClick={onClose}>
                {t("dash.dev.showLogs")}
              </Link>
              <Link to={{ pathname: "/devices", search: filterToSearch(filter).toString() }} className={buttonVariants({ variant: "ghost" })} onClick={onClose}>
                {t("dash.drawer.allDevices")}
              </Link>
              {onBlock && (
                <Button data-drawer-block variant={d.status === "blocked" ? "default" : "destructive"} className="ml-auto" onClick={() => onBlock(d)}>
                  {d.status === "blocked" ? t("devices.unblock") : t("devices.block")}
                </Button>
              )}
            </div>
          </>
        )}
      </SheetContent>
    </Sheet>
  );
}
