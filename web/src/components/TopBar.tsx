import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { apiPost } from "../api/client";
import { ROLE_LABEL, useMe } from "../app/useMe";
import { ChangePasswordDialog } from "../features/account/ChangePasswordDialog";
import { CollectorStatus } from "./CollectorStatus";
import { DevicePicker } from "./DevicePicker";
import { ThemeToggle } from "./ThemeToggle";
import { TimeRangePicker } from "./TimeRangePicker";

export function TopBar() {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [logoutError, setLogoutError] = useState(false);
  const [menu, setMenu] = useState(false);
  const [changing, setChanging] = useState(false);
  const { me } = useMe();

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
      <TimeRangePicker />
      <DevicePicker />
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
