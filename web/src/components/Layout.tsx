import { useEffect, useRef, useState } from "react";
import { Outlet, useLocation } from "react-router";
import { HostNamesProvider } from "../features/ip/HostNames";
import { IpCard } from "../features/ip/IpCard";
import { Sidebar } from "./Sidebar";
import { TopBar } from "./TopBar";
import { Toaster } from "./ui/toaster";

export function Layout() {
  const [drawer, setDrawer] = useState(false);
  const { pathname } = useLocation();
  const wasOpen = useRef(false);

  useEffect(() => setDrawer(false), [pathname]); // rota değişince çekmece kapanır

  useEffect(() => {
    // odak: açılınca ilk bağlantıya, kapanınca hamburgere
    if (drawer) {
      document.querySelector<HTMLElement>("nav.sidebar a, nav.sidebar button:not(.collapse-toggle)")?.focus();
    } else if (wasOpen.current) {
      document.querySelector<HTMLElement>(".hamburger")?.focus();
    }
    wasOpen.current = drawer;
  }, [drawer]);

  useEffect(() => {
    if (!drawer) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setDrawer(false);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [drawer]);

  return (
    <HostNamesProvider>
      <div className="layout">
        <Sidebar drawerOpen={drawer} onNavigate={() => setDrawer(false)} />
        {drawer && <div className="nav-backdrop" data-testid="nav-backdrop" onClick={() => setDrawer(false)} />}
        <div className="main">
          <TopBar onMenu={() => setDrawer((d) => !d)} menuOpen={drawer} />
          <main className="content mx-auto w-full max-w-[var(--content-max)]">
            <Outlet />
          </main>
        </div>
        <IpCard />
        <Toaster />
      </div>
    </HostNamesProvider>
  );
}
