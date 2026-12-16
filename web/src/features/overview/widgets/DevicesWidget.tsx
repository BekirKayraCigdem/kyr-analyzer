import { useT } from "../../../i18n";
import { Panel } from "../../../components/Panel";
import { cn } from "../../../lib/cn";
import { formatAgo } from "../../../lib/format";
import { useNow } from "../../../lib/useNow";
import { SILENT_MS } from "../../devices/DeviceTable";
import { useDevices } from "../../devices/useDevices";
import { StatList } from "../StatList";

const MAX_ROWS = 5;

export function DevicesWidget({ title }: { title?: string }) {
  const { t } = useT();
  const q = useDevices();
  const now = useNow(30_000);
  const devs = q.data?.data ?? [];
  const recent = [...devs].sort((a, b) => b.last_seen - a.last_seen).slice(0, MAX_ROWS);
  const stats: [string, number][] = [
    [t("dev.total"), devs.length],
    [t("dev.active"), devs.filter((d) => d.status !== "blocked").length],
    [t("dev.silent"), devs.filter((d) => now - d.last_seen > SILENT_MS).length],
    [t("dev.blocked"), devs.filter((d) => d.status === "blocked").length],
  ];
  return (
    <Panel title={title ?? t("ov.cat.devices")} testId="widget-devices" isLoading={q.isLoading} error={q.error} onRetry={() => void q.refetch()} empty={devs.length === 0} emptyText={t("dev.none")}>
      <div className="grid gap-4">
        <StatList rows={stats} />
        <ul className="toplist m-0 grid list-none gap-1.5 p-0 text-sm">
          {recent.map((d) => (
            <li key={d.devid} className="flex items-center justify-between gap-3">
              <span className="flex min-w-0 items-center gap-2">
                <span
                  aria-hidden="true"
                  className={cn("h-2 w-2 shrink-0 rounded-full", d.status === "blocked" ? "bg-danger" : now - d.last_seen > SILENT_MS ? "bg-warning" : "bg-success")}
                />
                <span className="truncate">{d.devname || d.devid}</span>
              </span>
              <span className="num shrink-0 text-xs text-muted">{formatAgo(d.last_seen, now)}</span>
            </li>
          ))}
        </ul>
      </div>
    </Panel>
  );
}
