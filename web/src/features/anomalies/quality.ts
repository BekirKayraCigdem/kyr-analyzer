import type { Coverage, Family } from "../health/coverage";

export type Verdict = "noisy" | "busy" | "calmed" | "review" | "useful" | "off" | "quiet";
export type RuleQuality = {
  kind: string;
  verdict: Verdict;
  total: number;
  active: number;
  false_alarm: number;
  handled: number;
  closed: number;
  repeats: number;
  subjects: number;
  top_entity: string;
  top_count: number;
  exceptions: number;
  last: number;
  daily: number[]; // yeni kayıtlar; 0 son 24 saat
};
export type QualityData = { days: number; rules: RuleQuality[] };

// Kuralın dayandığı log türü: o tür hiçbir cihazdan gelmiyorsa kural sessiz değil, kördür.
const NEEDS: Record<string, Family> = {
  compromised_host: "threat", threat_passed: "threat", outbreak: "threat", new_threat: "threat", threat_spike: "threat",
  dns_tunnel: "dns", deny_spike: "denied",
  config_change: "system", new_admin_source: "system", resource_high: "system",
  impossible_travel: "vpn", new_login_country: "vpn", odd_hour_login: "vpn",
};

// missingFamily kuralın beklediği ama seçili cihazların hiçbirinden gelmeyen log türüdür. Kapsam bilinmiyorsa null.
export function missingFamily(kind: string, c: Coverage | undefined, devids: string[]): Family | null {
  const need = NEEDS[kind] ?? "traffic";
  if (!c || kind === "log_drop" || kind === "log_spike" || kind === "password_spray" || kind === "brute_force") return null;
  const list = Object.entries(c.devices ?? {}).filter(([id]) => devids.length === 0 || devids.includes(id));
  return list.length > 0 && list.every(([, f]) => !f[need]) ? need : null;
}

// Kayıtların en az yarısı tek konudan geliyorsa o konunun payı (yüzde); az kayıtta ya da konusuz türde 0.
export function topShare(r: RuleQuality): number {
  return r.top_entity && r.total >= 4 && r.top_count * 2 >= r.total ? Math.round((r.top_count / r.total) * 100) : 0;
}
