import { en } from "../../i18n/en";
import type { Lang } from "../../i18n";
import { tr } from "../../i18n/tr";
import { getFormatLang } from "../../lib/format";

const cache = new Map<Lang, Intl.DisplayNames>();
function names(lang: Lang): Intl.DisplayNames {
  let n = cache.get(lang);
  if (!n) {
    n = new Intl.DisplayNames([lang], { type: "region" });
    cache.set(lang, n);
  }
  return n;
}

// DB-IP ülke kodu -> etkin dildeki ad. XL/XR sahte kodlardır (yerel/ayrılmış); etiketleri sözlüktedir.
export function countryName(cc: string, lang: Lang = getFormatLang()): string {
  const d = lang === "en" ? en : tr;
  if (cc === "") return d["country.unknown"];
  if (cc === "XL") return d["country.XL"];
  if (cc === "XR") return d["country.XR"];
  try {
    return names(lang).of(cc) ?? cc;
  } catch {
    return cc;
  }
}

// Yalnızca gerçek (A-Z, iki harf, X* olmayan) kodlar için bölgesel gösterge emojisi.
export function countryFlag(cc: string): string {
  if (!/^[A-Z]{2}$/.test(cc) || cc.startsWith("X")) return "";
  return String.fromCodePoint(...[...cc].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65));
}
