import { useQueryClient } from "@tanstack/react-query";
import { useState } from "react";
import { useNavigate } from "react-router";
import { apiPost } from "../api/client";
import { CollectorStatus } from "./CollectorStatus";
import { DevicePicker } from "./DevicePicker";
import { ThemeToggle } from "./ThemeToggle";
import { TimeRangePicker } from "./TimeRangePicker";

export function TopBar() {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const [logoutError, setLogoutError] = useState(false);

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
      <button type="button" onClick={logout}>
        Çıkış
      </button>
    </header>
  );
}
