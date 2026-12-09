import { useEffect, useRef } from "react";
import { useQueryClient } from "@tanstack/react-query";
import { Route, Routes, useLocation, useNavigate } from "react-router";
import { onUnauthorized } from "../api/client";
import { Layout } from "../components/Layout";
import { Placeholder } from "../components/Placeholder";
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
            {/* Görev 4 bu yer tutucuyu Genel bakış sayfasıyla değiştirir. */}
            <Route index element={<Placeholder title="Genel bakış" note="Yakında." />} />
            <Route path="logs" element={<Placeholder title="Loglar" />} />
            <Route path="threats" element={<Placeholder title="Tehditler" />} />
            <Route path="devices" element={<Placeholder title="Cihazlar" />} />
            <Route path="settings" element={<Placeholder title="Ayarlar" />} />
          </Route>
        </Route>
      </Routes>
    </>
  );
}
