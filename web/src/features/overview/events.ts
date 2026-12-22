import type { SeriesPoint } from "../../api/types";
import { BLOCKED_ACTIONS } from "../../lib/series";

export const VIEWS = ["result", "action", "type", "devid"] as const;
export type View = (typeof VIEWS)[number];
export const OTHER = "\u0000other"; // seçilmeyen serilerin toplamı
export const TOP = 5;

// Trafik ve güvenlik kayıtlarında geçişe izin verildiğini gösteren eylemler. Kalanlar (oturum açma,
// tünel, performans…) bağlantı değildir, "sistem olayı" sayılır.
const ALLOWED = new Set(["accept", "close", "timeout", "client-rst", "server-rst", "ip-conn", "start", "pass", "passthrough", "allowed", "permit", "monitored", "detected"]);

export const outcome = (action: string) => (BLOCKED_ACTIONS.has(action) ? "blocked" : ALLOWED.has(action) ? "allowed" : "system");
export const byOutcome = (points: SeriesPoint[]): SeriesPoint[] => points.map((p) => ({ ...p, key: outcome(p.key) }));

export type Prefs = { view: View; picked: Partial<Record<View, string[]>> };
const KEY = "kyr.events";

export function loadPrefs(): Prefs {
  try {
    const p = JSON.parse(localStorage.getItem(KEY) ?? "{}") as Partial<Prefs>;
    const picked: Prefs["picked"] = {};
    for (const v of VIEWS) {
      const l = p.picked?.[v];
      if (Array.isArray(l)) picked[v] = l.filter((x) => typeof x === "string");
    }
    return { view: VIEWS.find((v) => v === p.view) ?? "result", picked };
  } catch {
    return { view: "result", picked: {} };
  }
}

export function savePrefs(p: Prefs): void {
  try {
    localStorage.setItem(KEY, JSON.stringify(p));
  } catch {
    // depolama kapalıysa seçim yalnız bu oturumda geçerlidir
  }
}
