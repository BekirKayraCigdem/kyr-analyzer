import type { SystemInfo } from "../../api/types";
import { useT } from "../../i18n";
import { formatBytes, formatDateTime, formatFixed1, formatGB, formatMax1 } from "../../lib/format";

const WARN_DAYS = 7;

export function DiskStatus({ sys }: { sys: SystemInfo }) {
  const { t } = useT();
  const comp = sys.tables.reduce((a, t) => a + t.compressed, 0);
  const uncomp = sys.tables.reduce((a, t) => a + t.uncompressed, 0);
  const used = sys.tables.reduce((a, t) => a + t.on_disk, 0);
  const left = Math.floor(sys.days_left * 10) / 10;
  const capPct = sys.disk_cap > 0 ? (used / sys.disk_cap) * 100 : 0;
  const pct = formatFixed1(capPct);
  return (
    <>
      <dl className="stat-list">
        <dt>{t("disk.total")}</dt>
        <dd>{formatGB(sys.disk_total)}</dd>
        <dt>{t("disk.kyr")}</dt>
        <dd>{formatGB(used)}</dd>
        <dt>{t("disk.compression")}</dt>
        <dd>
          {formatBytes(comp)} / {formatBytes(uncomp)} ({t("disk.ratio", { n: formatFixed1(sys.ratio) })})
        </dd>
        <dt>{t("disk.oldest")}</dt>
        <dd>{sys.oldest_log > 0 ? formatDateTime(sys.oldest_log) : "—"}</dd>
        <dt>{t("disk.growth")}</dt>
        <dd>{formatBytes(sys.daily_growth)}</dd>
      </dl>
      <p data-testid="disk-cap">{t("disk.cap", { v: sys.disk_cap > 0 ? formatGB(sys.disk_cap) : t("sys.computing") })}</p>
      {sys.disk_cap > 0 && <p className={capPct >= 100 ? "danger" : undefined}>{t("disk.usage", { v: pct })}</p>}
      {sys.daily_growth > 0 && (
        <p className={sys.days_left < WARN_DAYS ? "danger" : undefined}>
          {t("disk.daysLeft", { n: formatMax1(left) })}
        </p>
      )}
    </>
  );
}
