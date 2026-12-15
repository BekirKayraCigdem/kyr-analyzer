import type { Counters, SystemInfo } from "../../api/types";
import { useT, type TKey } from "../../i18n";
import { formatCount } from "../../lib/format";

type Row = { id: string; label: TKey; get: (c: Counters, filtered: number, rejected: number) => number };
const ROWS: Row[] = [
  { id: "received", label: "collector.row.received", get: (c) => c.received },
  { id: "written", label: "collector.row.written", get: (c) => c.written },
  { id: "spooled", label: "collector.row.spooled", get: (c) => c.spooled },
  { id: "dropped", label: "collector.row.dropped", get: (c) => c.dropped },
  { id: "parse_errors", label: "collector.row.parse_errors", get: (c) => c.parse_errors },
  { id: "filtered", label: "collector.row.filtered", get: (_, f) => f },
  { id: "rejected", label: "collector.row.rejected", get: (_, __, r) => r },
  { id: "udp", label: "collector.row.udp", get: (c) => c.udp_kernel_drops },
];

export function CollectorHealth({ sys }: { sys: SystemInfo }) {
  const { t } = useT();
  return (
    <table className="detail-table" data-testid="collector-health">
      <thead>
        <tr>
          <th scope="col">{t("collector.counter")}</th>
          <th scope="col">{t("collector.last1h")}</th>
          <th scope="col">{t("collector.last24h")}</th>
        </tr>
      </thead>
      <tbody>
        {ROWS.map((r) => {
          const cell = (period: "1h" | "24h") => {
            const h = period === "1h";
            const n = r.get(h ? sys.last_1h : sys.last_24h, h ? sys.filtered_1h : sys.filtered_24h, h ? sys.rejected_1h : sys.rejected_24h);
            return (
              <td data-testid={`${r.id}-${period}`} className={r.id === "dropped" && n > 0 ? "danger" : undefined}>
                {formatCount(n)}
              </td>
            );
          };
          return (
            <tr key={r.id}>
              <th scope="row">{t(r.label)}</th>
              {cell("1h")}
              {cell("24h")}
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
