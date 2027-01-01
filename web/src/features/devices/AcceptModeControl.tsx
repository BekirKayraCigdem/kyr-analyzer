import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPut } from "../../api/client";
import type { Device } from "../../api/types";
import { Button } from "../../components/ui/button";
import { fieldClass } from "../../components/ui/input";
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
    <div className="grid gap-2">
      <label className="flex items-center gap-2 text-sm text-muted">
        <span className="whitespace-nowrap">{t("devices.accept.label")}</span>
        <select className={`${fieldClass} w-auto text-fg`} value={mode} disabled={!isAdmin || !state.data} onChange={(e) => change(e.target.value)}>
          <option value="auto">{t("settings.def.devices.accept_mode.opt.auto")}</option>
          <option value="registered">{t("settings.def.devices.accept_mode.opt.registered")}</option>
        </select>
      </label>
      {confirming && (
        <div className="flex flex-wrap items-center gap-2 rounded-control border border-warning/60 bg-warning/10 p-3" role="alertdialog" aria-label={t("devices.accept.confirmLabel")}>
          <p className="m-0 flex-1 text-sm text-warning-text">{t("devices.accept.confirmText")}</p>
          <Button size="sm" onClick={() => void save("registered")}>
            {t("devices.accept.go")}
          </Button>
          <Button variant="outline" size="sm" onClick={() => setConfirming(false)}>
            {t("common.dismiss")}
          </Button>
        </div>
      )}
      {error && (
        <p role="alert" className="form-error m-0">
          {error}
        </p>
      )}
    </div>
  );
}
