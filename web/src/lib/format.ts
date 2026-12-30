import { en } from "../i18n/en";
import { tr } from "../i18n/tr";

export type FormatLang = "tr" | "en";

// I18nProvider dili burada ayarlar; biçimleyicilerin imzaları değişmez.
let lang: FormatLang = "tr";
export function setFormatLang(l: FormatLang): void {
  lang = l;
}
export const getFormatLang = (): FormatLang => lang;
const locale = () => (lang === "en" ? "en-GB" : "tr-TR");

const nfCache = new Map<string, Intl.NumberFormat>();
const nf = (digits: number) => {
  const key = `${locale()}|${digits}`;
  let f = nfCache.get(key);
  if (!f) {
    f = new Intl.NumberFormat(locale(), { minimumFractionDigits: digits, maximumFractionDigits: digits });
    nfCache.set(key, f);
  }
  return f;
};
const nf0 = { format: (n: number) => nf(0).format(n) };
const nf1 = { format: (n: number) => nf(1).format(n) };
const nf2 = { format: (n: number) => nf(2).format(n) };

// Intl bazı sürümlerde NBSP üretir; birimden önce düz boşluk kullanılır.
const sp = (s: string) => s.replace(/[  ]/g, " ");

const round1 = (v: number) => Math.round(v * 10) / 10;

export function formatBytes(n: number): string {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = Math.abs(n);
  let i = 0;
  // Birim yuvarlanmış değere göre seçilir: 1023,99 KB -> "1.024,0 KB" olmamalı.
  while (round1(v) >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  const sign = n < 0 ? "-" : "";
  return sp(`${sign}${i === 0 ? nf0.format(v) : nf1.format(v)} ${units[i]}`);
}

// formatGB disk sınırı (retention.disk_cap_gb, 1 GB = 1e9 bayt) ve onunla
// karşılaştırılan değerler için ondalık GB gösterir. Diğer sayfalar formatBytes kullanır.
export function formatGB(n: number): string {
  return sp(`${nf1.format(n / 1e9)} GB`);
}

export function formatCount(n: number): string {
  const steps: [number, string][] =
    lang === "en"
      ? [[1e3, "K"], [1e6, "M"], [1e9, "B"]]
      : [[1e3, "bin"], [1e6, "Mn"], [1e9, "Mr"]];
  const a = Math.abs(n);
  if (Math.round(a) < 1000) return sp(nf0.format(n));
  let i = 0;
  while (i < steps.length - 1 && round1(a / steps[i][0]) >= 1000) i++;
  return sp(`${nf1.format(n / steps[i][0])} ${steps[i][1]}`);
}

// Grafik ekseni: "160,0 bin" yerine "160 bin"; bölünmez boşluk etiketi tek satırda tutar.
export function formatTick(n: number): string {
  return formatCount(n).replace(/[.,]0(?= )/, "").replace(" ", "\u00a0");
}

// Tam sayı, binlik ayraçlı: tr 1.234.567, en 1,234,567.
export function formatInt(n: number): string {
  return sp(nf0.format(n));
}

// Tam olarak 1 ondalık (12,3 / 12.3).
export function formatFixed1(n: number): string {
  return sp(nf1.format(n));
}

// En çok 1 ondalık, gereksiz sıfır yok (50 / 33,3).
export function formatMax1(n: number): string {
  return sp(new Intl.NumberFormat(locale(), { maximumFractionDigits: 1 }).format(n));
}

export function formatRate(eps: number): string {
  return sp(nf2.format(eps));
}

const DAY = 86_400_000;

// span: grafiğin kapsadığı toplam süre (ms); 1 günden uzunsa saatler tarihle birlikte gösterilir.
export function formatTime(ms: number, step?: number, span?: number): string {
  const d = new Date(ms);
  if (step !== undefined && step >= DAY) {
    return d.toLocaleDateString(locale(), { day: "2-digit", month: "2-digit", year: "numeric" });
  }
  const hm = d.toLocaleTimeString(locale(), { hour: "2-digit", minute: "2-digit", hourCycle: "h23" });
  if (span !== undefined && span > DAY) {
    const p2 = (n: number) => String(n).padStart(2, "0");
    return `${p2(d.getDate())}.${p2(d.getMonth() + 1)} ${hm}`;
  }
  return hm;
}

// Tam tarih ve saat (saniyeli), tarayıcı saat diliminde: 09.12.2026 14:05:09.
export function formatDateTime(ms: number): string {
  const d = new Date(ms);
  const p2 = (n: number) => String(n).padStart(2, "0");
  return `${p2(d.getDate())}.${p2(d.getMonth() + 1)}.${d.getFullYear()} ${p2(d.getHours())}:${p2(d.getMinutes())}:${p2(d.getSeconds())}`;
}

// Göreli süre: sözlükten (ago.*): "az önce", "2 dk önce", "3 sa önce", "4 gün önce".
export function formatAgo(ms: number, now: number): string {
  const d = lang === "en" ? en : tr;
  const fmt = (tpl: string, n: number) => tpl.replace("{n}", String(n));
  if (ms <= 0) return d["ago.never"];
  const s = Math.max(0, Math.floor((now - ms) / 1000));
  if (s < 60) return d["ago.now"];
  const m = Math.floor(s / 60);
  if (m < 60) return fmt(d["ago.min"], m);
  const h = Math.floor(m / 60);
  if (h < 24) return fmt(d["ago.hour"], h);
  return fmt(d["ago.day"], Math.floor(h / 24));
}

// Yüzde: Türkçede işaret önde (%79,5), İngilizcede sonda (79.5%).
export function formatPercent(n: number): string {
  return lang === "en" ? `${formatMax1(n)}%` : `%${formatMax1(n)}`;
}

// Süre, en büyük iki birimle: "3 gün 4 sa", "2 sa 5 dk", "12 dk"; bir dakikadan kısa süre "1 dk" görünür.
export function formatDuration(ms: number): string {
  const d = lang === "en" ? en : tr;
  const m = Math.max(1, Math.round(ms / 60_000));
  const units: [number, string][] = [[Math.floor(m / 1440), d["dur.day"]], [Math.floor(m / 60) % 24, d["dur.hour"]], [m % 60, d["dur.min"]]];
  const i = units.findIndex(([n]) => n > 0);
  return units.slice(i, i + 2).filter(([n]) => n > 0).map(([n, tpl]) => tpl.replace("{n}", String(n))).join(" ");
}

// Nesne/dizi değerleri "[object Object]" yerine JSON olarak gösterilir.
export function formatValue(v: unknown): string {
  if (v === null || v === undefined) return "";
  if (typeof v === "object") return JSON.stringify(v);
  return String(v);
}
