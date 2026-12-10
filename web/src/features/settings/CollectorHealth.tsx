import type { Counters, SystemInfo } from "../../api/types";
import { formatCount } from "../../lib/format";

type Row = { id: string; label: string; get: (c: Counters, filtered: number, rejected: number) => number };
const ROWS: Row[] = [
  { id: "received", label: "Alınan", get: (c) => c.received },
  { id: "written", label: "Yazılan", get: (c) => c.written },
  { id: "spooled", label: "Spool'a giden", get: (c) => c.spooled },
  { id: "dropped", label: "Düşen", get: (c) => c.dropped },
  { id: "parse_errors", label: "Ayrıştırılamayan", get: (c) => c.parse_errors },
  { id: "filtered", label: "Filtrelenen", get: (_, f) => f },
  { id: "rejected", label: "Reddedilen", get: (_, __, r) => r },
  { id: "udp", label: "UDP çekirdek düşmesi", get: (c) => c.udp_kernel_drops },
];

export function CollectorHealth({ sys }: { sys: SystemInfo }) {
  return (
    <table className="detail-table" data-testid="collector-health">
      <thead>
        <tr>
          <th scope="col">Sayaç</th>
          <th scope="col">Son 1 saat</th>
          <th scope="col">Son 24 saat</th>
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
              <th scope="row">{r.label}</th>
              {cell("1h")}
              {cell("24h")}
            </tr>
          );
        })}
      </tbody>
    </table>
  );
}
