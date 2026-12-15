import { CATALOG } from "../layout";
import { Box } from "../../../components/Box";
import { formatAgo } from "../../../lib/format";
import { useNow } from "../../../lib/useNow";
import { SILENT_MS } from "../../devices/DeviceTable";
import { useDevices } from "../../devices/useDevices";

const MAX_ROWS = 5;

export function DevicesWidget({ title = CATALOG.devices.name }: { title?: string }) {
  const q = useDevices();
  const now = useNow(30_000);
  const devs = q.data?.data ?? [];
  const recent = [...devs].sort((a, b) => b.last_seen - a.last_seen).slice(0, MAX_ROWS);
  const stats: [string, number][] = [
    ["Toplam", devs.length],
    ["Etkin", devs.filter((d) => d.status !== "blocked").length],
    ["Sessiz", devs.filter((d) => now - d.last_seen > SILENT_MS).length],
    ["Engelli", devs.filter((d) => d.status === "blocked").length],
  ];
  return (
    <Box title={title} testId="widget-devices" isLoading={q.isLoading} error={q.error} empty={devs.length === 0} emptyText="Cihaz yok">
      <dl className="stat-list">
        {stats.map(([k, v]) => (
          <div key={k} className="stat-pair">
            <dt>{k}</dt>
            <dd>{v}</dd>
          </div>
        ))}
      </dl>
      <ul className="toplist">
        {recent.map((d) => (
          <li key={d.devid}>
            <span>{d.devname || d.devid}</span>
            <span className="muted">{formatAgo(d.last_seen, now)}</span>
          </li>
        ))}
      </ul>
    </Box>
  );
}
