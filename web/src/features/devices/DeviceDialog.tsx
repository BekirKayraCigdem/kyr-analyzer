import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch, apiPost } from "../../api/client";
import type { Device } from "../../api/types";
import { Button } from "../../components/ui/button";
import { Dialog, DialogContent, DialogDescription, DialogFooter, DialogTitle } from "../../components/ui/dialog";
import { Input } from "../../components/ui/input";
import { Textarea } from "../../components/ui/textarea";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { devicePath } from "./useDevices";

const LABEL = "grid gap-1 text-sm font-medium";

// Ekleme (device verilmez) ve düzenleme (yalnız ad ve not) için ortak iletişim kutusu.
export function DeviceDialog({ device, onClose }: { device?: Device; onClose: () => void }) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [devid, setDevid] = useState("");
  const [ip, setIp] = useState("");
  const [devname, setDevname] = useState(device?.devname ?? "");
  const [note, setNote] = useState(device?.note ?? "");
  const [error, setError] = useState("");
  const save = useMutation({
    mutationFn: async () => {
      if (device) return apiPatch(devicePath(device.devid), { devname, note });
      const body: Record<string, string> = { devname, note };
      if (devid.trim()) body.devid = devid.trim();
      if (ip.trim()) body.source_ip = ip.trim();
      return apiPost("/api/devices", body);
    },
    onSuccess: async () => {
      await qc.invalidateQueries({ queryKey: ["devices"] });
      await qc.invalidateQueries({ queryKey: ["devices-unknown"] });
      onClose();
    },
    onError: (e) => setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.saveFailed")),
  });
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{device ? t("devices.edit") : t("devices.add")}</DialogTitle>
        <form
          className="grid gap-3"
          onSubmit={(e) => {
            e.preventDefault();
            setError("");
            if (!device && !devid.trim() && !ip.trim()) return setError(t("devices.dlg.needId"));
            save.mutate();
          }}
        >
          {!device && (
            <>
              <label className={LABEL}>
                {t("devices.dlg.devid")}
                <Input value={devid} onChange={(e) => setDevid(e.target.value)} autoComplete="off" aria-describedby="devid-hint" />
              </label>
              <p id="devid-hint" className="-mt-2 mb-0 text-xs text-muted">{t("devices.dlg.devidHint")}</p>
              <label className={LABEL}>
                {t("devices.colSourceIp")}
                <Input value={ip} onChange={(e) => setIp(e.target.value)} autoComplete="off" />
              </label>
            </>
          )}
          <label className={LABEL}>
            {t("common.name")}
            <Input value={devname} onChange={(e) => setDevname(e.target.value)} autoComplete="off" />
          </label>
          <label className={LABEL}>
            {t("devices.dlg.note")}
            <Textarea value={note} onChange={(e) => setNote(e.target.value)} rows={3} />
          </label>
          {error && (
            <p role="alert" className="form-error m-0">
              {error}
            </p>
          )}
          <DialogFooter>
            <Button variant="outline" onClick={onClose}>
              {t("common.dismiss")}
            </Button>
            <Button type="submit" disabled={save.isPending}>
              {t("common.save")}
            </Button>
          </DialogFooter>
        </form>
      </DialogContent>
    </Dialog>
  );
}
