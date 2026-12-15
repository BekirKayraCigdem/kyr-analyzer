import { useEffect, useState } from "react";
import { Outlet, useLocation } from "react-router";
import { IpCard } from "../features/ip/IpCard";
import { Sidebar } from "./Sidebar";
import { TopBar } from "./TopBar";

export function Layout() {
  const [drawer, setDrawer] = useState(false);
  const { pathname } = useLocation();

  useEffect(() => setDrawer(false), [pathname]); // rota değişince çekmece kapanır

  useEffect(() => {
    if (!drawer) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key === "Escape") setDrawer(false);
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, [drawer]);

  return (
    <div className="layout">
      <Sidebar drawerOpen={drawer} onNavigate={() => setDrawer(false)} />
      {drawer && <div className="nav-backdrop" data-testid="nav-backdrop" onClick={() => setDrawer(false)} />}
      <div className="main">
        <TopBar onMenu={() => setDrawer((d) => !d)} menuOpen={drawer} />
        <main className="content">
          <Outlet />
        </main>
      </div>
      <IpCard />
    </div>
  );
}
