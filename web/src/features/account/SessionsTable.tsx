import { Badge } from "../../components/ui/badge";
import { Button } from "../../components/ui/button";
import { useT } from "../../i18n";
import { formatDateTime } from "../../lib/format";
import type { AdminSessionRow, SessionRow } from "../../api/types";

const when = (iso: string) => {
  const ms = Date.parse(iso);
  return Number.isNaN(ms) ? "—" : formatDateTime(ms);
};

// Oturum tablosu: kendi listesi ve yönetici (tüm kullanıcılar) görünümü ortak kullanır.
export function SessionsTable({ rows, showUser, onRevoke, disabled }: { rows: (SessionRow | AdminSessionRow)[]; showUser?: boolean; onRevoke: (s: SessionRow) => void; disabled?: boolean }) {
  const { t } = useT();
  const th = "h-10 border-b border-border bg-surface-2 px-3 text-left text-[0.6875rem] font-semibold uppercase tracking-wider text-muted";
  return (
    <div className="overflow-x-auto">
      <table className="w-full border-collapse text-sm">
        <thead>
          <tr>
            {showUser && <th scope="col" className={th}>{t("sec.colUser")}</th>}
            <th scope="col" className={th}>{t("sec.colIp")}</th>
            <th scope="col" className={th}>{t("sec.colAgent")}</th>
            <th scope="col" className={th}>{t("sec.colCreated")}</th>
            <th scope="col" className={th}>{t("sec.colSeen")}</th>
            <th className="h-10 border-b border-border bg-surface-2">
              <span className="sr-only">{t("users.actions")}</span>
            </th>
          </tr>
        </thead>
        <tbody>
          {rows.map((s) => (
            <tr key={s.id} className="border-b border-border last:border-b-0">
              {showUser && <td className="px-3 py-2 font-medium">{"username" in s ? s.username : ""}</td>}
              <td className="num px-3 py-2">
                <span className="flex items-center gap-2">
                  {s.ip || "—"}
                  {s.current && <Badge variant="accent">{t("sec.thisDevice")}</Badge>}
                </span>
              </td>
              <td className="max-w-[16rem] truncate px-3 py-2 text-muted" title={s.user_agent}>
                {s.user_agent || "—"}
              </td>
              <td className="num px-3 py-2 text-muted">{when(s.created_at)}</td>
              <td className="num px-3 py-2 text-muted">{when(s.last_seen)}</td>
              <td className="px-3 py-1 text-right">
                <Button variant="outline" size="sm" disabled={disabled} aria-label={t("sec.revokeAria", { id: s.id })} onClick={() => onRevoke(s)}>
                  {t("sec.revoke")}
                </Button>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
    </div>
  );
}
