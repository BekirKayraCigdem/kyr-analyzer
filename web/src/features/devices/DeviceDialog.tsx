import { useState } from "react";
import { useMutation, useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPatch, apiPost } from "../../api/client";
import type { Device } from "../../api/types";
import { Modal } from "../../components/Modal";
import { devicePath } from "./useDevices";

// Ekleme (device verilmez) ve düzenleme (yalnız ad ve not) için ortak iletişim kutusu.
export function DeviceDialog({ device, onClose }: { device?: Device; onClose: () => void }) {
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
    onError: (e) => setError(e instanceof ApiError ? e.message : "kaydedilemedi"),
  });
  return (
    <Modal title={device ? "Cihazı düzenle" : "Cihaz ekle"} onClose={onClose}>
      <form
        className="modal-form"
        onSubmit={(e) => {
          e.preventDefault();
          setError("");
          if (!device && !devid.trim() && !ip.trim()) return setError("cihaz kimliği veya kaynak IP girin");
          save.mutate();
        }}
      >
        {!device && (
          <>
            <label>
              Cihaz kimliği (devid)
              <input value={devid} onChange={(e) => setDevid(e.target.value)} autoComplete="off" />
            </label>
            <label>
              Kaynak IP
              <input value={ip} onChange={(e) => setIp(e.target.value)} autoComplete="off" />
            </label>
          </>
        )}
        <label>
          Ad
          <input value={devname} onChange={(e) => setDevname(e.target.value)} autoComplete="off" />
        </label>
        <label>
          Not
          <textarea value={note} onChange={(e) => setNote(e.target.value)} rows={3} />
        </label>
        {error && (
          <p role="alert" className="form-error">
            {error}
          </p>
        )}
        <div className="modal-actions">
          <button type="submit" disabled={save.isPending}>
            Kaydet
          </button>
          <button type="button" onClick={onClose}>
            Vazgeç
          </button>
        </div>
      </form>
    </Modal>
  );
}
