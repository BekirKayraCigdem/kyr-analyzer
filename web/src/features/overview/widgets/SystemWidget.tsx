import { CATALOG } from "../layout";
import type { SystemInfo } from "../../../api/types";
import { Box } from "../../../components/Box";
import { useOverviewQuery } from "../../../components/useOverviewQuery";
import { formatCount, formatGB } from "../../../lib/format";

const nf1 = new Intl.NumberFormat("tr-TR", { minimumFractionDigits: 1, maximumFractionDigits: 1 });

export function SystemWidget({ title = CATALOG.system.name }: { title?: string }) {
  const q = useOverviewQuery<SystemInfo>("/api/system");
  const s = q.data?.data;
  const used = s ? s.tables.reduce((a, t) => a + t.on_disk, 0) : 0;
  const rows: [string, string][] = s
    ? [
        ["Disk", `${formatGB(used)} / ${s.disk_cap > 0 ? formatGB(s.disk_cap) : "hesaplanıyor…"}`],
        ["Kalan süre", `${nf1.format(Math.floor(s.days_left * 10) / 10)} gün`],
        ["Toplayıcı", s.collector_alive ? "Çalışıyor" : "Durdu"],
        ["Alınan (1 sa)", formatCount(s.last_1h?.received ?? 0)],
        ["Yazılan (1 sa)", formatCount(s.last_1h?.written ?? 0)],
        ["Süzülen (1 sa)", formatCount(s.filtered_1h ?? 0)],
        ["Reddedilen (1 sa)", formatCount(s.rejected_1h ?? 0)],
        ["GeoIP sürümü", s.geoip_version || "—"],
      ]
    : [];
  return (
    <Box title={title} testId="widget-system" isLoading={q.isLoading} error={q.error} empty={!s}>
      <dl className="stat-list">
        {rows.map(([k, v]) => (
          <div key={k} className="stat-pair">
            <dt>{k}</dt>
            <dd className={k === "Toplayıcı" && !s?.collector_alive ? "danger" : undefined}>{v}</dd>
          </div>
        ))}
      </dl>
    </Box>
  );
}
