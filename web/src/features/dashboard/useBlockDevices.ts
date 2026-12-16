import { useCallback } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch } from "../../api/client";
import type { Device } from "../../api/types";
import { toast } from "../../components/ui/toaster";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { devicePath } from "../devices/useDevices";
import { deviceName } from "./deviceStatus";

type DevicesCache = { data: Device[] };
type Status = "active" | "blocked";

// Engelleme / engeli kaldırma: önbellek anında güncellenir (iyimser), hata olursa yalnız
// başarısız cihazlar eski durumuna döner. Başarıda 5 sn "Geri al" içeren bildirim çıkar.
export function useBlockDevices() {
  const qc = useQueryClient();
  const { t, lang } = useT();

  const setStatus = useCallback(
    (updates: Map<string, Status>) =>
      qc.setQueryData<DevicesCache>(["devices"], (old) =>
        old ? { ...old, data: old.data.map((d) => (updates.has(d.devid) ? { ...d, status: updates.get(d.devid)! } : d)) } : old,
      ),
    [qc],
  );

  const run = useCallback(
    async (devices: Device[], status: Status, isUndo = false): Promise<void> => {
      if (devices.length === 0) return;
      await qc.cancelQueries({ queryKey: ["devices"] });
      setStatus(new Map(devices.map((d) => [d.devid, status])));
      const results = await Promise.allSettled(devices.map((d) => apiPatch(devicePath(d.devid), { status })));
      const failed: Device[] = [];
      const done: Device[] = [];
      let firstError: unknown;
      results.forEach((r, i) => {
        if (r.status === "rejected") {
          failed.push(devices[i]);
          firstError ??= r.reason;
        } else done.push(devices[i]);
      });
      if (failed.length > 0) {
        setStatus(new Map(failed.map((d) => [d.devid, status === "blocked" ? "active" : "blocked"] as [string, Status])));
        const msg = firstError instanceof ApiError ? translateServerMessage(firstError.message, lang) : t("common.opFailed");
        toast.error(t("dash.toast.fail", { msg }));
      }
      if (done.length > 0) {
        const blocked = status === "blocked";
        if (isUndo) {
          toast(t("dash.toast.undone"), { duration: 5000 });
        } else {
          const message =
            done.length === 1
              ? t(blocked ? "dash.toast.blocked" : "dash.toast.unblocked", { name: deviceName(done[0]) })
              : t(blocked ? "dash.toast.blockedN" : "dash.toast.unblockedN", { n: done.length });
          // Geri al: ters PATCH; başarılı olanlar eski durumuna döner.
          toast(message, {
            duration: 5000,
            action: { label: t("dash.toast.undo"), onClick: () => void run(done, blocked ? "active" : "blocked", true) },
          });
        }
      }
      await qc.invalidateQueries({ queryKey: ["devices"] });
    },
    [qc, setStatus, t, lang],
  );

  return run;
}
