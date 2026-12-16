import {
  ChevronDown,
  ChevronRight,
  Globe,
  LayoutDashboard,
  type LucideIcon,
  PanelLeftClose,
  PanelLeftOpen,
  RefreshCw,
  Router,
  ScrollText,
  Settings,
  ShieldAlert,
} from "lucide-react";
import { useEffect, useState } from "react";
import { Link, NavLink, useLocation } from "react-router";
import { useMe } from "../app/useMe";
import { useT, type TKey } from "../i18n";
import { LOG_TABS } from "../features/logs/tabs";
import { filterToSearch } from "../lib/filter";
import { useGlobalFilter } from "../lib/useGlobalFilter";

type Sub = { id: string; label: TKey; adminOnly?: boolean };
type Item = { key: string; to?: string; label: TKey; icon: LucideIcon; end?: boolean; subs?: Sub[]; action?: "ip" };
type Group = { id: string; label: TKey; items: Item[] };

const SETTINGS_SUBS: Sub[] = [
  { id: "general", label: "nav.sub.general" },
  { id: "users", label: "nav.sub.users", adminOnly: true },
  { id: "backups", label: "nav.sub.backups", adminOnly: true },
  { id: "alerts", label: "nav.sub.alerts", adminOnly: true },
];

const GROUPS: Group[] = [
  {
    id: "monitor",
    label: "nav.group.monitor",
    items: [
      { key: "overview", to: "/", label: "nav.overview", icon: LayoutDashboard, end: true },
      { key: "logs", to: "/logs", label: "nav.logs", icon: ScrollText, subs: LOG_TABS.map((t) => ({ id: t.id, label: `nav.logtab.${t.id}` as TKey })) },
      { key: "threats", to: "/threats", label: "nav.threats", icon: ShieldAlert },
    ],
  },
  {
    id: "network",
    label: "nav.group.network",
    items: [
      { key: "devices", to: "/devices", label: "nav.devices", icon: Router },
      { key: "ip", label: "nav.ip", icon: Globe, action: "ip" },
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

const OPEN_KEY = "kyr.nav.open";
const COLLAPSED_KEY = "kyr.nav.collapsed";

function readOpen(): Record<string, boolean> {
  try {
    const v = JSON.parse(localStorage.getItem(OPEN_KEY) ?? "{}");
    return v && typeof v === "object" && !Array.isArray(v) ? v : {};
  } catch {
    return {};
  }
}

function readCollapsed(): boolean {
  try {
    return localStorage.getItem(COLLAPSED_KEY) === "1";
  } catch {
    return false;
  }
}

function save(key: string, value: string) {
  try {
    localStorage.setItem(key, value);
  } catch {
    // depolama kapalı: durum yalnız oturum boyunca tutulur
  }
}

const isActivePath = (pathname: string, it: Item) =>
  it.to !== undefined && (it.end ? pathname === it.to : pathname === it.to || pathname.startsWith(`${it.to}/`));

const NARROW_QUERY = "(max-width: 900px)";

// Dar ekranda kenar menü çekmece olarak çalışır; CSS ile aynı eşik.
export function useIsNarrow(): boolean {
  const get = () => typeof window.matchMedia === "function" && window.matchMedia(NARROW_QUERY).matches;
  const [narrow, setNarrow] = useState(get);
  useEffect(() => {
    if (typeof window.matchMedia !== "function") return;
    const mq = window.matchMedia(NARROW_QUERY);
    const on = () => setNarrow(mq.matches);
    on();
    mq.addEventListener?.("change", on);
    return () => mq.removeEventListener?.("change", on);
  }, []);
  return narrow;
}

export function Sidebar({ drawerOpen = false, onNavigate }: { drawerOpen?: boolean; onNavigate?: () => void }) {
  const { filter } = useGlobalFilter();
  const { isAdmin } = useMe();
  const { t } = useT();
  const loc = useLocation();
  const [openMap, setOpenMap] = useState<Record<string, boolean>>(readOpen);
  const [collapsedPref, setCollapsed] = useState(readCollapsed);
  const narrow = useIsNarrow();
  const collapsed = collapsedPref && !narrow; // çekmecede her zaman etiketli görünür
  const activeGroupId = GROUPS.find((g) => g.items.some((it) => isActivePath(loc.pathname, it)))?.id;
  useEffect(() => {
    // etkin rotanın grubu rota değişince açılır; kullanıcı sonradan kapatabilir
    if (activeGroupId) setOpenMap((m) => (m[activeGroupId] === false ? { ...m, [activeGroupId]: true } : m));
  }, [activeGroupId, loc.pathname]);
  const filterSearch = filterToSearch(filter);
  const search = `?${filterSearch.toString()}`; // sayfa değişince filtre korunur
  const currentTab = new URLSearchParams(loc.search).get("tab");

  const withTab = (pathname: string, tab: string | null) => {
    const p = new URLSearchParams(filterSearch);
    if (tab) p.set("tab", tab);
    return { pathname, search: `?${p.toString()}` };
  };

  function toggleGroup(id: string, open: boolean) {
    const next = { ...openMap, [id]: !open };
    setOpenMap(next);
    save(OPEN_KEY, JSON.stringify(next));
  }

  function toggleCollapsed() {
    setCollapsed(!collapsedPref);
    save(COLLAPSED_KEY, collapsedPref ? "0" : "1");
  }

  function focusIp() {
    onNavigate?.();
    document.getElementById("ip-search-input")?.focus();
  }

  const label = (text: string) => (collapsed ? null : <span className="nav-label">{text}</span>);
  const tip = (text: string) => (collapsed ? { title: text, "aria-label": text } : {});

  return (
    <nav
      className={`sidebar${collapsed ? " collapsed" : ""}${drawerOpen ? " drawer-open" : ""}`}
      aria-label={t("nav.main")}
      inert={narrow && !drawerOpen}
      onClick={(e) => {
        if ((e.target as HTMLElement).closest("a")) onNavigate?.();
      }}
    >
      <div className="sidebar-head">
        <div className="brand">
          <ShieldAlert size={20} aria-hidden="true" className="brand-mark" />
          {label("kyr-analyzer")}
        </div>
        <button
          type="button"
          className="icon-btn collapse-toggle"
          aria-label={collapsed ? t("nav.expand") : t("nav.collapse")}
          title={collapsed ? t("nav.expand") : t("nav.collapse")}
          onClick={toggleCollapsed}
        >
          {collapsed ? <PanelLeftOpen size={18} aria-hidden="true" /> : <PanelLeftClose size={18} aria-hidden="true" />}
        </button>
      </div>
      {GROUPS.map((g) => {
        const open = openMap[g.id] !== false;
        return (
          <div className="nav-group" key={g.id}>
            {collapsed ? (
              <div className="nav-divider" aria-hidden="true" />
            ) : (
              <button
                type="button"
                className="nav-group-head"
                aria-expanded={open}
                aria-controls={`nav-g-${g.id}`}
                onClick={() => toggleGroup(g.id, open)}
              >
                {open ? <ChevronDown size={14} aria-hidden="true" /> : <ChevronRight size={14} aria-hidden="true" />}
                <span>{t(g.label)}</span>
              </button>
            )}
            {(open || collapsed) && (
              <div className="nav-items" id={`nav-g-${g.id}`}>
                {g.items.map((it) => {
                  const Icon = it.icon;
                  if (it.action === "ip") {
                    return (
                      <button key={it.key} type="button" className="nav-link" onClick={focusIp} {...tip(t(it.label))}>
                        <Icon size={18} aria-hidden="true" />
                        {label(t(it.label))}
                      </button>
                    );
                  }
                  const here = isActivePath(loc.pathname, it);
                  const subs = (it.subs ?? []).filter((s) => !s.adminOnly || isAdmin);
                  return (
                    <div className="nav-entry" key={it.key}>
                      <NavLink
                        className="nav-link"
                        to={{ pathname: it.to, search }}
                        end={it.end}
                        {...tip(t(it.label))}
                      >
                        <Icon size={18} aria-hidden="true" />
                        {label(t(it.label))}
                      </NavLink>
                      {here && !collapsed && subs.length > 0 && (
                        <div className="nav-subs">
                          {subs.map((s) => {
                            const isDefault = s.id === subs[0].id;
                            const on = currentTab === s.id || (currentTab === null && isDefault && loc.pathname !== "/settings/users") || (it.key === "settings" && loc.pathname === "/settings/users" && s.id === "users");
                            const to = withTab(it.to!, isDefault ? null : s.id);
                            return (
                              <Link key={s.id} className={`nav-sub${on ? " active" : ""}`} to={to} aria-current={on ? "page" : undefined}>
                                {t(s.label)}
                              </Link>
                            );
                          })}
                        </div>
                      )}
                    </div>
                  );
                })}
              </div>
            )}
          </div>
        );
      })}
    </nav>
  );
}
