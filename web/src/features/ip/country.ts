const names = new Intl.DisplayNames(["tr"], { type: "region" });

// DB-IP ülke kodu -> Türkçe ad. XL/XR sahte kodlardır (yerel/ayrılmış).
export function countryName(cc: string): string {
  if (cc === "") return "Bilinmiyor";
  if (cc === "XL") return "Yerel ağ";
  if (cc === "XR") return "Ayrılmış";
  try {
    return names.of(cc) ?? cc;
  } catch {
    return cc;
  }
}

// Yalnızca gerçek (A-Z, iki harf, X* olmayan) kodlar için bölgesel gösterge emojisi.
export function countryFlag(cc: string): string {
  if (!/^[A-Z]{2}$/.test(cc) || cc.startsWith("X")) return "";
  return String.fromCodePoint(...[...cc].map((c) => 0x1f1e6 + c.charCodeAt(0) - 65));
}
