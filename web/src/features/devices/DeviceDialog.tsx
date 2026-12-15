import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch, apiPost } from "../../api/client";
import type { Device } from "../../api/types";
import { Modal } from "../../components/Modal";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { devicePath } from "./useDevices";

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
    <Modal title={device ? t("devices.edit") : t("devices.add")} onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          setError("");
          if (!device && !devid.trim() && !ip.trim()) return setError(t("devices.dlg.needId"));
          save.mutate();
        }}
      >
        {!device && (
          <>
            <label>
              {t("devices.dlg.devid")}
              <input value={devid} onChange={(e) => setDevid(e.target.value)} autoComplete="off" />
            </label>
            <label>
              {t("devices.colSourceIp")}
              <input value={ip} onChange={(e) => setIp(e.target.value)} autoComplete="off" />
            </label>
          </>
        )}
        <label>
          {t("common.name")}
          <input value={devname} onChange={(e) => setDevname(e.target.value)} autoComplete="off" />
        </label>
        <label>
          {t("devices.dlg.note")}
          <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={3} />
        </label>
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <button type="submit" disabled={save.isPending}>
            {t("common.save")}
          </button>
          <button type="button" onClick={onClose}>
            {t("common.dismiss")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
