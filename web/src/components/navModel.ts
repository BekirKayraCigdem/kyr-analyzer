import {
  Activity,
  FileDiff,
  FileText,
  Ban,
  Crosshair,
  DoorOpen,
  Globe,
  Globe2,
  KeyRound,
  LayoutDashboard,
  LayoutGrid,
  ListChecks,
  MonitorX,
  type LucideIcon,
  Radar,
  RefreshCw,
  Router,
  ScrollText,
  Settings,
  ShieldAlert,
  ShieldCheck,
  Siren,
  Upload,
  UserRoundCheck,
} from "lucide-react";
import type { TKey } from "../i18n";
import { LOG_TABS } from "../features/logs/tabs";

export type Sub = { id: string; label: TKey; adminOnly?: boolean };
export type Item = { key: string; to?: string; label: TKey; icon: LucideIcon; end?: boolean; subs?: Sub[]; action?: "ip" };
export type Group = { id: string; label: TKey; items: Item[] };

export const SETTINGS_SUBS: Sub[] = [
  { id: "general", label: "nav.sub.general" },
  { id: "storage", label: "nav.sub.storage" },
  { id: "users", label: "nav.sub.users", adminOnly: true },
  { id: "backups", label: "nav.sub.backups", adminOnly: true },
  { id: "directory", label: "nav.sub.directory", adminOnly: true },
  { id: "alerts", label: "nav.sub.alerts", adminOnly: true },
  { id: "sessions", label: "nav.sub.sessions", adminOnly: true },
  { id: "audit", label: "nav.sub.audit", adminOnly: true },
];

export const GROUPS: Group[] = [
  {
    id: "general",
    label: "nav.group.general",
    items: [
      { key: "overview", to: "/", label: "nav.overview", icon: LayoutDashboard, end: true },
      { key: "board", to: "/panel", label: "nav.board", icon: LayoutGrid },
      { key: "reports", to: "/reports", label: "nav.reports", icon: FileText },
    ],
  },
  {
    id: "threat",
    label: "nav.group.threat",
    items: [
      { key: "incidents", to: "/incidents", label: "nav.incidents", icon: Siren },
      { key: "anomalies", to: "/anomalies", label: "nav.anomalies", icon: Radar },
      { key: "threats", to: "/threats", label: "nav.threats", icon: ShieldAlert },
      { key: "attackers", to: "/attackers", label: "nav.attackers", icon: Crosshair },
      { key: "bans", to: "/bans", label: "nav.bans", icon: Ban },
    ],
  },
  {
    id: "risk",
    label: "nav.group.risk",
    items: [
      { key: "posture", to: "/posture", label: "nav.posture", icon: ShieldCheck },
      { key: "hostrisk", to: "/hosts", label: "nav.hostrisk", icon: MonitorX },
      { key: "exposed", to: "/exposed", label: "nav.exposed", icon: DoorOpen },
      { key: "uploads", to: "/uploads", label: "nav.uploads", icon: Upload },
      { key: "accounts", to: "/accounts", label: "nav.accounts", icon: UserRoundCheck },
    ],
  },
  {
    id: "traffic",
    label: "nav.group.traffic",
    items: [
      { key: "logs", to: "/logs", label: "nav.logs", icon: ScrollText, subs: LOG_TABS.map((t) => ({ id: t.id, label: `nav.logtab.${t.id}` as TKey })) },
      { key: "web", to: "/web", label: "nav.web", icon: Globe2 },
      { key: "vpn", to: "/vpn", label: "nav.vpn", icon: KeyRound },
      { key: "ip", label: "nav.ip", icon: Globe, action: "ip" },
    ],
  },
  {
    id: "firewall",
    label: "nav.group.firewall",
    items: [
      { key: "devices", to: "/devices", label: "nav.devices", icon: Router },
      { key: "health", to: "/health", label: "nav.health", icon: Activity },
      { key: "policies", to: "/policies", label: "nav.policies", icon: ListChecks },
      { key: "changes", to: "/changes", label: "nav.changes", icon: FileDiff },
    ],
  },
  {
    id: "admin",
    label: "nav.group.admin",
    items: [
      { key: "settings", to: "/settings", label: "nav.settings", icon: Settings, subs: SETTINGS_SUBS },
      { key: "update", to: "/update", label: "nav.update", icon: RefreshCw },
    ],
  },
];

export const isActivePath = (pathname: string, it: Item) =>
  it.to !== undefined && (it.end ? pathname === it.to : pathname === it.to || pathname.startsWith(`${it.to}/`));

export function findRoute(pathname: string): { group: Group; item: Item } | null {
  for (const group of GROUPS) {
    for (const item of group.items) if (isActivePath(pathname, item)) return { group, item };
  }
  return null;
}
