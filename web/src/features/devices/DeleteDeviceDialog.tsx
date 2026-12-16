import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiPatch } from "../../api/client";
import type { Device } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { devicePath } from "./useDevices";

export function DeleteDeviceDialog({ device, acceptMode, onClose }: { device: Device; acceptMode?: string; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [purge, setPurge] = useState(false);
  const [confirm, setConfirm] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");

  async function run(fn: () => Promise<unknown>) {
    setBusy(true);
    setError("");
    try {
      await fn();
      await qc.invalidateQueries({ queryKey: ["devices"] });
      await qc.invalidateQueries({ queryKey: ["devices-unknown"] });
      onClose();
    } catch (e) {
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.opFailed"));
      setBusy(false);
    }
  }
  const del = () =>
    run(() =>
      apiDelete(
        purge
          ? `${devicePath(device.devid)}?purge=1&confirm=${encodeURIComponent(confirm)}`
          : devicePath(device.devid),
      ),
    );
  const block = () => run(() => apiPatch(devicePath(device.devid), { status: "blocked" }));

  return (
    <Dialog open onOpenChange={(o) => !o && !busy && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("devices.deleteTitle")}</DialogTitle>
        <form
          className="grid gap-3 text-sm"
          onSubmit={(e) => {
            e.preventDefault();
            if (!purge || confirm === device.devid) void del();
          }}
        >
          <p className="m-0">
            <strong>{device.devname || device.devid}</strong> ({device.devid})
          </p>
          <label className="flex items-center gap-2">
            <input type="radio" name="purge" checked={!purge} onChange={() => setPurge(false)} className="m-0 h-4 w-4" />
            {t("devices.del.recordOnly")}
          </label>
          <label className="flex items-center gap-2">
            <input type="radio" name="purge" checked={purge} onChange={() => setPurge(true)} className="m-0 h-4 w-4" />
            {t("devices.del.all")}
          </label>
          {purge && (
            <>
              {device.key_type === "ip" && <p className="m-0 text-warning-text">{t("devices.del.ipNote")}</p>}
              <label className="grid gap-1 font-medium">
                {t("devices.del.confirmId")}
                <Input value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" />
              </label>
            </>
          )}
          {acceptMode === "auto" && (
            <p className="m-0 text-warning-text">
              {t("devices.del.reRegister")}{" "}
              <Button variant="outline" size="sm" disabled={busy} onClick={() => void block()}>
                {t("devices.block")}
              </Button>
            </p>
          )}
          {error && (
            <p role="alert" className="form-error m-0">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.dismiss")}
            </Button>
            <Button type="submit" variant="destructive" disabled={busy || (purge && confirm !== device.devid)}>
              {t("common.delete")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
