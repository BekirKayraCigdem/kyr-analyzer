import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPut } from "../../api/client";
import type { Device } from "../../api/types";
import { useMe } from "../../app/useMe";
import { useAcceptMode, useSettingsState } from "./useDevices";

export function AcceptModeControl({ devices }: { devices: Device[] }) {
  const qc = useQueryClient();
  const { isAdmin } = useMe();
  const [confirming, setConfirming] = useState(false);
  const [error, setError] = useState("");
  const state = useSettingsState();
  const mode = useAcceptMode();

  async function save(v: string) {
    setError("");
    setConfirming(false);
    try {
      await apiPut("/api/settings", { "devices.accept_mode": v });
      await qc.invalidateQueries({ queryKey: ["settings"] });
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "kaydedilemedi");
    }
  }
  function change(v: string) {
    if (v === "registered" && !devices.some((d) => d.status === "active")) return setConfirming(true);
    void save(v);
  }

  return (
    <div className="accept-mode">
      <label>
        Kabul modu
        <select value={mode} disabled={!isAdmin || !state.data} onChange={(e) => change(e.target.value)}>
          <option value="auto">Herkesi kabul et</option>
          <option value="registered">Yalnız kayıtlı cihazlar</option>
        </select>
      </label>
      {confirming && (
        <div className="confirm-box" role="alertdialog" aria-label="Kabul modu onayı">
          <p className="field-warn">Kayıtlı cihaz yok; tüm loglar reddedilecek. Devam edilsin mi?</p>
          <button type="button" onClick={() => void save("registered")}>
            Devam
          </button>{" "}
          <button type="button" onClick={() => setConfirming(false)}>
            Vazgeç
          </button>
        </div>
      )}
      {error && (
        <p role="alert" className="form-error">
          {error}
        </p>
      )}
    </div>
  );
}
