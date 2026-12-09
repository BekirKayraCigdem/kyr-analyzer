import { useMemo } from "react";
import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { apiGet } from "../../api/client";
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
import { DeviceTable } from "./DeviceTable";

const NO_POINTS: SeriesPoint[] = [];
const NO_DEVICES: Device[] = [];

export function DevicesPage() {
  const { filter } = useGlobalFilter();
  const navigate = useNavigate();
  const now = useNow(30_000);
  // Cihaz listesi küresel filtreden bağımsızdır; aralık ne olursa olsun 60 sn'de bir yenilenir.
  const devs = useQuery({
    queryKey: ["devices"],
    queryFn: () => apiGet<{ data: Device[] }>("/api/devices"),
    refetchInterval: 60_000,
    placeholderData: keepPreviousData,
    retry: false,
  });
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
  }, [points, meta, step, span, names]);

  const select = (devid: string) => {
    const p = filterToSearch(filter);
    p.delete("devid");
    p.append("devid", devid);
    navigate({ pathname: "/", search: `?${p.toString()}` });
  };

  return (
    <section className="page overview">
      <h2>Cihazlar</h2>
      <Box title="Cihazlar" testId="devices" isLoading={devs.isLoading} error={devs.error} empty={rows.length === 0} emptyText="Cihaz yok">
        <DeviceTable rows={rows} now={now} onSelect={select} />
      </Box>
      <Box title="Cihaz başına olaylar" testId="device-series" isLoading={ts.isLoading} error={ts.error} empty={points.length === 0}>
        <Chart option={option} />
      </Box>
    </section>
  );
}
