export type Range = "1h" | "24h" | "7d" | "30d";

export type GlobalFilter = {
  range?: Range;
  from: number;
  to: number;
  devids: string[];
};

const HOUR = 3_600_000;
export const RANGE_MS: Record<Range, number> = {
  "1h": HOUR,
  "24h": 24 * HOUR,
  "7d": 7 * 24 * HOUR,
  "30d": 30 * 24 * HOUR,
};

export const MAX_SPAN = 731 * 24 * HOUR; // backend sınırı

const isRange = (v: string | null): v is Range => v !== null && Object.hasOwn(RANGE_MS, v);

function relative(range: Range, now: number, devids: string[]): GlobalFilter {
  return { range, from: now - RANGE_MS[range], to: now, devids };
}

export function parseFilter(search: URLSearchParams, now: number): GlobalFilter {
  const devids = search.getAll("devid").filter((d) => d !== "");
  const r = search.get("range");
  if (isRange(r)) return relative(r, now, devids);

  const fs = search.get("from");
  const ts = search.get("to");
  if (r === null && fs !== null && ts !== null && /^\d+$/.test(fs) && /^\d+$/.test(ts)) {
    const from = Number(fs);
    const to = Number(ts);
    if (Number.isSafeInteger(from) && Number.isSafeInteger(to) && from < to && to - from <= MAX_SPAN) {
      return { from, to, devids };
    }
  }
  return relative("24h", now, devids);
}

export function filterToSearch(f: GlobalFilter): URLSearchParams {
  const p = new URLSearchParams();
  if (f.range) {
    p.set("range", f.range);
  } else {
    p.set("from", String(f.from));
    p.set("to", String(f.to));
  }
  for (const d of f.devids) p.append("devid", d);
  return p;
}

export function filterToApiParams(f: GlobalFilter): URLSearchParams {
  const p = new URLSearchParams();
  p.set("from", String(f.from));
  p.set("to", String(f.to));
  for (const d of f.devids) p.append("devid", d);
  return p;
}
