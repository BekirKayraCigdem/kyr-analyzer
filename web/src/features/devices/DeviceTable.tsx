import type { Device } from "../../api/types";
import { useT, type TKey } from "../../i18n";
import { formatAgo, formatBytes, formatCount, formatDateTime, formatRate } from "../../lib/format";

export const SILENT_MS = 5 * 60_000;

export type DeviceActions = {
  onEdit: (d: Device) => void;
  onToggleBlock: (d: Device) => void;
  onDelete: (d: Device) => void;
};

const ORIGIN: Record<string, TKey> = { auto: "devices.origin.auto", manual: "devices.origin.manual" };

export function DeviceTable({ rows, now, onSelect, actions }: { rows: Device[]; now: number; onSelect: (devid: string) => void; actions?: DeviceActions }) {
  const { t } = useT();
  return (
    <div className="table-scroll">
<table className="simple-table device-table">
      <thead>
        <tr>
          <th>{t("common.name")}</th><th>Devid</th><th>{t("devices.colSourceIp")}</th><th>{t("devices.colTransport")}</th><th>{t("devices.colFirstSeen")}</th><th>{t("devices.colLastSeen")}</th>
          <th className="num">{t("devices.colLogs24")}</th><th className="num">{t("devices.colBytes24")}</th><th className="num">{t("devices.colEps")}</th>
          <th>{t("common.status")}</th><th>{t("devices.colOrigin")}</th>{actions && <th />}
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
              {now - d.last_seen > SILENT_MS && <span className="badge-silent">{t("devices.silent")}</span>}
            </td>
            <td className="num">{formatCount(d.logs_24h)}</td>
            <td className="num">{formatBytes(d.bytes_24h)}</td>
            <td className="num">{formatRate(d.eps_1h)}</td>
            <td>
              <span className={d.status === "blocked" ? "badge-silent" : "badge-ok"}>{d.status === "blocked" ? t("devices.blocked") : t("dev.active")}</span>
            </td>
            <td>{ORIGIN[d.origin] ? t(ORIGIN[d.origin]) : ""}</td>
            {actions && (
              <td className="row-actions" onClick={(e) => e.stopPropagation()} onKeyDown={(e) => e.stopPropagation()}>
                <button type="button" onClick={() => actions.onEdit(d)}>{t("common.edit")}</button>
                <button type="button" onClick={() => actions.onToggleBlock(d)}>{d.status === "blocked" ? t("devices.unblock") : t("devices.block")}</button>
                <button type="button" onClick={() => actions.onDelete(d)}>{t("common.delete")}</button>
              </td>
            )}
          </tr>
        ))}
      </tbody>
    </table>
</div>
  );
}
