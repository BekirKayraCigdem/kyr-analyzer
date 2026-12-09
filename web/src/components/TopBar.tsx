import { useQueryClient } from "@tanstack/react-query";
import { useNavigate } from "react-router";
import { apiPost } from "../api/client";
import { CollectorStatus } from "./CollectorStatus";
import { DevicePicker } from "./DevicePicker";
import { ThemeToggle } from "./ThemeToggle";
import { TimeRangePicker } from "./TimeRangePicker";

export function TopBar() {
  const qc = useQueryClient();
  const navigate = useNavigate();

  async function logout() {
    try {
      await apiPost("/api/auth/logout");
    } finally {
      navigate("/login", { replace: true });
      qc.clear();
    }
  }

  return (
    <header className="topbar">
      <TimeRangePicker />
      <DevicePicker />
      <span className="spacer" />
      <CollectorStatus />
      <ThemeToggle />
      <button type="button" onClick={logout}>
        Çıkış
      </button>
    </header>
  );
}
