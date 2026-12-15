import type { ReactNode } from "react";
import type { Lang } from "../../i18n";
import { countryFlag, countryName } from "./country";
import { IpLink } from "./IpLink";

export const IP_COLUMNS = new Set(["srcip", "dstip", "transip", "source_ip"]);
export const DBIP_COLUMNS = new Set(["src_cc", "dst_cc", "src_asn", "dst_asn", "src_org", "dst_org"]);

// Log tablosu hücre süslemesi; null dönerse varsayılan metin kullanılır.
export function renderLogCell(col: string, v: unknown, lang?: Lang): ReactNode {
  if (IP_COLUMNS.has(col) && typeof v === "string" && v !== "") return <IpLink ip={v} />;
  if ((col === "src_cc" || col === "dst_cc") && typeof v === "string") {
    const f = countryFlag(v);
    return `${f ? `${f} ` : ""}${countryName(v, lang)}`;
  }
  return null;
}
