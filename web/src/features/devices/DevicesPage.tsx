import { useMemo, useState } from "react";
import { Router } from "lucide-react";
import { PageTitle } from "../../components/PageTitle";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch } from "../../api/client";
import { AdminOnly } from "../../app/AdminOnly";
import { useMe } from "../../app/useMe";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { useNavigate } from "react-router";
import type { Device, SeriesPoint } from "../../api/types";
import { Box } from "../../components/Box";
import type { ChartColors } from "../../components/Chart";
import { Chart } from "../../components/Chart";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import { filterToSearch } from "../../lib/filter";
import { formatTime } from "../../lib/format";
import { useNow } from "../../lib/useNow";
import { useGlobalFilter } from "../../lib/useGlobalFilter";
import { buildSeries } from "../overview/EventsChart";
import { AcceptModeControl } from "./AcceptModeControl";
import { DeleteDeviceDialog } from "./DeleteDeviceDialog";
import { DeviceDialog } from "./DeviceDialog";
import { DeviceTable } from "./DeviceTable";
import { UnknownSenders } from "./UnknownSenders";
import { UdpWarning } from "./UdpWarning";
import { devicePath, useAcceptMode, useDevices } from "./useDevices";

const NO_POINTS: SeriesPoint[] = [];
const NO_DEVICES: Device[] = [];

export function DevicesPage() {
  const { t, lang } = useT();
  const { filter } = useGlobalFilter();
  const navigate = useNavigate();
  const now = useNow(30_000);
  const devs = useDevices();
  const qc = useQueryClient();
  const { isAdmin } = useMe();
  const [dialog, setDialog] = useState<{ kind: "add" } | { kind: "edit" | "delete"; device: Device } | null>(null);
  const [actionError, setActionError] = useState("");
  const acceptMode = useAcceptMode();
  const rows = devs.data?.data ?? NO_DEVICES;

  const ts = useOverviewQuery<SeriesPoint[]>("/api/stats/timeseries", { group: "devid" });
  const points = ts.data?.data ?? NO_POINTS;
  const meta = ts.data?.meta;
  const step = meta?.step;
  const span = meta ? meta.to - meta.from : undefined;
  const names = useMemo(() => new Map(rows.map((d) => [d.devid, d.devname || d.devid])), [rows]);
  const option = useMemo(() => {
    const { times, series } = buildSeries(points, meta);
    return (c: ChartColors) => ({
      animation: false,
      grid: { left: 48, right: 16, top: 32, bottom: 28 },
      legend: { top: 0, textStyle: { color: c.muted } },
      tooltip: { trigger: "axis" },
      xAxis: {
        type: "category",
        data: times.map((t) => formatTime(t, step, span)),
        axisLabel: { color: c.muted },
        axisLine: { lineStyle: { color: c.border } },
      },
      yAxis: { type: "value", axisLabel: { color: c.muted }, splitLine: { lineStyle: { color: c.border } } },
      series: series.map((s) => ({ ...s, name: names.get(s.name) ?? s.name, type: "line", showSymbol: false, lineStyle: { width: 1.5 } })),
    });
  }, [points, meta, step, span, names, lang]);

  const select = (devid: string) => {
    const p = filterToSearch(filter);
    p.delete("devid");
    p.append("devid", devid);
    navigate({ pathname: "/", search: `?${p.toString()}` });
  };

  const toggleBlock = async (d: Device) => {
    setActionError("");
    try {
      await apiPatch(devicePath(d.devid), { status: d.status === "blocked" ? "active" : "blocked" });
      await qc.invalidateQueries({ queryKey: ["devices"] });
    } catch (e) {
      setActionError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed"));
    }
  };

  return (
    <section className="page overview">
      <PageTitle icon={Router}>{t("nav.devices")}</PageTitle>
      <UdpWarning devices={rows} />
      <div className="devices-toolbar">
        <AcceptModeControl devices={rows} />
        <AdminOnly>
          <button type="button" onClick={() => setDialog({ kind: "add" })}>
            {t("devices.add")}
          </button>
        </AdminOnly>
      </div>
      {actionError && (
        <p role="alert" className="form-error">
          {actionError}
        </p>
      )}
      <Box title={t("nav.devices")} testId="devices" isLoading={devs.isLoading} error={devs.error} empty={rows.length === 0} emptyText={t("dev.none")}>
        <DeviceTable
          rows={rows}
          now={now}
          onSelect={select}
          actions={isAdmin ? { onEdit: (device) => setDialog({ kind: "edit", device }), onToggleBlock: (d) => void toggleBlock(d), onDelete: (device) => setDialog({ kind: "delete", device }) } : undefined}
        />
      </Box>
      <UnknownSenders />
      <Box title={t("devices.eventsPer")} testId="device-series" isLoading={ts.isLoading} error={ts.error} empty={points.length === 0}>
        <Chart option={option} />
      </Box>
      {dialog?.kind === "add" && <DeviceDialog onClose={() => setDialog(null)} />}
      {dialog?.kind === "edit" && <DeviceDialog device={dialog.device} onClose={() => setDialog(null)} />}
      {dialog?.kind === "delete" && <DeleteDeviceDialog device={dialog.device} acceptMode={acceptMode} onClose={() => setDialog(null)} />}
    </section>
  );
}
