import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch, apiPost } from "../../api/client";
import type { UnknownSender } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { Box } from "../../components/Box";
import { formatCount, formatDateTime } from "../../lib/format";
import { devicePath, useUnknownSenders } from "./useDevices";

const keyOf = (u: UnknownSender) => u.devid || u.source_ip;

export function UnknownSenders() {
  const qc = useQueryClient();
  const q = useUnknownSenders();
  const rows = q.data?.data ?? [];
  const [error, setError] = useState("");

  async function add(u: UnknownSender, blocked: boolean) {
    setError("");
    const who = keyOf(u);
    const base = u.devid ? { devid: u.devid, devname: u.devname } : { source_ip: u.source_ip, devname: u.devname };
    try {
      await apiPost("/api/devices", blocked ? { ...base, status: "blocked" } : base);
    } catch (e) {
      if (e instanceof ApiError && e.status === 409) {
        // Zaten kayıtlı: Engelle kaydı engeller; Ekle (ör. auto modunda listede görünen
        // engelli cihaz) engeli kaldırır.
        try {
          await apiPatch(devicePath(u.devid || `ip:${u.source_ip}`), { status: blocked ? "blocked" : "active" });
        } catch (e2) {
          setError(`${who} ${blocked ? "engellenemedi" : "eklenemedi"}: ${e2 instanceof ApiError ? e2.message : "işlem başarısız"}`);
        }
      } else {
        setError(`${who} ${blocked ? "engellenemedi" : "eklenemedi"}: ${e instanceof ApiError ? e.message : "işlem başarısız"}`);
      }
    }
    await qc.invalidateQueries({ queryKey: ["devices"] });
    await qc.invalidateQueries({ queryKey: ["devices-unknown"] });
  }

  return (
    <Box title="Kayıtsız göndericiler" testId="unknown-senders" isLoading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText="Kayıtsız gönderici yok">
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      <table className="simple-table">
        <thead>
          <tr>
            <th>Kaynak IP</th><th>Devid</th><th>Ad</th><th className="num">Log</th><th>İlk görülme</th><th>Son görülme</th><th>Örnek</th>
            <AdminOnly>
              <th />
            </AdminOnly>
          </tr>
        </thead>
        <tbody>
          {rows.map((u) => (
            <tr key={`${u.source_ip}|${u.devid}`}>
              <td>{u.source_ip}</td>
              <td>{u.devid}</td>
              <td>{u.devname}</td>
              <td className="num">{formatCount(u.count)}</td>
              <td>{formatDateTime(u.first_seen)}</td>
              <td>{formatDateTime(u.last_seen)}</td>
              <td className="sample">{u.sample}</td>
              <AdminOnly>
                <td className="row-actions">
                  <button type="button" onClick={() => void add(u, false)}>
                    Ekle
                  </button>
                  <button type="button" onClick={() => void add(u, true)}>
                    Engelle
                  </button>
                </td>
              </AdminOnly>
            </tr>
          ))}
        </tbody>
      </table>
    </Box>
  );
}
