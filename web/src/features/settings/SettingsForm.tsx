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

// consequences kaydedilecek değişikliklerin veri silen sonuçlarını Türkçe listeler.
// used: kyr'in diskteki baytı (bilinmiyorsa disk sınırı karşılaştırması yapılmaz).
export function consequences(body: Record<string, unknown>, old: Record<string, unknown>, used?: number): string[] {
  const out: string[] = [];
  const num = (v: unknown) => (typeof v === "number" ? v : NaN);
  const cap = num(body["retention.disk_cap_gb"]);
  if (used !== undefined && cap * 1e9 < used) {
    out.push("Disk sınırı mevcut kullanımın altında: en eski günler ~5 dk içinde silinir.");
  }
  const raw = num(body["retention.raw_days"]);
  const oldRaw = num(old["retention.raw_days"]);
  if (raw > 0 && (oldRaw === 0 || raw < oldRaw)) out.push(`${raw} günden eski ham loglar silinir.`);
  const lowered = (k: string, what: string) => {
    const v = num(body[k]);
    if (v < num(old[k])) out.push(`${v} günden eski ${what} silinir.`);
  };
  lowered("retention.minute_days", "dakika özetleri");
  lowered("retention.hour_days", "saat özetleri");
  if (body["ingest.store_raw"] === false && old["ingest.store_raw"] !== false) out.push("Yeni loglarda ham mesaj saklanmaz.");
  return out;
}

const DEVICE_PAGE_KEYS = new Set(["devices.accept_mode"]);

const PROFILE_RAW_WARN = "Bu profil ham mesaj saklamayı kapatır: yeni loglarda ham mesaj saklanmaz.";

type Props = { schema: SettingsSchema; state: SettingsState; used?: number; readOnly?: boolean };

export function SettingsForm({ schema, state, used, readOnly = false }: Props) {
  const qc = useQueryClient();
  const [edits, setEdits] = useState<Record<string, unknown>>({});
  const [error, setError] = useState("");
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  // Onay bekleyen kayıt: veri silen değişikliklerde PUT kullanıcı onaylayana dek gönderilmez.
  const [pending, setPending] = useState<{ body: Record<string, unknown>; msgs: string[] } | null>(null);

  const cur = (k: string) => (k in edits ? edits[k] : state.values[k]);
  const changed = () => Object.keys(edits).filter((k) => !same(edits[k], state.values[k]));
  const set = (k: string, v: unknown) => {
    setSaved(false);
    setPending(null);
    setEdits((e) => ({ ...e, [k]: v }));
  };

  const pickProfile = (p: string) => {
    setSaved(false);
    setPending(null);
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
    const msgs = consequences(body, state.values, used);
    if (msgs.length > 0) return setPending({ body, msgs });
    await put(body);
  };

  const put = async (body: Record<string, unknown>) => {
    setPending(null);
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
  // Seçilen profil ham mesajı kapatıyorsa uyarı katlı "Gelişmiş" bölümünde kalmaz.
  const profileOffRaw =
    "profile" in edits &&
    schema.presets[String(edits.profile)]?.["ingest.store_raw"] === false &&
    cur("ingest.store_raw") === false &&
    state.values["ingest.store_raw"] !== false;
  // Kabul modu yalnız Cihazlar sayfasında değiştirilir: kayıtlı cihaz yokken "yalnız kayıtlı"
  // moduna geçiş orada onay ister (§4 kendini kilitleme); genel form bu onayı bilmez.
  const formDefs = schema.defs.filter((d) => !DEVICE_PAGE_KEYS.has(d.key));
  const acceptDef = schema.defs.find((d) => d.key === "devices.accept_mode");
  const basic = formDefs.filter((d) => !d.advanced && d.key !== "profile");
  const advanced = formDefs.filter((d) => d.advanced);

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
      {pending && (
        <div className="confirm-box" data-testid="confirm-box" role="alertdialog" aria-label="Veri silen değişiklik">
          <p className="field-warn">Bu değişiklik veri siler:</p>
          <ul>
            {pending.msgs.map((m) => (
              <li key={m}>{m}</li>
            ))}
          </ul>
          <button type="button" disabled={busy} onClick={() => void put(pending.body)}>
            Onayla ve kaydet
          </button>{" "}
          <button type="button" onClick={() => setPending(null)}>
            Vazgeç
          </button>
        </div>
      )}
      {profileDef && (
        <div className="field" data-key="profile">
          <span className="field-label">{profileDef.label}</span>
          <div className="profile-buttons">
            {profileDef.enum.map((o) => (
              <button key={o.value} type="button" disabled={readOnly} aria-pressed={cur("profile") === o.value} onClick={() => pickProfile(o.value)}>
                {o.label}
              </button>
            ))}
          </div>
          {profileOffRaw && <p className="field-warn">{PROFILE_RAW_WARN}</p>}
        </div>
      )}
      <fieldset disabled={readOnly} className="plain-fieldset">
        {basic.map(field)}
        {acceptDef && (
          <p className="muted" data-key="devices.accept_mode">
            {acceptDef.label} <a href="/devices">Cihazlar</a> sayfasından değiştirilir.
          </p>
        )}
        <details>
          <summary>Gelişmiş</summary>
          {advanced.map(field)}
        </details>
      </fieldset>
      {!readOnly && (
        <button type="submit" disabled={busy}>
          Kaydet
        </button>
      )}
    </form>
  );
}
