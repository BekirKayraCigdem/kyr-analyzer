import { useState } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { ApiError, apiPut } from "../../api/client";
import { useT, type TKey } from "../../i18n";
import { translateServerMessage } from "../../i18n/serverMessages";
import type { SettingDef, SettingsSchema, SettingsState } from "../../api/types";
import { AlertTriangle, Check, Save } from "lucide-react";
import { Button } from "../../components/ui/button";
import { FormError } from "../../components/ui/field";
import { cn } from "../../lib/cn";
import { defLabel, optLabel } from "./defText";
import { FieldControl } from "./FieldControl";

// Collector'da uygulama kancası olmayan (değeri doğrudan okunan) ayarlar için "uygulanıyor" rozeti çıkmaz.
const NO_HOOK = new Set([
  "profile", "retention.disk_cap_gb", "retention.archive", "retention.archive_days", "geoip.auto_update", "anomaly.enabled", "anomaly.sensitivity",
]);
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

// consequences kaydedilecek değişikliklerin veri silen sonuçlarını etkin dilde listeler.
// used: kyr'in diskteki baytı (bilinmiyorsa disk sınırı karşılaştırması yapılmaz).
type T = (key: TKey, vars?: Record<string, string | number>) => string;
export function consequences(body: Record<string, unknown>, old: Record<string, unknown>, used: number | undefined, t: T): string[] {
  const out: string[] = [];
  const num = (v: unknown) => (typeof v === "number" ? v : NaN);
  const cap = num(body["retention.disk_cap_gb"]);
  if (used !== undefined && cap * 1e9 < used) {
    out.push(t("settings.cons.disk"));
  }
  const raw = num(body["retention.raw_days"]);
  const oldRaw = num(old["retention.raw_days"]);
  if (raw > 0 && (oldRaw === 0 || raw < oldRaw)) out.push(t("settings.cons.raw", { n: raw }));
  const lowered = (k: string, key: "settings.cons.minute" | "settings.cons.hour") => {
    const v = num(body[k]);
    if (v < num(old[k])) out.push(t(key, { n: v }));
  };
  lowered("retention.minute_days", "settings.cons.minute");
  lowered("retention.hour_days", "settings.cons.hour");
  if (body["ingest.store_raw"] === false && old["ingest.store_raw"] !== false) out.push(t("settings.cons.storeRaw"));
  return out;
}

// İstemci doğrulaması (sayı alanları): sayı mı, disk sınırı ≥ 1 mi, şemadaki min/max içinde mi. Boş dize = geçerli.
export function validateInt(def: SettingDef, value: unknown, t: T): string {
  const label = defLabel(t, def);
  if (typeof value !== "number" || !Number.isFinite(value)) return t("settings.errInt", { label });
  const min = def.key === "retention.disk_cap_gb" ? Math.max(1, def.min ?? 1) : def.min;
  if (min !== null && min !== undefined && value < min) {
    return def.key === "retention.disk_cap_gb" && min === 1 ? t("settings.errMin1", { label }) : t("settings.errMin", { label, min });
  }
  if (def.max !== null && value > def.max) return t("settings.errMax", { label, max: def.max });
  return "";
}

const DEVICE_PAGE_KEYS = new Set(["devices.accept_mode"]);

type Props = { schema: SettingsSchema; state: SettingsState; used?: number; readOnly?: boolean };

