import { useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Route, Routes, useLocation, useNavigate } from "react-router";
import { onUnauthorized } from "../api/client";
import { Layout } from "../components/Layout";
import { DashboardPage } from "../features/dashboard/DashboardPage";
import { OverviewPage } from "../features/overview/OverviewPage";
import { LogsPage } from "../features/logs/LogsPage";
import { ThreatsPage } from "../features/threats/ThreatsPage";
import { DevicesPage } from "../features/devices/DevicesPage";
import { SettingsPage } from "../features/settings/SettingsPage";
import { UpdatePage } from "../features/update/UpdatePage";
import { LoginPage } from "../features/login/LoginPage";
import { AuthGate } from "./AuthGate";

// Herhangi bir istek 401 alırsa önbelleği temizleyip giriş ekranına döner.
export function SessionGuard() {
  const qc = useQueryClient();
  const navigate = useNavigate();
  const loc = useLocation();
  const here = useRef(loc);
  here.current = loc;

  useEffect(() => {
    onUnauthorized(() => {
      const { pathname, search } = here.current;
      if (pathname !== "/login") {
        navigate(`/login?next=${encodeURIComponent(pathname + search)}`, { replace: true });
      }
      qc.clear();
    });
  }, [navigate, qc]);
  return null;
}

export function AppRoutes() {
  return (
    <>
      <SessionGuard />
      <Routes>
        <Route path="/login" element={<LoginPage />} />
        <Route element={<AuthGate />}>
          <Route element={<Layout />}>
            <Route index element={<DashboardPage />} />
            <Route path="panel" element={<OverviewPage />} />
            <Route path="logs" element={<LogsPage />} />
            <Route path="threats" element={<ThreatsPage />} />
            <Route path="devices" element={<DevicesPage />} />
            <Route path="settings" element={<SettingsPage />} />
            <Route path="update" element={<UpdatePage />} />
            <Route path="settings/users" element={<SettingsPage initialTab="users" />} />
          </Route>
        </Route>
      </Routes>
    </>
  );
}
