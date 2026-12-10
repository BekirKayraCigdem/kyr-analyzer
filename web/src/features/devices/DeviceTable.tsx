import type { Device } from "../../api/types";
import { formatAgo, formatBytes, formatCount, formatDateTime, formatRate } from "../../lib/format";

export const SILENT_MS = 5 * 60_000;

export type DeviceActions = {
  onEdit: (d: Device) => void;
  onToggleBlock: (d: Device) => void;
  onDelete: (d: Device) => void;
};

const ORIGIN = { auto: "Otomatik", manual: "Elle" } as const;

export function DeviceTable({ rows, now, onSelect, actions }: { rows: Device[]; now: number; onSelect: (devid: string) => void; actions?: DeviceActions }) {
  return (
    <table className="simple-table device-table">
      <thead>
        <tr>
          <th>Ad</th><th>Devid</th><th>Kaynak IP</th><th>Taşıma</th><th>İlk görülme</th><th>Son görülme</th>
          <th className="num">24 sa log</th><th className="num">24 sa bayt</th><th className="num">EPS (1 sa)</th>
          <th>Durum</th><th>Köken</th>{actions && <th />}
        </tr>
      </thead>
      <tbody>
        {rows.map((d) => (
          <tr
            key={d.devid}
            className="clickable"
            tabIndex={0}
            onClick={() => onSelect(d.devid)}
            onKeyDown={(e) => {
              if (e.key === "Enter" || e.key === " ") {
                e.preventDefault();
                onSelect(d.devid);
              }
            }}
          >
            <td><strong>{d.devname || d.devid}</strong></td>
            <td>{d.devid}</td>
            <td>{d.source_ip}</td>
            <td>
              {d.transport}
              {d.transport === "udp" && <span className="badge-warn">UDP</span>}
            </td>
            <td title={formatDateTime(d.first_seen)}>{formatAgo(d.first_seen, now)}</td>
            <td title={formatDateTime(d.last_seen)}>
              {formatAgo(d.last_seen, now)}
              {now - d.last_seen > SILENT_MS && <span className="badge-silent">sessiz</span>}
            </td>
            <td className="num">{formatCount(d.logs_24h)}</td>
            <td className="num">{formatBytes(d.bytes_24h)}</td>
            <td className="num">{formatRate(d.eps_1h)}</td>
            <td>
              <span className={d.status === "blocked" ? "badge-silent" : "badge-ok"}>{d.status === "blocked" ? "Engelli" : "Etkin"}</span>
            </td>
            <td>{ORIGIN[d.origin] ?? ""}</td>
            {actions && (
              <td className="row-actions" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                <button type="button" onClick={() => actions.onEdit(d)}>Düzenle</button>
                <button type="button" onClick={() => actions.onToggleBlock(d)}>{d.status === "blocked" ? "Engeli kaldır" : "Engelle"}</button>
                <button type="button" onClick={() => actions.onDelete(d)}>Sil</button>
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
  );
}
