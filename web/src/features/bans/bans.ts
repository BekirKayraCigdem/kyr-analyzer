export type Scope = "public" | "local";
export type Ban = {
  id: string; ip: string; host: string; scope: Scope; source: "auto" | "manual"; kind: string; severity: string; devid: string; note: string;
  level: number; active: boolean; created_by: string; created_at: number; expires_at: number; released_by: string; released_at: number;
  incident: string; incident_number: number;
};
export type Candidate = { ip: string; host: string; scope: Scope; kind: string; severity: string; devid: string; why: string; last: number; incident: string; incident_number: number };
export type ScopeRule = { enabled: boolean; min_severity: string; kinds: string[] };
export type BanConfig = { public: ScopeRule; local: ScopeRule; steps: number[]; allow: string[]; include_watch: boolean; incidents: boolean; attacks: boolean; networks: boolean; intel: boolean };
export type FeedName = "public" | "local" | "domains";
export type BanState = {
  active: Ban[]; history: Ban[]; candidates: Candidate[]; kinds: Record<Scope, string[]>; config: BanConfig;
  feed: { user: string; ready: boolean; pulls: Partial<Record<FeedName, { at: number; ip: string }>> };
};
// Engelden sonra durdurulan ve yine de geçen kayıtlar; recent son 24 saatte geçenlerdir, uyarı yalnız ona bakar.
// anahtar engelin kimliğidir. Ağ (CIDR) engelleri yoktur.
export type BanEffect = { blocked: number; passed: number; recent: number; devids: string[] };
export type BanEffects = Record<string, BanEffect>;
export const BANS_KEY = ["bans"];
export const EFFECT_KEY = ["ban-effects"];

export type EffectState = "leak" | "works" | "quiet" | "unknown";
const GRACE = 5 * 60_000;
// İlk 5 dakika sunucuda sayılmaz; o sürede "bir daha görülmedi" demek yanıltır.
export const effectOf = (e: BanEffect | undefined, since: number, now: number): EffectState => (!e || now - since < GRACE ? "unknown" : e.recent > 0 ? "leak" : e.blocked > 0 ? "works" : "quiet");
export const HOURS = [1, 6, 24, 72, 168, 720, 0]; // 0: kalıcı
export const NAMES: Record<FeedName, string> = { public: "KYR-Public", local: "KYR-Local", domains: "KYR-Domains" };

// Harici besleme bağlayıcıları. Parola yalnız yeni üretildiğinde bilinir; yoksa yer tutucu yazılır.
export function connectorCli(origin: string, user: string, password: string): string {
  const one = (f: FeedName) => [
    `    edit "${NAMES[f]}"`,
    ...(f === "domains" ? ["        set type domain", "        set category 200"] : ["        set type address"]),
    `        set resource "${origin}/api/feed/${f}.txt"`,
    `        set username "${user}"`,
    `        set password ${password || "<PAROLA>"}`,
    "        set refresh-rate 1",
    "    next",
  ];
  return ["config system external-resource", ...one("public"), ...one("local"), ...one("domains"), "end"].join("\n");
}

export const POLICY_CLI = `config firewall policy
    edit 0
        set name "KYR-Block-In"
        set srcintf "<WAN>"
        set dstintf "any"
        set srcaddr "KYR-Public"
        set dstaddr "all"
        set action deny
        set schedule "always"
        set service "ALL"
        set logtraffic all
        set match-vip enable
    next
    edit 0
        set name "KYR-Block-Out"
        set srcintf "<LAN>"
        set dstintf "<WAN>"
        set srcaddr "all"
        set dstaddr "KYR-Public"
        set action deny
        set schedule "always"
        set service "ALL"
        set logtraffic all
    next
    edit 0
        set name "KYR-Block-Local"
        set srcintf "<LAN>"
        set dstintf "any"
        set srcaddr "KYR-Local"
        set dstaddr "all"
        set action deny
        set schedule "always"
        set service "ALL"
        set logtraffic all
    next
end`;

export const LOCALIN_CLI = `config firewall local-in-policy
    edit 0
        set intf "<WAN>"
        set srcaddr "KYR-Public"
        set dstaddr "all"
        set action deny
        set service "ALL"
        set schedule "always"
    next
end`;
