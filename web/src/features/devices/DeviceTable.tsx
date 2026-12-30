import { useMemo, useState } from "react";
import type { Device } from "../../api/types";
import { SortIcon, TH_CLASS } from "../../components/ui/data-table";
import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { Skeleton } from "../../components/ui/skeleton";
import { Tracker, type TrackerBlock } from "../../components/ui/viz/Tracker";
import { useT, type TKey } from "../../i18n";
import { cn } from "../../lib/cn";
import { vendorName } from "../../lib/vendor";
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
function TrackerCell({ blocks, label }: { blocks: TrackerBlock[]; label: string }) {
  return blocks.length > 0 ? <Tracker data={blocks} label={label} className="h-6 min-w-44" /> : <span className="text-muted">–</span>;
}

const TH = TH_CLASS;
const TD = "border-b border-border/60 px-3 py-3";
// Dar kartta (@lg altı) gizlenen düşük öncelikli sütunlar; ad/durum/son görülme kalır.
const LOW = "hidden @lg:table-cell";

type SortKey = "name" | "last_seen" | "logs_24h" | "bytes_24h" | "eps_1h" | "status";
const SORT: Record<SortKey, (d: Device) => string | number> = {
  name: (d) => (d.devname || d.devid).toLowerCase(),
  last_seen: (d) => d.last_seen,
  logs_24h: (d) => d.logs_24h,
  bytes_24h: (d) => d.bytes_24h,
  eps_1h: (d) => d.eps_1h,
  status: (d) => d.status,
};

export function DeviceTable({ rows, now, onSelect, actions, tracker }: { rows: Device[]; now: number; onSelect: (devid: string) => void; actions?: DeviceActions; tracker?: TrackerSource }) {
  const { t } = useT();
  const [sort, setSort] = useState<{ key: SortKey; dir: "asc" | "desc" } | null>(null);
  const sorted = useMemo(() => {
    if (!sort) return rows;
    const f = SORT[sort.key];
    const m = sort.dir === "asc" ? 1 : -1;
    return [...rows].sort((a, b) => {
      const x = f(a);
      const y = f(b);
      return (x < y ? -1 : x > y ? 1 : 0) * m;
    });
  }, [rows, sort]);
  // Tıklama: yok → artan → azalan → yok.
  const toggle = (key: SortKey) =>
    setSort((s) => (s?.key !== key ? { key, dir: "asc" } : s.dir === "asc" ? { key, dir: "desc" } : null));
  const th = (key: SortKey, label: string, extra?: string) => (
    <th className={cn(TH, extra)} aria-sort={sort?.key === key ? (sort.dir === "asc" ? "ascending" : "descending") : "none"}>
      <button
        type="button"
        onClick={() => toggle(key)}
        className={cn("inline-flex items-center gap-1 border-0 bg-transparent p-0 text-inherit font-[inherit] uppercase tracking-[inherit] shadow-none hover:bg-transparent hover:text-fg focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent", extra?.includes("text-right") && "flex-row-reverse")}
      >
        {label}
        <SortIcon dir={sort?.key === key ? sort.dir : undefined} />
      </button>
    </th>
  );
  return (
    <div className="@container overflow-x-auto">
      <table className="w-full border-collapse text-sm">
        <thead>
          <tr>
            {th("name", t("common.name"), "sticky left-0 z-[1]")}
            <th className={cn(TH, LOW)}>Devid</th>
            <th className={cn(TH, LOW)}>{t("devices.colSourceIp")}</th>
            <th className={cn(TH, LOW)}>{t("devices.colTransport")}</th>
            <th className={cn(TH, LOW)}>{t("devices.colFirstSeen")}</th>
            {th("last_seen", t("devices.colLastSeen"))}
            {th("logs_24h", t("devices.colLogs24"), cn("text-right", LOW))}
            {th("bytes_24h", t("devices.colBytes24"), cn("text-right", LOW))}
            {th("eps_1h", t("devices.colEps"), cn("text-right", LOW))}
            {th("status", t("common.status"))}
            <th className={cn(TH, LOW)}>{t("devices.colOrigin")}</th>
            {tracker && <th className={cn(TH, "min-w-48", LOW)}>{t("devices.track.col")}</th>}
            {actions && <th className={TH} />}
          </tr>
        </thead>
        <tbody>
          {sorted.map((d) => (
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
              <td className={cn(TD, "sticky left-0 z-[1] bg-surface")}>
                <strong className="font-medium">{d.devname || d.devid}</strong>
                {vendorName(d.vendor) && <span className="block text-xs text-muted">{vendorName(d.vendor)}</span>}
              </td>
              <td className={cn(TD, "mono text-xs", LOW)}>{d.devid}</td>
              <td className={cn(TD, "mono text-xs", LOW)}>{d.source_ip}</td>
              <td className={cn(TD, LOW)}>
                {d.transport}
                {d.transport === "udp" && <Badge variant="warning" className="ml-2">UDP</Badge>}
              </td>
              <td className={cn(TD, "whitespace-nowrap text-muted", LOW)} title={d.first_seen > 0 ? formatDateTime(d.first_seen) : undefined}>{formatAgo(d.first_seen, now)}</td>
              <td className={cn(TD, "whitespace-nowrap")} title={d.last_seen > 0 ? formatDateTime(d.last_seen) : undefined}>
                {formatAgo(d.last_seen, now)}
                {now - d.last_seen > SILENT_MS && <Badge variant="warning" className="ml-2">{t("devices.silent")}</Badge>}
              </td>
              <td className={cn(TD, "num text-right", LOW)}>{formatCount(d.logs_24h)}</td>
              <td className={cn(TD, "num text-right", LOW)}>{formatBytes(d.bytes_24h)}</td>
              <td className={cn(TD, "num text-right", LOW)}>{formatRate(d.eps_1h)}</td>
              <td className={TD}>
                <Badge variant={d.status === "blocked" ? "danger" : "success"}>{d.status === "blocked" ? t("devices.blocked") : t("dev.active")}</Badge>
              </td>
              <td className={cn(TD, "text-muted", LOW)}>{ORIGIN[d.origin] ? t(ORIGIN[d.origin]) : ""}</td>
              {tracker && (
                <td className={cn(TD, LOW)}>
                  {tracker.state === "ready" ? (
                    <TrackerCell blocks={tracker.blocks(d)} label={`${d.devname || d.devid}: ${t("devices.track.col")}`} />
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
                  <Button variant="ghost" size="sm" data-block-for={d.devid} onClick={() => actions.onToggleBlock(d)} className={d.status === "blocked" ? undefined : "text-danger"}>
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
