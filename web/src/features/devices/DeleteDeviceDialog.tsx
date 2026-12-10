import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiDelete, apiPatch } from "../../api/client";
import type { Device } from "../../api/types";
import { Modal } from "../../components/Modal";
import { devicePath } from "./useDevices";

export function DeleteDeviceDialog({ device, acceptMode, onClose }: { device: Device; acceptMode?: string; onClose: () => void }) {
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
      setError(e instanceof ApiError ? e.message : "işlem başarısız");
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
    <Modal title="Cihazı sil" onClose={onClose}>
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
          Yalnız kaydı sil (geçmiş loglar kalır)
        </label>
        <label className="radio-row">
          <input type="radio" name="purge" checked={purge} onChange={() => setPurge(true)} />
          Kaydı ve tüm geçmiş verisini sil
        </label>
        {purge && (
          <>
            {device.key_type === "ip" && <p className="field-warn">Yalnız ham loglar silinir; özetlerde kaynak IP tutulmaz.</p>}
            <label>
              Onay için cihaz kimliğini yazın
              <input value={confirm} onChange={(e) => setConfirm(e.target.value)} autoComplete="off" />
            </label>
          </>
        )}
        {acceptMode === "auto" && (
          <p className="field-warn">
            Cihaz log göndermeye devam ederse yeniden kaydolur. Engellemek ister misiniz?{" "}
            <button type="button" disabled={busy} onClick={() => void block()}>
              Engelle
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
            Sil
          </button>
          <button type="button" onClick={onClose}>
            Vazgeç
          </button>
        </div>
      </form>
    </Modal>
  );
}
