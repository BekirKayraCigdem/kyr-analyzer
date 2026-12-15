import type { SettingDef } from "../../api/types";
import type { TKey } from "../../i18n";
import { tr } from "../../i18n/tr";

type T = (key: TKey, vars?: Record<string, string | number>) => string;

// Sunucu ayar etiketlerini anahtara göre sözlükten çevirir; sözlükte yoksa sunucu metni kullanılır.
const has = (k: string): k is TKey => k in tr;

export function defLabel(t: T, d: Pick<SettingDef, "key" | "label">): string {
  const k = `settings.def.${d.key}.label`;
  return has(k) ? t(k) : d.label;
}

export function defHelp(t: T, d: Pick<SettingDef, "key" | "help">): string {
  const k = `settings.def.${d.key}.help`;
  return has(k) ? t(k) : d.help;
}

export function optLabel(t: T, d: Pick<SettingDef, "key">, o: { value: string; label: string }): string {
  const k = `settings.def.${d.key}.opt.${o.value}`;
  return has(k) ? t(k) : o.label;
}

export function unitLabel(t: T, unit: string): string {
  const k = `settings.unit.${unit}`;
  return has(k) ? t(k) : unit;
}
