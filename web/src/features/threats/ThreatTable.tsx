import { Link } from "react-router";
import type { ThreatRow } from "../../api/types";
import { useT } from "../../i18n";
import { IpLink } from "../ip/IpLink";
import { isValidIp } from "../ip/useIpCard";
import { formatCount } from "../../lib/format";
import { logQueryToSearch } from "../../lib/logQuery";

// Şiddet rengi: critical/high tehlike, medium uyarı, diğerleri gri.
export function severityColor(sev: string): string {
  const s = sev.toLowerCase();
  if (s === "critical" || s === "high") return "var(--danger)";
  if (s === "medium") return "var(--warning)";
  return "var(--text-muted)";
}

// Log Gezgini bağlantısı: global parametreler korunur, type:utm alan filtresi eklenir.
// (LogsPage `type` sorgu parametresini API'ye iletmez; alan filtresi hem çalışır hem çip olarak görünür.)
// field verilmezse (imza alanı belirsiz: attack/virus/app/hostname) serbest arama q kullanılır.
export function logsLink(global: URLSearchParams, field: string | null, value: string): string {
  const filters = [{ field: "type", op: "eq" as const, value: "utm" }];
  if (field) filters.push({ field, op: "eq", value });
  const search = logQueryToSearch({ filters, q: field ? "" : value, cols: [] }, global);
  return `/logs?${search.toString()}`;
}

// field: satır tıklanınca eklenecek alan filtresi; null ise q araması.
export function ThreatTable({
  rows, field, global, label,
}: {
  rows: ThreatRow[]; field: string | null; global: URLSearchParams; label: string;
}) {
  const { t } = useT();
  return (
    <table className="simple-table">
      <thead>
        <tr><th>{label}</th><th className="num">{t("threats.events")}</th></tr>
      </thead>
      <tbody>
        {rows.map((r) => (
          <tr key={r.key}>
            <td>
              {r.key ? (
                isValidIp(r.key) ? (
                  <>
                    <IpLink ip={r.key} />{" "}
                    <Link to={logsLink(global, field, r.key)} aria-label={t("threats.logsOf", { ip: r.key })} title={t("threats.openLogs")}>{t("threats.logsLink")}</Link>
                  </>
                ) : (
                  <Link to={logsLink(global, field, r.key)}>{r.key}</Link>
                )
              ) : "—"}
            </td>
            <td className="num">{formatCount(r.logs)}</td>
          </tr>
        ))}
      </tbody>
    </table>
  );
}
