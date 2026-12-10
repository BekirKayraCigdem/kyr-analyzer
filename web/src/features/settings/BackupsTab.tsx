import { useState } from "react";
import { useQuery, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiGet, apiPost } from "../../api/client";
import type { BackupRow } from "../../api/types";
import { formatBytes, formatDateTime } from "../../lib/format";

export function BackupsTab() {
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
      setMsg("Yedek işi başlatıldı; birkaç dakika sonra liste yenilenir.");
      void qc.invalidateQueries({ queryKey: ["backups"] });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "yedek istenemedi");
    }
  }
  const rows = list.data?.data ?? [];
  return (
    <div className="backups">
      <p>
        <button type="button" onClick={() => void create()}>
          Şimdi yedek al
        </button>{" "}
        <button type="button" onClick={() => void list.refetch()}>
          Yenile
        </button>
      </p>
      {msg && <p role="status">{msg}</p>}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      {list.isLoading && <p className="muted">Yükleniyor…</p>}
      {list.error && <p className="box-error">{list.error.message}</p>}
      {list.data && (
        <table className="simple-table">
          <thead>
            <tr>
              <th>Ad</th>
              <th>Boyut</th>
              <th>Tarih</th>
              <th>İndir</th>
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
                    İndir
                  </a>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
      <p className="muted">Geri yükleme komut satırından yapılır: docs/backup.md</p>
    </div>
  );
}
