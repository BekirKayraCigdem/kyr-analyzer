import type { TKey } from "../../i18n";
import { tr } from "../../i18n/tr";
import { formatBytes, formatInt, formatMax1, getFormatLang } from "../../lib/format";

export type AnomalyStatus = "open" | "ack" | "dismissed" | "resolved";
export type Anomaly = {
  id: string;
  kind: string;
  devid: string;
  entity: string;
  severity: string;
  status: AnomalyStatus;
  score: number;
  observed: number;
  expected: number;
  details: { ratio?: number; samples?: number; target?: string; attempts?: number; targets?: number; users?: string; success?: boolean; value?: string; extra?: string; source?: string; passed?: number; ports?: string; domain?: string; actions?: string; interval?: number; peer?: string; peers?: string; lists?: string; direction?: string; from_cc?: string; cc?: string; known?: string; km?: number; hour?: number; org?: string; channel?: string; app?: string; sources?: number; names?: number; countries?: string; ips?: string; accounts?: string; entered?: string; open?: number; repeats?: number; role?: string; known_source?: boolean; others?: number; now?: number; now_severity?: string; peak_at?: number };
  note: string;
  updated_by: string;
  first_seen: number;
  last_seen: number;
};
export type AnomalyList = { items: Anomaly[]; risk: number; enabled: boolean; last_scan: number; failed: boolean };

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export const isActive = (a: Pick<Anomaly, "status">) => a.status === "open" || a.status === "ack";

const known = (k: string): k is TKey => k in tr;
export const kindTitle = (kind: string, t: T): string => (known(`anom.k.${kind}`) ? t(`anom.k.${kind}` as TKey) : kind);
// Türkçe adın yanında yerleşik İngilizce terim: "Yanal hareket (lateral movement)".
export const kindFull = (kind: string, t: T): string => {
  const k = `anom.k.${kind}.term`;
  const term = known(k) ? t(k) : "";
  return term && term.toLowerCase() !== kindTitle(kind, t).toLowerCase() ? `${kindTitle(kind, t)} (${term})` : kindTitle(kind, t);
};
export const kindText = (kind: string, part: "why" | "do", t: T): string => {
  const k = `anom.k.${kind}.${part}`;
  return known(k) ? t(k) : "";
};
export const ACCOUNT_KINDS = new Set(["impossible_travel", "new_login_country", "odd_hour_login"]);
export const UPLOAD_KINDS = new Set(["upload_spike", "new_upload_dest", "slow_upload"]);
// Bulgunun suçladığı, engellenebilecek adresler; yalnız hedef alınan sunucu ve gezgin çalışan sayılmaz.
export function banTargets(a: Anomaly): string[] {
  const d = a.details;
  if (a.kind === "new_exposure" || a.kind === "outbreak" || ACCOUNT_KINDS.has(a.kind)) return [];
  if (a.kind === "threat_passed") return d.source ? [d.source] : [];
  if (a.kind === "beacon") return d.target ? [d.target] : [];
  if (a.kind === "password_spray") return [...(d.peer ? [d.peer] : []), ...(d.ips ? d.ips.split(", ") : [])];
  if (a.kind.startsWith("intel_")) return d.peer ? [d.peer] : [];
  return [a.entity];
}
export const statusKey = (s: AnomalyStatus): TKey => `anom.st.${s}`;

// Ülke kayıtlarında varlık "src:Brazil" biçimindedir; yalnız ülke adı gösterilir.
export function subject(kind: string, entity: string): string {
  if (kind === "password_spray") {
    const en = getFormatLang() === "en";
    return entity === "admin" ? (en ? "Admin sign-in" : "Yönetim girişi") : en ? "VPN sign-in" : "VPN girişi";
  }
  return kind === "new_country" ? entity.replace(/^(src|dst):/, "") : entity;
}

