import { ChevronDown, ChevronRight, PanelLeftClose, PanelLeftOpen, ShieldAlert, UserRound } from "lucide-react";
import { useEffect, useRef, useState } from "react";
import { Link, NavLink, useLocation } from "react-router";
import { useMe } from "../app/useMe";
import { useT, type TKey } from "../i18n";
import { GROUPS, isActivePath } from "./navModel";
import { filterToSearch } from "../lib/filter";
import { useGlobalFilter } from "../lib/useGlobalFilter";

const OPEN_KEY = "kyr.nav.open";
// Kullanıcı seçmedikçe açık gelen gruplar; bulunulan sayfanın grubu ayrıca açılır.
const OPEN_FIRST = ["general", "threat"];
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
  const { isAdmin, me } = useMe();
  const { t } = useT();
  const loc = useLocation();
  const [openMap, setOpenMap] = useState<Record<string, boolean>>(readOpen);
  const [collapsedPref, setCollapsed] = useState(readCollapsed);
  const narrow = useIsNarrow();
  const collapsed = collapsedPref && !narrow; // çekmecede her zaman etiketli görünür
  const activeGroupId = GROUPS.find((g) => g.items.some((it) => isActivePath(loc.pathname, it)))?.id;
  useEffect(() => {
    // etkin rotanın grubu rota değişince açılır; kullanıcı sonradan kapatabilir
    if (activeGroupId) setOpenMap((m) => (m[activeGroupId] ? m : { ...m, [activeGroupId]: true }));
  }, [activeGroupId, loc.pathname]);
  const navRef = useRef<HTMLElement>(null);
  useEffect(() => {
    // uzun menüde bulunulan sayfa görünür kalır
    navRef.current?.querySelector(".nav-link.active")?.scrollIntoView?.({ block: "nearest" });
  }, [loc.pathname, openMap]);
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
    save(OPEN_KEY, JSON.stringify({ ...readOpen(), [id]: !open })); // gezinirken kendiliğinden açılanlar kaydedilmez
  }

  function toggleCollapsed() {
    setCollapsed(!collapsedPref);
    save(COLLAPSED_KEY, collapsedPref ? "0" : "1");
  }

  function focusIp() {
    onNavigate?.();
    const el = document.getElementById("ip-search-input");
    if (el) el.focus();
    else window.dispatchEvent(new Event("kyr-open-more")); // dar ekran: IP arama "Daha fazla" menüsündedir
  }

  const label = (text: string) => (collapsed ? null : <span className="nav-label">{text}</span>);
  const tip = (text: string) => (collapsed ? { title: text, "aria-label": text } : {});

  return (
    <nav
      ref={navRef}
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
      </div>
      {GROUPS.map((g) => {
        const open = openMap[g.id] ?? OPEN_FIRST.includes(g.id);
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
      <div className="sidebar-foot">
        <span className="sidebar-user" title={me?.username} aria-label={me ? `${t("nav.account")}: ${me.username}` : undefined} role={me ? "img" : undefined}>
          <span className="avatar" aria-hidden="true">
            {me ? me.username.slice(0, 1).toUpperCase() : <UserRound size={16} />}
          </span>
          {!collapsed && me && <span className="sidebar-user-name">{me.username}</span>}
        </span>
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
    </nav>
  );
}