export function SettingsForm({ schema, state, used, readOnly = false }: Props) {
  const { t, lang } = useT();
  const qc = useQueryClient();
  const [edits, setEdits] = useState<Record<string, unknown>>({});
  const [error, setError] = useState("");
  const [fieldErrors, setFieldErrors] = useState<Record<string, string>>({});
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  // Onay bekleyen kayıt: veri silen değişikliklerde PUT kullanıcı onaylayana dek gönderilmez.
  const [pending, setPending] = useState<{ body: Record<string, unknown>; msgs: string[] } | null>(null);

  const cur = (k: string) => (k in edits ? edits[k] : state.values[k]);
  const changed = () => Object.keys(edits).filter((k) => !same(edits[k], state.values[k]));
  const setFieldError = (k: string, msg: string) =>
    setFieldErrors((fe) => {
      if ((fe[k] ?? "") === msg) return fe;
      const { [k]: _drop, ...rest } = fe;
      return msg ? { ...rest, [k]: msg } : rest;
    });
  const checkField = (k: string, v: unknown) => {
    const def = schema.defs.find((d) => d.key === k);
    if (def?.kind === "int") setFieldError(k, validateInt(def, v, t));
  };
  const set = (k: string, v: unknown) => {
    // Hata gösteriliyorsa yazdıkça yeniden denetlenir; ilk denetim blur ve kayıt anındadır.
    if (k in fieldErrors) checkField(k, v);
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
    const errs: Record<string, string> = {};
    for (const k of keys) {
      const def = schema.defs.find((d) => d.key === k);
      const msg = def?.kind === "int" ? validateInt(def, edits[k], t) : "";
      if (msg) errs[k] = msg;
      body[k] = edits[k];
    }
    setFieldErrors(errs);
    const firstBad = keys.find((k) => errs[k]);
    if (firstBad) {
      // Odak ilk geçersiz alana taşınır (gelişmiş bölümdeyse önce açılır).
      const el = document.getElementById(`set-${firstBad}`);
      el?.closest("details")?.setAttribute("open", "");
      el?.focus();
      return;
    }
    if (keys.length === 0) return;
    const msgs = consequences(body, state.values, used, t);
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
      setError(e instanceof ApiError ? translateServerMessage(e.message, lang) : t("common.saveFailed"));
    } finally {
      setBusy(false);
    }
  };

  const blurCheck = (k: string) => {
    if (k in edits) checkField(k, edits[k]);
  };
  const applying = (k: string) => !NO_HOOK.has(k) && !appliedMatches(state.applied[k], state.values[k]);
  const field = (d: SettingsSchema["defs"][number]) => (
    <FieldControl
      key={d.key}
      def={d}
      value={cur(d.key)}
      onChange={(v) => set(d.key, v)}
      applying={applying(d.key)}
      error={fieldErrors[d.key]}
      onBlur={() => blurCheck(d.key)}
    />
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
  const acceptNote = acceptDef ? t("settings.acceptNote", { label: defLabel(t, acceptDef), link: "\u0001" }).split("\u0001") : ["", ""];
  const basic = formDefs.filter((d) => !d.advanced && d.key !== "profile");
  const advanced = formDefs.filter((d) => d.advanced);

  return (
    <form
      className="settings-form grid gap-1 p-4 pt-2"
      noValidate
      onSubmit={(e) => {
        e.preventDefault();
        void save();
      }}
    >
      {error && <FormError>{error}</FormError>}
      {saved && (
        <p role="status" className="m-0 flex items-center gap-1.5 text-sm text-success-text">
          <Check size={14} aria-hidden="true" />
          {t("settings.saved")}
        </p>
      )}
      {pending && (
        <div
          className="confirm-box my-2 grid gap-2 rounded-control border border-danger/50 bg-danger/10 p-3 text-sm"
          data-testid="confirm-box"
          role="alertdialog"
          aria-label={t("settings.confirmLabel")}
        >
          <p className="field-warn m-0 flex items-center gap-2 font-medium text-danger-text">
            <AlertTriangle size={16} aria-hidden="true" />
            {t("settings.confirmHead")}
          </p>
          <ul className="m-0 grid gap-1 pl-5">
            {pending.msgs.map((m) => (
              <li key={m}>{m}</li>
            ))}
          </ul>
          <div className="flex gap-2">
            <Button variant="destructive" size="sm" disabled={busy} onClick={() => void put(pending.body)}>
              {t("settings.confirmSave")}
            </Button>
            <Button variant="outline" size="sm" onClick={() => setPending(null)}>
              {t("common.dismiss")}
            </Button>
          </div>
        </div>
      )}
      {profileDef && (
        <div
          className="field grid gap-2 border-b border-border py-3 md:grid-cols-[minmax(0,260px)_1fr] md:gap-x-8"
          data-key="profile"
        >
          <span className="field-label text-sm font-medium">{defLabel(t, profileDef)}</span>
          <div className="grid gap-2">
            <div className="profile-buttons flex flex-wrap gap-2">
              {profileDef.enum.map((o) => (
                <Button
                  key={o.value}
                  variant="outline"
                  size="sm"
                  disabled={readOnly}
                  aria-pressed={cur("profile") === o.value}
                  className={cn(cur("profile") === o.value && "border-accent bg-accent-soft text-accent-text")}
                  onClick={() => pickProfile(o.value)}
                >
                  {optLabel(t, profileDef, o)}
                </Button>
              ))}
            </div>
            {profileOffRaw && <p className="field-warn m-0 text-xs text-danger-text">{t("settings.profileRawWarn")}</p>}
          </div>
        </div>
      )}
      <fieldset disabled={readOnly} className="plain-fieldset m-0 min-w-0 border-0 p-0">
        {basic.map(field)}
        {acceptDef && (
          <p className="m-0 border-b border-border py-3 text-sm text-muted" data-key="devices.accept_mode">
            {acceptNote[0]}
            <a href="/devices">{t("nav.devices")}</a>
            {acceptNote[1]}
          </p>
        )}
        <details className="group mt-3 rounded-control border border-border">
          <summary className="cursor-pointer select-none px-3 py-2 text-sm font-medium">{t("settings.advanced")}</summary>
          <div className="px-3">{advanced.map(field)}</div>
        </details>
      </fieldset>
      {!readOnly && (
        <div className="flex justify-end pt-3">
          <Button type="submit" disabled={busy}>
            <Save size={14} aria-hidden="true" />
            {t("common.save")}
          </Button>
        </div>
      )}
    </form>
  );
}
