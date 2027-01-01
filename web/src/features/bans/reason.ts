import type { TKey } from "../../i18n";
import { kindTitle } from "../anomalies/anomaly";

type T = (key: TKey, vars?: Record<string, string | number>) => string;

// Engelin nedeni bir bulgu türü ya da türden bağımsız kurallardan biridir.
export const reasonTitle = (kind: string, t: T): string => (kind === "incident" || kind === "attacks" || kind === "network" || kind === "intel" ? t(`bans.by.${kind}`) : kindTitle(kind, t));
