import { NavLink } from "react-router";
import { filterToSearch } from "../lib/filter";
import { useGlobalFilter } from "../lib/useGlobalFilter";

const ITEMS: [string, string][] = [
  ["/", "Genel bakış"],
  ["/logs", "Loglar"],
  ["/threats", "Tehditler"],
  ["/devices", "Cihazlar"],
  ["/settings", "Ayarlar"],
  ["/update", "Güncelleme"],
];

export function Sidebar() {
  const { filter } = useGlobalFilter();
  const search = `?${filterToSearch(filter).toString()}`; // sayfa değişince filtre korunur
  return (
    <nav className="sidebar" aria-label="Ana menü">
      <div className="brand">kyr-analyzer</div>
      {ITEMS.map(([to, label]) => (
        <NavLink key={to} to={{ pathname: to, search }} end={to === "/"}>
          {label}
        </NavLink>
      ))}
    </nav>
  );
}
