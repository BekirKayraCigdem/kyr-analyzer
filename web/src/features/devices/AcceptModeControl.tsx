import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPut } from "../../api/client";
import type { Device } from "../../api/types";
import { useMe } from "../../app/useMe";
import { useT } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import { useAcceptMode, useSettingsState } from "./useDevices";

export function AcceptModeControl({ devices }: { devices: Device[] }) {
  const { t, lang } = useT();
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
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.saveFailed"));
    }
  }
  function change(v: string) {
    if (v === "registered" && !devices.some((d) => d.status === "active")) return setConfirming(true);
    void save(v);
  }

  return (
    <div className="accept-mode">
      <label>
        {t("devices.accept.label")}
        <select value={mode} disabled={!isAdmin || !state.data} onChange={(e) => change(e.target.value)}>
          <option value="auto">{t("settings.def.devices.accept_mode.opt.auto")}</option>
          <option value="registered">{t("settings.def.devices.accept_mode.opt.registered")}</option>
        </select>
      </label>
      {confirming && (
        <div className="confirm-box" role="alertdialog" aria-label={t("devices.accept.confirmLabel")}>
          <p className="field-warn">{t("devices.accept.confirmText")}</p>
          <button type="button" onClick={() => void save("registered")}>
            {t("devices.accept.go")}
          </button>{" "}
          <button type="button" onClick={() => setConfirming(false)}>
            {t("common.dismiss")}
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
