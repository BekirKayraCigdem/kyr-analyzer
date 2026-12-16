import { useState, type ReactNode } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch, apiPost } from "../../api/client";
import type { UnknownSender } from "../../api/types";
import { AdminOnly } from "../../app/AdminOnly";
import { AlertTriangle } from "lucide-react";
import { Button } from "../../components/ui/button";
import { Card, CardHeader, CardTitle } from "../../components/ui/card";
import { Skeleton } from "../../components/ui/skeleton";
import { ErrorState } from "../../components/ui/states";
import { cn } from "../../lib/cn";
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

  const TH = "whitespace-nowrap border-b border-border px-3 py-2 text-left text-xs font-medium text-muted";
  const TD = "border-b border-border px-3 py-2";
  let body: ReactNode;
  if (q.error && !q.data) body = <ErrorState message={translateServerMessage(q.error.message, lang)} onRetry={() => void q.refetch()} />;
  else if (q.isLoading) {
    body = (
      <div role="status" className="grid gap-2 p-4">
        <span className="sr-only">{t("common.loading")}</span>
        <Skeleton className="h-8 w-full" />
      </div>
    );
  } else if (rows.length === 0) body = <p className="m-0 px-4 pb-4 text-sm text-muted">{t("devices.unk.empty")}</p>;
  else {
    body = (
      <>
        {error && (
          <p role="alert" className="form-error mx-4">
            {error}
          </p>
        )}
        <div className="overflow-x-auto">
          <table className="w-full border-collapse text-sm">
            <thead>
              <tr>
                <th className={TH}>{t("devices.colSourceIp")}</th>
                <th className={TH}>Devid</th>
                <th className={TH}>{t("common.name")}</th>
                <th className={cn(TH, "text-right")}>{t("devices.unk.colLog")}</th>
                <th className={TH}>{t("devices.colFirstSeen")}</th>
                <th className={TH}>{t("devices.colLastSeen")}</th>
                <th className={TH}>{t("devices.unk.colSample")}</th>
                <AdminOnly>
                  <th className={TH} />
                </AdminOnly>
              </tr>
            </thead>
            <tbody>
              {rows.map((u) => (
                <tr key={`${u.source_ip}|${u.devid}`}>
                  <td className={cn(TD, "mono text-xs")}>{u.source_ip}</td>
                  <td className={cn(TD, "mono text-xs")}>{u.devid}</td>
                  <td className={TD}>{u.devname}</td>
                  <td className={cn(TD, "num text-right")}>{formatCount(u.count)}</td>
                  <td className={cn(TD, "whitespace-nowrap text-muted")}>{formatDateTime(u.first_seen)}</td>
                  <td className={cn(TD, "whitespace-nowrap text-muted")}>{formatDateTime(u.last_seen)}</td>
                  <td className={cn(TD, "mono max-w-xs truncate text-xs text-muted")} title={u.sample}>{u.sample}</td>
                  <AdminOnly>
                    <td className={cn(TD, "whitespace-nowrap text-right")}>
                      <Button variant="outline" size="sm" onClick={() => void add(u, false)}>
                        {t("common.add")}
                      </Button>{" "}
                      <Button variant="ghost" size="sm" className="text-danger" onClick={() => void add(u, true)}>
                        {t("devices.block")}
                      </Button>
                    </td>
                  </AdminOnly>
                </tr>
              ))}
            </tbody>
          </table>
        </div>
      </>
    );
  }

  // Kayıtsız gönderici varsa kart dikkat çeker (uyarı renkli kenar); yoksa sönük kalır.
  const attention = rows.length > 0;
  return (
    <Card data-testid="unknown-senders" className={cn("min-w-0 overflow-hidden", attention && "border-warning/60")}>
      <CardHeader className="pb-3">
        <CardTitle className={cn("flex items-center gap-2", attention && "text-fg")}>
          {attention && <AlertTriangle size={16} aria-hidden="true" className="text-warning" />}
          {t("devices.unk.title")}
        </CardTitle>
        {attention && <span className="num text-xs text-muted">{rows.length}</span>}
      </CardHeader>
      {body}
    </Card>
  );
}
