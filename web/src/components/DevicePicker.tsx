import { useEffect, useRef, useState } from "react";
import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../api/client";
import type { Device, Envelope } from "../api/types";
import { useGlobalFilter } from "../lib/useGlobalFilter";

export function DevicePicker() {
  const [open, setOpen] = useState(false);
  const root = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (!open) return;
    const close = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) setOpen(false);
    };
    document.addEventListener("pointerdown", close);
    return () => document.removeEventListener("pointerdown", close);
  }, [open]);
  const { filter, setDevids } = useGlobalFilter();
  const devices = useQuery({
    queryKey: ["devices"],
    queryFn: () => apiGet<Envelope<Device[]>>("/api/devices"),
  });
  const list = devices.data?.data ?? [];
  const sel = filter.devids;
  const name = (id: string) => {
    const d = list.find((x) => x.devid === id);
    return d?.devname || id;
  };
  const label = sel.length === 0 ? "Tüm cihazlar" : sel.length === 1 ? name(sel[0]) : `${sel.length} cihaz`;

  const toggle = (id: string) => setDevids(sel.includes(id) ? sel.filter((x) => x !== id) : [...sel, id]);

  return (
    <div ref={root} className="device-picker" onKeyDown={(e) => e.key === "Escape" && setOpen(false)}>
      <button type="button" aria-expanded={open} onClick={() => setOpen((o) => !o)}>
        Cihaz: {label}
      </button>
      {open && (
        <div className="popover" role="group" aria-label="Cihaz seçimi">
          <label>
            <input type="checkbox" checked={sel.length === 0} onChange={() => setDevids([])} />
            Tüm cihazlar
          </label>
          {list.map((d) => (
            <label key={d.devid}>
              <input type="checkbox" checked={sel.includes(d.devid)} onChange={() => toggle(d.devid)} />
              {d.devname || d.devid}
            </label>
          ))}
          {devices.isError && <p className="muted">Cihaz listesi alınamadı.</p>}
        </div>
      )}
    </div>
  );
}
