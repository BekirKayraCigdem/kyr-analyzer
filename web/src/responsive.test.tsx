import { describe, expect, it } from "vitest";

// Duyarlılık için statik kaynak taraması: kaynağı ham metin olarak okur, DOM çizmez (jsdom CSS/ölçü bilmez).
const raw = import.meta.glob(["./**/*.tsx", "!./**/*.test.tsx", "!./**/testkit.tsx"], { query: "?raw", import: "default", eager: true }) as Record<string, string>;
const files = Object.entries(raw).map(([rel, text]) => ({ rel: rel.replace(/^\.\//, ""), text }));

// Gerekçeli istisnalar (dosya -> açıklama). Yeni giriş eklerken nedenini yazın.
const FIXED_WIDTH_ALLOW: Record<string, string> = {};
const TABLE_ALLOW: Record<string, string> = {};

describe("duyarlı yerleşim (statik tarama)", () => {
  it("320 px'ten büyük sabit w-[Npx]/min-w-[Npx] önek (kesme noktası/kapsayıcı) olmadan kullanılmaz", () => {
    // "max-w-" ve "min-w-" ayrı değerlendirilir: max-w büyütmez, yalnız üst sınırdır (taşma yapmaz).
    const re = /(?<![\w-])((?:min-)?w-\[(\d+)px\])/g;
    const bad: string[] = [];
    for (const f of files) {
      if (FIXED_WIDTH_ALLOW[f.rel]) continue;
      for (const m of f.text.matchAll(re)) {
        const prefixed = /[:\]]$/.test(f.text.slice(Math.max(0, (m.index ?? 0) - 1), m.index));
        if (Number(m[2]) > 320 && !prefixed) bad.push(`${f.rel}: ${m[1]}`);
      }
    }
    expect(bad).toEqual([]);
  });

  it("her <table dosyası overflow-x-auto içerir (tablo kart içinde kayar, sayfa değil)", () => {
    const bad = files.filter((f) => f.text.includes("<table") && !f.text.includes("overflow-x-auto") && !TABLE_ALLOW[f.rel]).map((f) => f.rel);
    expect(bad).toEqual([]);
  });

  it("w-4/w-6/w-12 şablon dizgesiyle üretilmez (eski ov-w-N çakışması)", () => {
    const bad = files.filter((f) => /(?<![\w-])w-(4|6|12)\b[^`'"\n]*\$\{|`[^`]*(?<![\w-])w-\$\{/.test(f.text)).map((f) => f.rel);
    expect(bad).toEqual([]);
  });
});
