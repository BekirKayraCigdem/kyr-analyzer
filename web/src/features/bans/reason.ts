import type { TKey } from "../../i18n";
import { kindTitle } from "../anomalies/anomaly";

type T = (key: TKey, vars?: Record<string, string | number>) => string;

// Engelin nedeni bir bulgu türü, açık bir olay ya da yinelenen ağır saldırıdır.
export const reasonTitle = (kind: string, t: T): string => (kind === "incident" || kind === "attacks" ? t(`bans.by.${kind}`) : kindTitle(kind, t));
