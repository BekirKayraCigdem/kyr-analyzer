import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch, apiPost } from "../../api/client";
import type { UnknownSender } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { Box } from "../../components/Box";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { formatCount, formatDateTime } from "../../lib/format";
import { devicePath, useUnknownSenders } from "./useDevices";

const keyOf = (u: UnknownSender) => u.devid || u.source_ip;

export function UnknownSenders() {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const q = useUnknownSenders();
  const rows = q.data?.data ?? [];
  const [error, setError] = useState("");

  function fail(who: string, blocked: boolean, e: unknown) {
    const msg = e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed");
    setError(t(blocked ? "devices.unk.blockFail" : "devices.unk.addFail", { who, msg }));
  }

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
          fail(who, blocked, e2);
        }
      } else {
        fail(who, blocked, e);
      }
    }
    await qc.invalidateQueries({ queryKey: ["devices"] });
    await qc.invalidateQueries({ queryKey: ["devices-unknown"] });
  }

  return (
    <Box title={t("devices.unk.title")} testId="unknown-senders" isLoading={q.isLoading} error={q.error} empty={rows.length === 0} emptyText={t("devices.unk.empty")}>
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
      <div className="table-scroll">
<table className="simple-table">
        <thead>
          <tr>
            <th>{t("devices.colSourceIp")}</th><th>Devid</th><th>{t("common.name")}</th><th className="num">{t("devices.unk.colLog")}</th><th>{t("devices.colFirstSeen")}</th><th>{t("devices.colLastSeen")}</th><th>{t("devices.unk.colSample")}</th>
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
                    {t("common.add")}
                  </button>
                  <button type="button" onClick={() => void add(u, true)}>
                    {t("devices.block")}
                  </button>
                </td>
              </AdminOnly>
            </tr>
          ))}
        </tbody>
      </table>
</div>
    </Box>
  );
}
