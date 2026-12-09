import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPut } from "../../api/client";
import type { SettingsSchema, SettingsState } from "../../api/types";
import { FieldControl } from "./FieldControl";

// Uygulama kancası olmayan ayarlar için "uygulanıyor" rozeti çıkmaz.
const NO_HOOK = new Set(["profile", "retention.disk_cap_gb"]);
// Go json.Marshal <, > ve & işaretlerini kaçışlar; metin yerine ayrıştırılmış değer karşılaştırılır.
function appliedMatches(applied: string | undefined, value: unknown): boolean {
  if (applied === undefined) return false;
  try {
    return same(JSON.parse(applied), value);
  } catch {
    return false;
  }
}
const same = (a: unknown, b: unknown) => JSON.stringify(a) === JSON.stringify(b);

export function SettingsForm({ schema, state }: { schema: SettingsSchema; state: SettingsState }) {
  const qc = useQueryClient();
  const [edits, setEdits] = useState<Record<string, unknown>>({});
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);

  const cur = (k: string) => (k in edits ? edits[k] : state.values[k]);
  const changed = () => Object.keys(edits).filter((k) => !same(edits[k], state.values[k]));
  const set = (k: string, v: unknown) => {
    setSaved(false);
    setEdits((e) => ({ ...e, [k]: v }));
  };

  const pickProfile = (p: string) => {
    setSaved(false);
    const preset = schema.presets[p] ?? {};
    setEdits((e) => ({ ...e, profile: p, ...preset }));
  };

  const save = async () => {
    const keys = changed();
    setError("");
    const body: Record<string, unknown> = {};
    for (const k of keys) {
      const def = schema.defs.find((d) => d.key === k);
      if (def?.kind === "int" && typeof edits[k] !== "number") return setError(`${def.label}: sayı girin`);
      if (k === "retention.disk_cap_gb" && (edits[k] as number) < 1) return setError(`${def?.label}: en az 1 olmalı`);
      body[k] = edits[k];
    }
    if (keys.length === 0) return;
    setBusy(true);
    try {
      await apiPut("/api/settings", body);
      setSaved(true);
      await qc.invalidateQueries({ queryKey: ["settings"] });
      setEdits({});
    } catch (e) {
      setSaved(false);
      setError(e instanceof ApiError ? e.message : "kaydedilemedi");
    } finally {
      setBusy(false);
    }
  };

  const applying = (k: string) => !NO_HOOK.has(k) && !appliedMatches(state.applied[k], state.values[k]);
  const field = (d: SettingsSchema["defs"][number]) => (
    <FieldControl key={d.key} def={d} value={cur(d.key)} onChange={(v) => set(d.key, v)} applying={applying(d.key)} />
  );
  const profileDef = schema.defs.find((d) => d.key === "profile");
  const basic = schema.defs.filter((d) => !d.advanced && d.key !== "profile");
  const advanced = schema.defs.filter((d) => d.advanced);

  return (
    <form
      className="settings-form"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      {error && (
        <p className="form-error" role="alert">
          {error}
        </p>
      )}
      {saved && <p className="muted">Kaydedildi, uygulanıyor…</p>}
      {profileDef && (
        <div className="field" data-key="profile">
          <span className="field-label">{profileDef.label}</span>
          <div className="profile-buttons">
            {profileDef.enum.map((o) => (
              <button key={o.value} type="button" aria-pressed={cur("profile") === o.value} onClick={() => pickProfile(o.value)}>
                {o.label}
              </button>
            ))}
          </div>
        </div>
      )}
      {basic.map(field)}
      <details>
        <summary>Gelişmiş</summary>
        {advanced.map(field)}
      </details>
      <button type="submit" disabled={busy}>
        Kaydet
      </button>
    </form>
  );
}
