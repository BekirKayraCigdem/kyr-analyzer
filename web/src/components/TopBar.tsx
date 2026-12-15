import { useQueryClient } from "@tanstack/react-query";
import { Menu } from "lucide-react";
import { useState } from "react";
import { useNavigate } from "react-router";
import { apiPost } from "../api/client";
import { ROLE_LABEL, useMe } from "../app/useMe";
import { ChangePasswordDialog } from "../features/account/ChangePasswordDialog";
import { isValidIp, useIpCard } from "../features/ip/useIpCard";
import { CollectorStatus } from "./CollectorStatus";
import { DevicePicker } from "./DevicePicker";
import { ThemeToggle } from "./ThemeToggle";
import { TimeRangePicker } from "./TimeRangePicker";

export function TopBar({ onMenu, menuOpen = false }: { onMenu?: () => void; menuOpen?: boolean } = {}) {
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
        <button type="button" className="icon-btn hamburger" aria-label="Menüyü aç" aria-expanded={menuOpen} onClick={onMenu}>
          <Menu size={20} aria-hidden="true" />
        </button>
      )}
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
        <input
          id="ip-search-input"
          type="text"
          placeholder="IP sorgula"
          aria-label="IP sorgula"
          value={ipText}
          onChange={(e) => {
            setIpText(e.target.value);
            setIpError(false);
          }}
        />
        {ipError && (
          <span role="alert" className="form-error">
            Geçerli bir IP adresi girin
          </span>
        )}
      </form>
      <span className="spacer" />
      <CollectorStatus />
      <ThemeToggle />
      {logoutError && (
        <span role="alert" className="form-error">
          Çıkış yapılamadı
        </span>
      )}
      {me && (
        <div className="user-menu">
          <button type="button" aria-expanded={menu} onClick={() => setMenu((m) => !m)}>
            {me.username}
          </button>
          {menu && (
            <div className="popover user-popover" role="menu">
              <p className="muted">
                {me.username} · <span>{ROLE_LABEL[me.role] ?? me.role}</span>
              </p>
              <button
                type="button"
                onClick={() => {
                  setMenu(false);
                  setChanging(true);
                }}
              >
                Parolamı değiştir
              </button>
              <button type="button" onClick={logout}>
                Çıkış
              </button>
            </div>
          )}
        </div>
      )}
      {changing && <ChangePasswordDialog onClose={() => setChanging(false)} />}
    </header>
  );
}
