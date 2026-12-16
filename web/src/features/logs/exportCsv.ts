import { apiGet } from "../../api/client";
import type { LogPage, LogRow } from "../../api/types";
import { toCsv } from "../../lib/csv";

// Arka uçta dışa aktarma uç noktası yoktur; dışa aktarma istemcide, imleçle sayfalayarak yapılır.
export const EXPORT_MAX = 10_000;
const PAGE = 500; // backend maxLogLimit

const isTime = (c: string) => c === "ts" || c === "received_at";

// Sütun değerini CSV'ye uygun hale getirir: zaman damgaları ISO 8601 (UTC).
export function exportRow(columns: string[], r: LogRow): Record<string, unknown> {
  const o: Record<string, unknown> = {};
  for (const c of columns) o[c] = isTime(c) && typeof r[c] === "number" ? new Date(r[c] as number).toISOString() : r[c];
  return o;
}

export type ExportResult = { rows: LogRow[]; capped: boolean };

// Geçerli süzgeçle (params: sorgu parametreleri, imleç/limit/sütun hariç) en çok `max` satır çeker.
export async function collectRows(
  params: URLSearchParams,
  columns: string[],
  opts: { max?: number; onProgress?: (n: number) => void; signal?: AbortSignal } = {},
): Promise<ExportResult> {
  const max = opts.max ?? EXPORT_MAX;
  const rows: LogRow[] = [];
  let cursor = "";
  for (;;) {
    if (opts.signal?.aborted) throw new DOMException("aborted", "AbortError");
    const p = new URLSearchParams(params);
    p.set("limit", String(Math.min(PAGE, max - rows.length)));
    p.set("columns", columns.join(","));
    p.delete("cursor");
    if (cursor) p.set("cursor", cursor);
    const page = await apiGet<{ data: LogPage }>("/api/logs", p, opts.signal).then((r) => r.data);
    rows.push(...page.rows);
    opts.onProgress?.(rows.length);
    if (!page.next || page.rows.length === 0) return { rows, capped: false };
    if (rows.length >= max) return { rows, capped: true };
    cursor = page.next;
  }
}

export function buildCsv(columns: string[], rows: LogRow[]): string {
  return toCsv(columns, rows.map((r) => exportRow(columns, r)));
}

export function exportFileName(now = new Date()): string {
  const p = (n: number) => String(n).padStart(2, "0");
  return `kyr-logs-${now.getFullYear()}${p(now.getMonth() + 1)}${p(now.getDate())}-${p(now.getHours())}${p(now.getMinutes())}.csv`;
}
