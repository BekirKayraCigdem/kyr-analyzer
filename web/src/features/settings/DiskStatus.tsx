import type { SystemInfo } from "../../api/types";
import { formatBytes, formatDateTime, formatGB } from "../../lib/format";

const WARN_DAYS = 7;

export function DiskStatus({ sys }: { sys: SystemInfo }) {
  const comp = sys.tables.reduce((a, t) => a + t.compressed, 0);
  const uncomp = sys.tables.reduce((a, t) => a + t.uncompressed, 0);
  const used = sys.tables.reduce((a, t) => a + t.on_disk, 0);
  const left = Math.floor(sys.days_left * 10) / 10;
  return (
    <>
      <dl className="stat-list">
        <dt>Toplam disk</dt>
        <dd>{formatGB(sys.disk_total)}</dd>
        <dt>Kyr kullanımı</dt>
        <dd>{formatGB(used)}</dd>
        <dt>Sıkıştırılmış / sıkıştırılmamış</dt>
        <dd>
          {formatBytes(comp)} / {formatBytes(uncomp)} (oran {sys.ratio.toFixed(1)}×)
        </dd>
        <dt>En eski log</dt>
        <dd>{sys.oldest_log > 0 ? formatDateTime(sys.oldest_log) : "—"}</dd>
        <dt>Günlük büyüme</dt>
        <dd>{formatBytes(sys.daily_growth)}</dd>
      </dl>
      {sys.daily_growth > 0 && (
        <p className={sys.days_left < WARN_DAYS ? "danger" : undefined}>
          Bu hızla yaklaşık {left} gün yeter.
        </p>
      )}
    </>
  );
}
