import { useQueryClient } from "@tanstack/react-query";
import { ChevronDown, Menu, Search, UserRound } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "react-router";
import { apiPost } from "../api/client";
import { useMe } from "../app/useMe";
import { ChangePasswordDialog } from "../features/account/ChangePasswordDialog";
import { isValidIp, useIpCard } from "../features/ip/useIpCard";
import { useT } from "../i18n";
import { Breadcrumb } from "./Breadcrumb";
import { CommandPalette } from "./CommandPalette";
import { NotificationsBell } from "./NotificationsBell";
import { CollectorStatus } from "./CollectorStatus";
import { DevicePicker } from "./DevicePicker";
import { LangSwitch } from "./LangSwitch";
import { ThemeToggle } from "./ThemeToggle";
import { TimeRangePicker } from "./TimeRangePicker";

export function TopBar({ onMenu, menuOpen = false }: { onMenu?: () => void; menuOpen?: boolean } = {}) {
  const { t } = useT();
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [logoutError, setLogoutError] = useState(false);
  const [menu, setMenu] = useState(false);
  const [changing, setChanging] = useState(false);
  const { me } = useMe();
  const ipCard = useIpCard();
  const [ipText, setIpText] = useState("");
  const [ipError, setIpError] = useState(false);

  async function logout() {
    try {
      await apiPost("/api/auth/logout");
    } catch {
      setLogoutError(true); // çerez silinemedi: oturum açık kalır, kullanıcıya söylenir
      return;
    }
    navigate("/login", { replace: true });
    qc.clear();
  }

  return (
    <header className="topbar">
      {onMenu && (
        <button type="button" className="icon-btn hamburger" aria-label={t("nav.openMenu")} aria-expanded={menuOpen} onClick={onMenu}>
          <Menu size={20} aria-hidden="true" />
        </button>
      )}
      <Breadcrumb />
      <CommandPalette />
      <TimeRangePicker />
      <DevicePicker />
      <form
        className="ip-search"
        onSubmit={(e) => {
          e.preventDefault();
          const v = ipText.trim();
          if (!isValidIp(v)) {
            setIpError(true);
            return;
          }
          setIpError(false);
          ipCard.open(v);
          setIpText("");
        }}
      >
        <Search size={14} aria-hidden="true" className="pointer-events-none absolute left-2.5 top-1/2 -translate-y-1/2 text-muted" />
        <input
          id="ip-search-input"
          type="text"
          className="h-8 w-40 pl-8"
          placeholder={t("topbar.ipSearch")}
          aria-label={t("topbar.ipSearch")}
          value={ipText}
          onChange={(e) => {
            setIpText(e.target.value);
            setIpError(false);
          }}
        />
        {ipError && (
          <span role="alert" className="form-error">
            {t("topbar.ipInvalid")}
          </span>
        )}
      </form>
      <span className="spacer" />
      <CollectorStatus />
      <NotificationsBell />
      <LangSwitch />
      <ThemeToggle />
      {logoutError && (
        <span role="alert" className="form-error">
          {t("topbar.logoutFailed")}
        </span>
      )}
      {me && (
        <div className="user-menu">
          <button type="button" aria-expanded={menu} onClick={() => setMenu((m) => !m)} className="user-btn">
            <span className="avatar" aria-hidden="true">
              {me.username ? me.username.slice(0, 1).toUpperCase() : <UserRound size={14} />}
            </span>
            {me.username}
            <ChevronDown size={14} aria-hidden="true" className="text-muted" />
          </button>
          {menu && (
            <div className="popover user-popover" role="menu">
              <p className="muted">
                {me.username} · <span>{me.role === "yonetici" || me.role === "izleyici" ? t(`role.${me.role}`) : me.role}</span>
              </p>
              <button
                type="button"
                onClick={() => {
                  setMenu(false);
                  setChanging(true);
                }}
              >
                {t("topbar.changePassword")}
              </button>
              <button type="button" onClick={logout}>
                {t("topbar.logout")}
              </button>
            </div>
          )}
        </div>
      )}
      {changing && <ChangePasswordDialog onClose={() => setChanging(false)} />}
    </header>
  );
}
