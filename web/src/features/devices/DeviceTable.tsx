import type { Device } from "../../api/types";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Skeleton } from "../../components/ui/skeleton";
import { Tracker, type TrackerBlock } from "../../components/ui/viz/Tracker";
import { useT, type TKey } from "../../i18n";
import { cn } from "../../lib/cn";
import { formatAgo, formatBytes, formatCount, formatDateTime, formatRate } from "../../lib/format";

export const SILENT_MS = 5 * 60_000;

export type DeviceActions = {
  onEdit: (d: Device) => void;
  onToggleBlock: (d: Device) => void;
  onDelete: (d: Device) => void;
};

const ORIGIN: Record<string, TKey> = { auto: "devices.origin.auto", manual: "devices.origin.manual" };

export type TrackerSource = { state: "loading" | "error" | "ready"; blocks: (d: Device) => TrackerBlock[] };

// Boş dizi: cihazın günlük kaydı devid ile eşleşmez (IP anahtarlı kayıt); çizgi yerine tire.
function TrackerCell({ blocks }: { blocks: TrackerBlock[] }) {
  return blocks.length > 0 ? <Tracker data={blocks} className="h-6 min-w-44" /> : <span className="text-muted">–</span>;
}

const TH = "whitespace-nowrap border-b border-border px-3 py-2 text-left text-xs font-medium text-muted";
const TD = "border-b border-border px-3 py-2";

export function DeviceTable({ rows, now, onSelect, actions, tracker }: { rows: Device[]; now: number; onSelect: (devid: string) => void; actions?: DeviceActions; tracker?: TrackerSource }) {
  const { t } = useT();
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-sm">
        <thead>
          <tr>
            <th className={TH}>{t("common.name")}</th>
            <th className={TH}>Devid</th>
            <th className={TH}>{t("devices.colSourceIp")}</th>
            <th className={TH}>{t("devices.colTransport")}</th>
            <th className={TH}>{t("devices.colFirstSeen")}</th>
            <th className={TH}>{t("devices.colLastSeen")}</th>
            <th className={cn(TH, "text-right")}>{t("devices.colLogs24")}</th>
            <th className={cn(TH, "text-right")}>{t("devices.colBytes24")}</th>
            <th className={cn(TH, "text-right")}>{t("devices.colEps")}</th>
            <th className={TH}>{t("common.status")}</th>
            <th className={TH}>{t("devices.colOrigin")}</th>
            {tracker && <th className={cn(TH, "min-w-48")}>{t("devices.track.col")}</th>}
            {actions && <th className={TH} />}
          </tr>
        </thead>
        <tbody>
          {rows.map((d) => (
            <tr
              key={d.devid}
              className="cursor-pointer transition-colors duration-150 hover:bg-surface-2 focus-visible:bg-surface-2 focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent"
              tabIndex={0}
              onClick={() => onSelect(d.devid)}
              onKeyDown={(e) => {
                if (e.target !== e.currentTarget) return;
                if (e.key === "Enter" || e.key === " ") {
                  e.preventDefault();
                  onSelect(d.devid);
                }
              }}
            >
              <td className={TD}><strong className="font-medium">{d.devname || d.devid}</strong></td>
              <td className={cn(TD, "mono text-xs")}>{d.devid}</td>
              <td className={cn(TD, "mono text-xs")}>{d.source_ip}</td>
              <td className={TD}>
                {d.transport}
                {d.transport === "udp" && <span className="badge-warn">UDP</span>}
              </td>
              <td className={cn(TD, "whitespace-nowrap text-muted")} title={formatDateTime(d.first_seen)}>{formatAgo(d.first_seen, now)}</td>
              <td className={cn(TD, "whitespace-nowrap")} title={formatDateTime(d.last_seen)}>
                {formatAgo(d.last_seen, now)}
                {now - d.last_seen > SILENT_MS && <Badge variant="warning" className="ml-2">{t("devices.silent")}</Badge>}
              </td>
              <td className={cn(TD, "num text-right")}>{formatCount(d.logs_24h)}</td>
              <td className={cn(TD, "num text-right")}>{formatBytes(d.bytes_24h)}</td>
              <td className={cn(TD, "num text-right")}>{formatRate(d.eps_1h)}</td>
              <td className={TD}>
                <Badge variant={d.status === "blocked" ? "danger" : "success"}>{d.status === "blocked" ? t("devices.blocked") : t("dev.active")}</Badge>
              </td>
              <td className={cn(TD, "text-muted")}>{ORIGIN[d.origin] ? t(ORIGIN[d.origin]) : ""}</td>
              {tracker && (
                <td className={TD}>
                  {tracker.state === "ready" ? (
                    <TrackerCell blocks={tracker.blocks(d)} />
                  ) : tracker.state === "loading" ? (
                    <Skeleton className="h-6 min-w-44" />
                  ) : (
                    <span className="text-muted">–</span>
                  )}
                </td>
              )}
              {actions && (
                <td className={cn(TD, "whitespace-nowrap text-right")} onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                  <Button variant="ghost" size="sm" onClick={() => actions.onEdit(d)}>{t("common.edit")}</Button>
                  <Button variant="ghost" size="sm" onClick={() => actions.onToggleBlock(d)} className={d.status === "blocked" ? undefined : "text-danger"}>
                    {d.status === "blocked" ? t("devices.unblock") : t("devices.block")}
                  </Button>
                  <Button variant="ghost" size="sm" onClick={() => actions.onDelete(d)}>{t("common.delete")}</Button>
                </td>
              )}
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
