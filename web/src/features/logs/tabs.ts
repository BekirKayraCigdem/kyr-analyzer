import type { TKey } from "../../i18n";
import type { TypeCount } from "../../api/types";
import { DEFAULT_COLUMNS, type FieldFilter } from "../../lib/logQuery";

export type LogTabId = "all" | "traffic" | "vpn" | "security" | "system" | "user" | "other";
export type TrafficSub = "all" | "forward" | "local";

export type LogTab = {
  id: LogTabId;
  labelKey: TKey;
  types: string[];
  fields: FieldFilter[];
  columns: string[];
  emptyKey?: TKey;
};

const cols = (s: string) => s.split(" ");
const sub = (op: FieldFilter["op"], value: string): FieldFilter => ({ field: "subtype", op, value });

export const LOG_TABS: LogTab[] = [
  { id: "all", labelKey: "nav.logtab.all", types: [], fields: [], columns: DEFAULT_COLUMNS },
  {
    id: "traffic",
    labelKey: "nav.logtab.traffic",
    types: ["traffic"],
    fields: [],
    columns: cols("ts devname srcip src_cc dstip dst_cc dstport service app action sentbyte rcvdbyte policyname"),
  },
  {
    id: "vpn",
    labelKey: "nav.logtab.vpn",
    types: ["event"],
    fields: [sub("eq", "vpn")],
    columns: cols("ts devname action msg extra.vpntunnel extra.xauthuser extra.remip extra.status"),
    emptyKey: "log.vpnEmpty",
  },
  {
    id: "security",
    labelKey: "nav.logtab.security",
    types: ["utm", "anomaly"],
    fields: [],
    columns: cols("ts devname subtype attack virus url severity action srcip dstip"),
  },
  {
    id: "system",
    labelKey: "nav.logtab.system",
    types: ["event"],
    fields: [sub("eq", "system")],
    columns: cols("ts devname level logid msg"),
  },
  {
    id: "user",
    labelKey: "nav.logtab.user",
    types: ["event"],
    fields: [sub("ne", "vpn"), sub("ne", "system")],
    columns: cols("ts devname subtype user action msg"),
  },
  { id: "other", labelKey: "nav.logtab.other", types: ["unparsed"], fields: [], columns: cols("ts source_ip raw_head") },
];

export const tabById = (id: string | null): LogTab => LOG_TABS.find((t) => t.id === id) ?? LOG_TABS[0];

export function parseSub(v: string | null): TrafficSub {
  return v === "forward" || v === "local" ? v : "all";
}

// Sekmenin API ön süzgeçleri (kullanıcı süzgeci değildir; FilterBar'da görünmez).
export function tabFields(tab: LogTab, sub: TrafficSub): FieldFilter[] {
  if (tab.id === "traffic" && sub !== "all") return [{ field: "subtype", op: "eq", value: sub }];
  return tab.fields;
}

export function tabCount(tab: LogTab, counts: TypeCount[]): number {
  let n = 0;
  for (const c of counts) {
    if (tab.types.length > 0 && !tab.types.includes(c.type)) continue;
    const ok = tab.fields.every((f) => (f.field !== "subtype" ? true : f.op === "eq" ? c.subtype === f.value : c.subtype !== f.value));
    if (ok) n += c.count;
  }
  return n;
}
