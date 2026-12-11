export type FieldFilter = { field: string; op: "eq" | "ne"; value: string };
export type LogQueryState = { filters: FieldFilter[]; q: string; cols: string[] };

// backend/internal/query/filter.go allowedFields (sabit kopya).
export const FILTER_FIELDS: { name: string; label: string }[] = [
  { name: "action", label: "Aksiyon" },
  { name: "type", label: "Tür" },
  { name: "logid", label: "Log ID" },
  { name: "subtype", label: "Alt tür" },
  { name: "level", label: "Seviye" },
  { name: "policyname", label: "Politika adı" },
  { name: "service", label: "Servis" },
  { name: "srcintf", label: "Kaynak arayüz" },
  { name: "dstintf", label: "Hedef arayüz" },
  { name: "srcintfrole", label: "Kaynak arayüz rolü" },
  { name: "dstintfrole", label: "Hedef arayüz rolü" },
  { name: "srccountry", label: "Kaynak ülke" },
  { name: "dstcountry", label: "Hedef ülke" },
  { name: "app", label: "Uygulama" },
  { name: "appcat", label: "Uygulama kategorisi" },
  { name: "user", label: "Kullanıcı" },
  { name: "hostname", label: "Ana makine adı" },
  { name: "url", label: "URL" },
  { name: "attack", label: "Saldırı" },
  { name: "severity", label: "Önem" },
  { name: "virus", label: "Virüs" },
  { name: "crlevel", label: "Risk seviyesi" },
  { name: "trandisp", label: "NAT türü" },
  { name: "srcip", label: "Kaynak IP" },
  { name: "dstip", label: "Hedef IP" },
  { name: "transip", label: "NAT IP" },
  { name: "source_ip", label: "Gönderen IP" },
  { name: "policyid", label: "Politika ID" },
  { name: "srcport", label: "Kaynak port" },
  { name: "dstport", label: "Hedef port" },
  { name: "trans_port", label: "NAT port" },
  { name: "proto", label: "Protokol" },
  { name: "sessionid", label: "Oturum ID" },
  { name: "src_cc", label: "Kaynak ülke (DB-IP)" },
  { name: "dst_cc", label: "Hedef ülke (DB-IP)" },
  { name: "src_asn", label: "Kaynak ASN" },
  { name: "dst_asn", label: "Hedef ASN" },
  { name: "extra.vpntunnel", label: "VPN tüneli" },
  { name: "extra.tunnelid", label: "Tünel ID" },
  { name: "extra.tunneltype", label: "Tünel türü" },
  { name: "extra.remip", label: "Uzak IP" },
  { name: "extra.locip", label: "Yerel IP" },
  { name: "extra.xauthuser", label: "VPN kullanıcısı" },
  { name: "extra.xauthgroup", label: "VPN grubu" },
  { name: "extra.assignip", label: "Atanan IP" },
  { name: "extra.status", label: "Durum" },
  { name: "extra.reason", label: "Neden" },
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

const EXTRA_LABELS: Record<string, string> = { src_org: "Kaynak kurum", dst_org: "Hedef kurum", raw_head: "Ham satır (ilk 300)" };
export const columnLabel = (name: string): string =>
  FILTER_FIELDS.find((f) => f.name === name)?.label ?? EXTRA_LABELS[name] ?? name;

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
