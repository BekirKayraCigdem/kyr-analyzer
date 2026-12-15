import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiPost } from "../../api/client";
import type { BackupRow } from "../../api/types";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatBytes, formatDateTime } from "../../lib/format";

export function BackupsTab() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [msg, setMsg] = useState("");
  const [error, setError] = useState("");
  const list = useQuery({
    queryKey: ["backups"],
    queryFn: () => apiGet<{ data: BackupRow[] | null }>("/api/backups"),
    retry: false,
  });
  async function create() {
    setMsg("");
    setError("");
    try {
      await apiPost("/api/backups");
      setMsg(t("backup.started"));
      void qc.invalidateQueries({ queryKey: ["backups"] });
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("backup.failed"));
    }
  }
  const rows = list.data?.data ?? [];
  return (
    <div className="backups">
      <p>
        <button type="button" onClick={() => void create()}>
          {t("backup.now")}
        </button>{" "}
        <button type="button" onClick={() => void list.refetch()}>
          {t("common.refresh")}
        </button>
      </p>
      {msg && <p role="status">{msg}</p>}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {list.isLoading && <p className="muted">{t("common.loading")}</p>}
      {list.error && <p className="box-error">{translateServerMessage(list.error.message, lang)}</p>}
      {list.data && (
        <table className="simple-table">
          <thead>
            <tr>
              <th>{t("common.name")}</th>
              <th>{t("backup.size")}</th>
              <th>{t("backup.date")}</th>
              <th>{t("common.download")}</th>
            </tr>
          </thead>
          <tbody>
            {rows.map((b) => (
              <tr key={b.name}>
                <td>{b.name}</td>
                <td>{formatBytes(b.size)}</td>
                <td>{formatDateTime(Date.parse(b.created))}</td>
                <td>
                  <a href={`/api/backups/${encodeURIComponent(b.name)}`} download>
                    {t("common.download")}
                  </a>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <p className="muted">{t("backup.restoreNote")}</p>
    </div>
  );
}
