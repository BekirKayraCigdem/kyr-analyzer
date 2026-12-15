import { useT } from "../../../i18n";
import type { SystemInfo } from "../../../api/types";
import { Box } from "../../../components/Box";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount, formatFixed1, formatGB } from "../../../lib/format";

export function SystemWidget({ title }: { title?: string }) {
  const { t } = useT();
  const q = useOverviewQuery<SystemInfo>("/api/system");
  const s = q.data?.data;
  const used = s ? s.tables.reduce((a, tb) => a + tb.on_disk, 0) : 0;
  const rows: [string, string, boolean?][] = s
    ? [
        [t("sys.disk"), `${formatGB(used)} / ${s.disk_cap > 0 ? formatGB(s.disk_cap) : t("sys.computing")}`],
        [t("sys.daysLeft"), t("sys.days", { n: formatFixed1(Math.floor(s.days_left * 10) / 10) })],
        [t("sys.collector"), s.collector_alive ? t("sys.running") : t("sys.stopped"), !s.collector_alive],
        [t("sys.received"), formatCount(s.last_1h?.received ?? 0)],
        [t("sys.written"), formatCount(s.last_1h?.written ?? 0)],
        [t("sys.filtered"), formatCount(s.filtered_1h ?? 0)],
        [t("sys.rejected"), formatCount(s.rejected_1h ?? 0)],
        [t("sys.geoip"), s.geoip_version || "—"],
      ]
    : [];
  return (
    <Box title={title ?? t("ov.cat.system")} testId="widget-system" isLoading={q.isLoading} error={q.error} empty={!s}>
      <dl className="stat-list">
        {rows.map(([k, v, danger]) => (
          <div key={k} className="stat-pair">
            <dt>{k}</dt>
            <dd className={danger ? "danger" : undefined}>{v}</dd>
          </div>
        ))}
      </dl>
    </Box>
  );
}