// Tüm bulgu türleri (istisna formu ve süzgeçler için).
export const KINDS = [
  "compromised_host", "threat_passed", "intel_contact", "intel_inbound", "watchlist_hit", "beacon", "lateral_movement", "dns_tunnel", "config_change", "password_spray", "brute_force", "service_brute", "outbreak", "port_scan", "host_sweep",
  "upload_spike", "new_upload_dest", "slow_upload", "impossible_travel", "new_login_country", "odd_hour_login", "new_admin_source", "new_exposure", "new_threat", "new_country", "deny_spike", "threat_spike", "log_spike", "log_drop", "resource_high",
] as const;

// Karşılaştırma değeri olmayan (tek başına anlamlı) türler.
const NO_BASE = new Set(["new_upload_dest", "new_exposure", "impossible_travel", "new_login_country", "odd_hour_login", "new_admin_source", "new_country", "new_threat", "compromised_host", "threat_passed", "beacon", "config_change", "watchlist_hit", "intel_contact", "intel_inbound"]);
const THRESHOLD = new Set(["port_scan", "host_sweep", "password_spray", "brute_force", "service_brute", "outbreak", "lateral_movement", "dns_tunnel"]);

// Gözlenen değerin yanındaki karşılaştırmanın anlamı türe göre değişir.
export function expectedLabel(kind: string): TKey | null {
  if (NO_BASE.has(kind)) return null;
  return THRESHOLD.has(kind) ? "anom.threshold" : "anom.expected";
}

export function formatObserved(kind: string, n: number): string {
  if (kind === "impossible_travel") return `${formatInt(n)} ${getFormatLang() === "en" ? "min" : "dk"}`;
  if (kind === "odd_hour_login") return `${String(n).padStart(2, "0")}:00`;
  if (UPLOAD_KINDS.has(kind)) return formatBytes(n);
  if (kind === "resource_high") return getFormatLang() === "en" ? `${formatMax1(n)}%` : `%${formatMax1(n)}`;
  return formatInt(Math.round(n));
}

const HOUR = 3_600_000;
const SCAN_SLACK = 3 * 60_000; // kayıt taramanın başında, tarama saati sonunda yazılır; tarama en çok 2 dk sürer

// current etkin bulgunun şu anki durumudur: kayıt en kötü anı tutar. Ölçüm en kötü anla aynıysa, kayıt kapandıysa
// ya da ölçüsü karşılaştırılamayan bir türse null. gone: son taramada artık görülmedi, yakında kapanır.
export function current(a: Anomaly, lastScan: number): { value: number; severity: string; gone: boolean } | null {
  const { now, now_severity } = a.details;
  if (!isActive(a) || NO_BASE.has(a.kind)) return null;
  const gone = lastScan - a.last_seen > SCAN_SLACK;
  if (gone) return { value: 0, severity: a.severity, gone };
  if (now === undefined || (formatObserved(a.kind, now) === formatObserved(a.kind, a.observed) && (now_severity ?? a.severity) === a.severity)) return null;
  return { value: now, severity: now_severity ?? a.severity, gone };
}

// "adres:port" ya da "adres:port/udp" konusunu ayırır; port yoksa konu yalnız adrestir.
export function splitHost(entity: string): { ip: string; port: string } {
  const m = /^(?:\[(.+)\]|([^:]+)):(\d+)(?:\/udp)?$/.exec(entity);
  return m ? { ip: m[1] ?? m[2], port: m[3] } : { ip: entity, port: "" };
}

