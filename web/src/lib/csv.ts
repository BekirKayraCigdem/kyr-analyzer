// CSV üretimi (RFC 4180): CRLF, çift tırnak kaçışı, Excel için BOM; CSV/formül enjeksiyonuna karşı
// = + - @ ile başlayan (sayı olmayan) metinlerin başına ' konur.
const NUMERIC = /^-?\d+(\.\d+)?$/;

export function csvCell(v: unknown): string {
  if (v === null || v === undefined) return "";
  let s = typeof v === "object" ? JSON.stringify(v) : String(v);
  if (typeof v === "string" && /^\s*[=+\-@\uFF1D\uFF0B\uFF0D\uFF20]/.test(s) && !NUMERIC.test(s)) s = `'${s}`;
  return /[",\r\n]/.test(s) ? `"${s.replace(/"/g, '""')}"` : s;
}

export function toCsv(columns: string[], rows: Record<string, unknown>[]): string {
  const lines = [columns.map(csvCell).join(",")];
  for (const r of rows) lines.push(columns.map((c) => csvCell(r[c])).join(","));
  return "﻿" + lines.join("\r\n");
}

export function downloadText(name: string, text: string, mime = "text/csv;charset=utf-8") {
  downloadBlob(name, new Blob([text], { type: mime }));
}

export function downloadBlob(name: string, blob: Blob) {
  const url = URL.createObjectURL(blob);
  const a = document.createElement("a");
  a.href = url;
  a.download = name;
  document.body.appendChild(a);
  a.click();
  a.remove();
  setTimeout(() => URL.revokeObjectURL(url), 0);
}
