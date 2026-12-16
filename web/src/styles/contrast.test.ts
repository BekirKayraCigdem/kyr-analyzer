import css from "./theme.css?raw";

// WCAG 2.x oran hesabı; belirteçler theme.css'ten okunur (tek doğruluk kaynağı).
const lin = (c: number) => ((c /= 255) <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4);
const rgb = (h: string) => [1, 3, 5].map((i) => parseInt(h.slice(i, i + 2), 16));
const lum = (c: number[]) => 0.2126 * lin(c[0]) + 0.7152 * lin(c[1]) + 0.0722 * lin(c[2]);
const ratio = (a: number[], b: number[]) => {
  const [hi, lo] = [lum(a), lum(b)].sort((x, y) => y - x);
  return (hi + 0.05) / (lo + 0.05);
};
const over = (fg: number[], bg: number[], a: number) => fg.map((v, i) => v * a + bg[i] * (1 - a));

function tokens(block: string) {
  const m: Record<string, string> = {};
  for (const x of block.matchAll(/--([a-z-]+):\s*(#[0-9a-fA-F]{6})/g)) m[x[1]] = x[2];
  return m;
}
const at = css.indexOf(':root[data-theme="light"]');
const themes = { dark: tokens(css.slice(0, at)), light: tokens(css.slice(at)) };

describe.each(Object.entries(themes))("%s tema kontrastı", (_name, tk) => {
  it("birincil dolgu: beyaz metin ve üzerine gelme ≥ 4.5", () => {
    expect(tk["accent-strong"], "accent-strong tanımlı").toBeTruthy();
    expect(tk["accent-strong-hover"], "accent-strong-hover tanımlı").toBeTruthy();
    expect(ratio(rgb(tk["on-accent"]), rgb(tk["accent-strong"]))).toBeGreaterThanOrEqual(4.5);
    expect(ratio(rgb(tk["on-accent"]), rgb(tk["accent-strong-hover"]))).toBeGreaterThanOrEqual(4.5);
  });

  it.each(["success", "warning", "danger", "accent"])("%s rozet metni %15 zemin üzerinde ≥ 4.5", (n) => {
    expect(tk[`${n}-text`], `${n}-text tanımlı`).toBeTruthy();
    const tint = over(rgb(tk[n]), rgb(tk.surface), 0.15);
    expect(ratio(rgb(tk[`${n}-text`]), tint)).toBeGreaterThanOrEqual(4.5);
  });
});