// Anomaliyi doğuran logları açan Loglar adresi: olayın saatleri, cihazı ve konusu süzülür.
export function logsUrl(a: Anomaly, now: number): string {
  const p = new URLSearchParams();
  p.set("from", String(a.first_seen - HOUR));
  p.set("to", String(Math.max(a.first_seen, Math.min(a.last_seen + HOUR, now))));
  if (a.devid) p.append("devid", a.devid);
  const eq = (field: string, value: string) => value && p.append("f", `${field}:${value}`);
  switch (a.kind) {
    case "deny_spike":
      eq("action", "deny");
      break;
    case "threat_spike":
      p.set("tab", "security");
      break;
    case "resource_high":
      p.set("tab", "system");
      break;
    case "port_scan":
    case "service_brute":
      eq("srcip", a.entity);
      eq("dstip", a.details.target ?? "");
      break;
    case "host_sweep":
      eq("srcip", a.entity);
      eq("dstport", a.details.target ?? "");
      break;
    case "new_upload_dest":
      eq("srcip", a.entity);
      if (a.details.targets === 1) eq("dstip", a.details.peer ?? "");
      break;
    case "slow_upload":
    case "upload_spike":
    case "lateral_movement":
      eq("srcip", a.entity);
      break;
    case "compromised_host":
    case "dns_tunnel":
      eq("srcip", a.entity);
      p.set("tab", "security");
      break;
    case "beacon":
      eq("srcip", a.entity);
      eq("dstip", a.details.target ?? "");
      break;
    case "intel_contact":
    case "intel_inbound": {
      const out = a.kind === "intel_contact";
      eq(out ? "srcip" : "dstip", a.entity);
      // Tek karşı adres varsa ona inilir; alan adı ise serbest arama yapılır.
      if (a.details.targets === 1 && a.details.peer) {
        if (/^[\d.]+$|:/.test(a.details.peer)) eq(out ? "dstip" : "srcip", a.details.peer);
        else p.set("q", a.details.peer);
      }
      break;
    }
    case "new_country":
      eq(a.entity.startsWith("src:") ? "srccountry" : "dstcountry", subject(a.kind, a.entity));
      break;
    case "new_exposure":
      p.set("q", splitHost(a.entity).ip); // log dış adresi ya da çevrilen iç adresi taşıyabilir
      break;
    case "password_spray":
      p.set("tab", a.entity === "vpn" ? "vpn" : "system");
      if (a.entity === "admin") eq("action", "login");
      break;
    case "impossible_travel":
    case "new_login_country":
    case "odd_hour_login":
    case "brute_force":
    case "new_admin_source":
    case "new_threat":
    case "outbreak":
    case "threat_passed":
    case "config_change":
    case "watchlist_hit":
      if (a.entity) p.set("q", a.entity);
      break;
  }
  return `/logs?${p.toString()}`;
}

export type FeedIncident = { id: string; number: number; type: string; severity: string; subject: string };

// Sunucunun İngilizce uyarı başlıkları (backend/internal/alerts/eval.go).
const FEED: [RegExp, TKey][] = [
  [/^Device (.+) silent for (\d+) min$/, "alerts.feed.silent"],
  [/^Collector is down$/, "alerts.feed.collector"],
  [/^Disk full in ~([\d.]+) days$/, "alerts.feed.disk"],
  [/^Attack spike: (\d+) in 5 min$/, "alerts.feed.spike"],
  [/^New unknown sender (.+)$/, "alerts.feed.sender"],
  [/^Search "(.*)": (\d+) logs in (\d+) min$/, "alerts.feed.search"],
];

// Uyarı akışındaki "anomaly:<tür>:<id>" anahtarını çevrilmiş başlığa dönüştürür; diğer uyarıların bilinen başlıkları çevrilir.
export function feedTitle(item: { key: string; title: string; incident?: FeedIncident }, t: T): string {
  const x = item.incident;
  if (x) {
    const on = x.subject.replace(/^user:/, "");
    return `${t("inc.title", { n: x.number })} · ${t(`inc.type.${x.type}` as TKey)}${on ? ` · ${on}` : ""}`;
  }
  const m = /^anomaly:([a-z_]+):/.exec(item.key);
  if (!m) {
    for (const [re, key] of FEED) {
      const f = re.exec(item.title);
      if (f) return t(key, { a: f[1] ?? "", b: f[2] ?? "", c: f[3] ?? "" });
    }
    return item.title;
  }
  const i = item.title.indexOf(": ");
  const ent = i >= 0 ? subject(m[1], item.title.slice(i + 2)) : "";
  return ent ? `${kindTitle(m[1], t)} · ${ent}` : kindTitle(m[1], t);
}
