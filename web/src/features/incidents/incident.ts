import type { TKey } from "../../i18n";
import type { Anomaly } from "../anomalies/anomaly";
import { TACTICS, techniqueOf, type Tactic } from "../anomalies/mitre";

export type IncidentStatus = "new" | "investigating" | "closed";
export type Resolution = "handled" | "false_positive" | "quiet";
export type Incident = {
  id: string;
  number: number;
  type: string;
  subject: string;
  severity: string;
  status: IncidentStatus;
  resolution: Resolution | "";
  assignee: string;
  kinds: string[];
  devids: string[];
  findings: number;
  first_seen: number;
  last_seen: number;
};
export type Step = { at: number; by: string; kind: string; text: string };
export type IncidentDetail = Incident & { actors: string[]; victims: string[]; anomalies: Anomaly[]; history: Step[]; previous: Incident[] };
export type Attack = { src: string; dst: string; signature: string; severity: string; events: number; passed: number; first: number; last: number };

export const INCIDENTS = "/api/incidents";
export const typeKey = (type: string) => `inc.type.${type}` as TKey;
export const STATUS_VARIANT = { new: "danger", investigating: "warning", closed: "neutral" } as const;

type T = (key: TKey, vars?: Record<string, string | number>) => string;

export const statusText = (x: Pick<Incident, "status" | "resolution">, t: T): string =>
  x.status === "closed" && x.resolution ? `${t("inc.st.closed")}: ${t(`inc.res.${x.resolution}`)}` : t(`inc.st.${x.status}`);

// "user:ali" bağı kullanıcı adıdır; kalanlar adrestir.
export const userOf = (key: string): string | null => (key.startsWith("user:") ? key.slice(5) : null);
export const keyText = (key: string) => userOf(key) ?? key;

const PRIVATE = /^(10\.|192\.168\.|172\.(1[6-9]|2\d|3[01])\.|f[cd])/i;

// Engelleme penceresine yazılacak adresler: dış adres varsa yalnız onlar; iç cihazı engellemek ancak
// olayda dış adres yoksa önerilir.
export function bannable(actors: string[]): string[] {
  const ips = actors.filter((k) => userOf(k) === null);
  const outside = ips.filter((ip) => !PRIVATE.test(ip));
  return outside.length ? outside : ips;
}

// Yanlış alarm kapatılırken eklenecek istisnalar: tür, cihaz ve konu başına bir tane. Parola saldırısının konusu
// giriş noktasıdır; istisnası bütün saldırıları gizlerdi.
export function exceptionsOf(list: Anomaly[]): { kind: string; devid: string; values: string[] }[] {
  const by = new Map<string, { kind: string; devid: string; values: string[] }>();
  for (const a of list) if (a.entity && a.kind !== "password_spray") by.set(`${a.kind}|${a.devid}|${a.entity}`, { kind: a.kind, devid: a.devid, values: [a.entity] });
  return [...by.values()];
}

// Olayın geçtiği ATT&CK aşamaları, saldırı sırasıyla.
export function tacticsOf(kinds: string[]): Tactic[] {
  const on = new Set(kinds.map((k) => techniqueOf(k)?.tactic));
  return TACTICS.filter((x) => on.has(x));
}

export type TimelineRow = { key: string; at: number } & ({ anomaly: Anomaly } | { attack: Attack });

// Bulgular ve saldırı kayıtları tek çizelgede, eskiden yeniye.
export function timeline(anomalies: Anomaly[], attacks: Attack[]): TimelineRow[] {
  return [
    ...anomalies.map((anomaly) => ({ key: anomaly.id, at: anomaly.first_seen, anomaly })),
    ...attacks.map((attack, i) => ({ key: `s${i}`, at: attack.first, attack })),
  ].sort((a, b) => a.at - b.at);
}

export function stepText(s: Step, t: T): string {
  switch (s.kind) {
    case "created":
      return t("inc.h.created");
    case "reopened":
      return t("inc.h.reopened");
    case "assign":
      return s.text ? t("inc.h.assign", { u: s.text }) : t("inc.h.unassign");
    case "status": {
      const [status, resolution = ""] = s.text.split(":");
      return statusText({ status: status as IncidentStatus, resolution: resolution as Resolution | "" }, t);
    }
  }
  return s.text;
}

const HOUR = 3_600_000;

// Olayın konusuna ait logları açar: adres süzülür, kullanıcı adı aranır.
export function incidentLogsUrl(x: Pick<Incident, "subject" | "devids" | "first_seen" | "last_seen">, now: number): string {
  const p = new URLSearchParams({ from: String(x.first_seen - HOUR), to: String(Math.max(x.first_seen, Math.min(x.last_seen + HOUR, now))) });
  for (const d of x.devids) p.append("devid", d);
  const user = userOf(x.subject);
  if (user !== null) p.set("q", user);
  else if (x.subject) p.append("f", `srcip:${x.subject}`);
  return `/logs?${p.toString()}`;
}
