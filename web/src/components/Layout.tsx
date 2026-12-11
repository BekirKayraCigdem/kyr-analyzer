import { Outlet } from "react-router";
import { IpCard } from "../features/ip/IpCard";
import { Sidebar } from "./Sidebar";
import { TopBar } from "./TopBar";

export function Layout() {
  return (
    <div className="layout">
      <Sidebar />
      <div className="main">
        <TopBar />
        <main className="content">
          <Outlet />
        </main>
      </div>
      <IpCard />
    </div>
  );
}
