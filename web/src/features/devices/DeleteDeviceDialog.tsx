import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiPatch } from "../../api/client";
import type { Device } from "../../api/types";
import { Modal } from "../../components/Modal";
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
    <Modal title={t("devices.deleteTitle")} onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          if (!purge || confirm === device.devid) void del();
        }}
      >
        <p>
          <strong>{device.devname || device.devid}</strong> ({device.devid})
        </p>
        <label className="radio-row">
          <input type="radio" name="purge" checked={!purge} onChange={() => setPurge(false)} />
          {t("devices.del.recordOnly")}
        </label>
        <label className="radio-row">
          <input type="radio" name="purge" checked={purge} onChange={() => setPurge(true)} />
          {t("devices.del.all")}
        </label>
        {purge && (
          <>
            {device.key_type === "ip" && <p className="field-warn">{t("devices.del.ipNote")}</p>}
            <label>
              {t("devices.del.confirmId")}
              <input value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" />
            </label>
          </>
        )}
        {acceptMode === "auto" && (
          <p className="field-warn">
            {t("devices.del.reRegister")}{" "}
            <button type="button" disabled={busy} onClick={() => void block()}>
              {t("devices.block")}
            </button>
          </p>
        )}
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <button type="submit" disabled={busy || (purge && confirm !== device.devid)}>
            {t("common.delete")}
          </button>
          <button type="button" onClick={onClose}>
            {t("common.dismiss")}
          </button>
        </div>
      </form>
    </Modal>
  );
}
