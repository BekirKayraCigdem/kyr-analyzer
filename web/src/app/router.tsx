import { useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Route, Routes, useLocation, useNavigate } from "react-router";
import { onUnauthorized } from "../api/client";
import { Layout } from "../components/Layout";
import { Placeholder } from "../components/Placeholder";
import { OverviewPage } from "../features/overview/OverviewPage";
import { LogsPage } from "../features/logs/LogsPage";
import { ThreatsPage } from "../features/threats/ThreatsPage";
import { DevicesPage } from "../features/devices/DevicesPage";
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
            <Route index element={<OverviewPage />} />
            <Route path="logs" element={<LogsPage />} />
            <Route path="threats" element={<ThreatsPage />} />
            <Route path="devices" element={<DevicesPage />} />
            <Route path="settings" element={<Placeholder title="Ayarlar" />} />
          </Route>
        </Route>
      </Routes>
    </>
  );
}
