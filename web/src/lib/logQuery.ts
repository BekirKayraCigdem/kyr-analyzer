import type { TKey } from "../i18n";

export type FieldFilter = { field: string; op: "eq" | "ne"; value: string };
export type LogQueryState = { filters: FieldFilter[]; q: string; cols: string[] };

// backend/internal/query/filter.go allowedFields (sabit kopya).
export const FILTER_FIELDS: { name: string }[] = [
  { name: "action" },
  { name: "type" },
  { name: "logid" },
  { name: "subtype" },
  { name: "level" },
  { name: "policyname" },
  { name: "service" },
  { name: "srcintf" },
  { name: "dstintf" },
  { name: "srcintfrole" },
  { name: "dstintfrole" },
  { name: "srccountry" },
  { name: "dstcountry" },
  { name: "app" },
  { name: "appcat" },
  { name: "user" },
  { name: "hostname" },
  { name: "url" },
  { name: "attack" },
  { name: "severity" },
  { name: "virus" },
  { name: "crlevel" },
  { name: "trandisp" },
  { name: "srcip" },
  { name: "dstip" },
  { name: "transip" },
  { name: "source_ip" },
  { name: "policyid" },
  { name: "srcport" },
  { name: "dstport" },
  { name: "trans_port" },
  { name: "proto" },
  { name: "sessionid" },
  { name: "src_cc" },
  { name: "dst_cc" },
  { name: "src_asn" },
  { name: "dst_asn" },
  { name: "extra.vpntunnel" },
  { name: "extra.tunnelid" },
  { name: "extra.tunneltype" },
  { name: "extra.remip" },
  { name: "extra.locip" },
  { name: "extra.xauthuser" },
  { name: "extra.xauthgroup" },
  { name: "extra.assignip" },
  { name: "extra.status" },
  { name: "extra.reason" },
];

// backend/internal/store/logs.go logColKinds (sabit kopya).
export const LOG_COLUMNS: string[] = [
  "ts", "received_at",
  "srcip", "dstip", "transip", "source_ip",
  "policyid", "srcport", "dstport", "trans_port", "proto", "sessionid",
  "crscore", "craction", "duration",
  "sentbyte", "rcvdbyte", "sentpkt", "rcvdpkt", "sentdelta", "rcvddelta",
  "devid", "devname", "vd", "logid", "type", "subtype", "level", "action", "policyname", "poluuid", "service",
  "srcintf", "dstintf", "srcintfrole", "dstintfrole", "srccountry", "dstcountry", "app", "appcat", "user",
  "hostname", "url", "attack", "severity", "virus", "crlevel", "msg", "trandisp", "transport",
  "src_cc", "dst_cc", "src_asn", "dst_asn", "src_org", "dst_org",
  "extra.vpntunnel", "extra.tunnelid", "extra.tunneltype", "extra.remip", "extra.locip", "extra.xauthuser", "extra.xauthgroup", "extra.assignip", "extra.status", "extra.reason",
  "raw_head",
];

// backend defaultLogColumns.
export const DEFAULT_COLUMNS: string[] =
  "ts devname vd type subtype level action srcip srcport dstip dstport service app msg".split(" ");

const LABELLED = new Set([...FILTER_FIELDS.map((f) => f.name), "src_org", "dst_org", "raw_head"]);
// Etiketi olan alan/sütunlar için sözlük anahtarı (field.<ad>); yoksa undefined.
export const columnLabelKey = (name: string): TKey | undefined => (LABELLED.has(name) ? (`field.${name}` as TKey) : undefined);
export const columnLabel = (name: string, t: (k: TKey) => string): string => {
  const k = columnLabelKey(name);
  return k ? t(k) : name;
};

const fieldSet = new Set(FILTER_FIELDS.map((f) => f.name));
const colSet = new Set(LOG_COLUMNS);

function parseFilter(raw: string): FieldFilter | null {
  const i = raw.indexOf(":");
  if (i <= 0) return null;
  let field = raw.slice(0, i);
  const value = raw.slice(i + 1);
  let op: FieldFilter["op"] = "eq";
  if (field.endsWith("!")) {
    op = "ne";
    field = field.slice(0, -1);
  }
  if (!fieldSet.has(field) || value === "") return null;
  return { field, op, value };
}

export function parseLogQuery(search: URLSearchParams): LogQueryState {
  const filters = search.getAll("f").map(parseFilter).filter((f): f is FieldFilter => f !== null);
  const cols = (search.get("cols") ?? "").split(",").filter((c) => colSet.has(c));
  return { filters, q: search.get("q") ?? "", cols };
}

const fString = (f: FieldFilter) => `${f.field}${f.op === "ne" ? "!" : ""}:${f.value}`;

function apply(p: URLSearchParams, s: LogQueryState, colsKey: string) {
  for (const f of s.filters) p.append("f", fString(f));
  if (s.q !== "") p.set("q", s.q);
  if (s.cols.length > 0) p.set(colsKey, s.cols.join(","));
}

export function logQueryToSearch(s: LogQueryState, base: URLSearchParams): URLSearchParams {
  const p = new URLSearchParams(base);
  p.delete("f");
  p.delete("q");
  p.delete("cols");
  apply(p, s, "cols");
  return p;
}

export function logQueryToApiParams(s: LogQueryState, globalApiParams: URLSearchParams): URLSearchParams {
  const p = new URLSearchParams(globalApiParams);
  for (const k of ["f", "q", "columns"]) p.delete(k);
  apply(p, s, "columns");
  return p;
}
