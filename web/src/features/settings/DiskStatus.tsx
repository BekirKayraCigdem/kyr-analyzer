import type { SystemInfo } from "../../api/types";
import { ProgressCircle } from "../../components/ui/viz/ProgressCircle";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { formatBytes, formatDateTime, formatFixed1, formatGB, formatInt, formatMax1 } from "../../lib/format";

const WARN_DAYS = 7;

export function DiskStatus({ sys }: { sys: SystemInfo }) {
  const { t } = useT();
  const comp = sys.tables.reduce((a, t) => a + t.compressed, 0);
  const uncomp = sys.tables.reduce((a, t) => a + t.uncompressed, 0);
  const used = sys.tables.reduce((a, t) => a + t.on_disk, 0);
  const left = Math.floor(sys.days_left * 10) / 10;
  const capPct = sys.disk_cap > 0 ? (used / sys.disk_cap) * 100 : 0;
  const pct = formatFixed1(capPct);
  const rows: [string, string][] = [
    [t("disk.total"), formatGB(sys.disk_total)],
    [t("disk.kyr"), formatGB(used)],
    [t("disk.compression"), `${formatBytes(comp)} / ${formatBytes(uncomp)} (${t("disk.ratio", { n: formatFixed1(sys.ratio) })})`],
    [t("disk.oldest"), sys.oldest_log > 0 ? formatDateTime(sys.oldest_log) : "—"],
    [t("disk.growth"), formatBytes(sys.daily_growth)],
  ];
  return (
    <div className="flex flex-wrap items-start gap-6">
      {sys.disk_cap > 0 && (
        <ProgressCircle value={Math.min(100, capPct)} size={96} color={capPct >= 100 ? "var(--danger)" : "var(--accent)"} aria-label={t("disk.usage", { v: pct })}>
          <span className="num text-sm font-semibold">%{pct}</span>
        </ProgressCircle>
      )}
      <div className="grid min-w-0 flex-1 gap-3" style={{ minWidth: 240 }}>
        <dl className="stat-list m-0 grid grid-cols-[max-content_1fr] gap-x-6 gap-y-1.5 text-sm">
          {rows.map(([k, v]) => (
            <div key={k} className="contents">
              <dt className="text-muted">{k}</dt>
              <dd className="m-0 num">{v}</dd>
            </div>
          ))}
        </dl>
        <div className="grid gap-1 text-sm">
          <p data-testid="disk-cap" className="m-0">
            {t("disk.cap", { v: sys.disk_cap > 0 ? formatGB(sys.disk_cap) : t("sys.computing") })}
          </p>
          {sys.disk_cap > 0 && <p className={cn("m-0", capPct >= 100 && "danger font-semibold text-danger-text")}>{t("disk.usage", { v: pct })}</p>}
          {sys.daily_growth > 0 && (
            <p className={cn("m-0", sys.days_left < WARN_DAYS && "danger font-semibold text-danger-text")}>
              {sys.days_left > 3650 ? t("disk.daysPlenty") : t("disk.daysLeft", { n: left >= 30 ? formatInt(Math.floor(left)) : formatMax1(left) })}
            </p>
          )}
        </div>
      </div>
    </div>
  );
}
