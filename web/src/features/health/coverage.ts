import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Device, Envelope } from "../../api/types";

export const FAMILIES = ["traffic", "denied", "threat", "web", "dns", "vpn", "system"] as const;
export type Family = (typeof FAMILIES)[number];
export type DeviceCoverage = Partial<Record<Family, { count: number; last: number }>>;
export type Coverage = { days: number; devices: Record<string, DeviceCoverage> };

const DAY = 86_400_000;

export function useCoverage() {
  return useQuery({ queryKey: ["coverage"], queryFn: () => apiGet<Envelope<Coverage>>("/api/coverage", new URLSearchParams()), staleTime: 5 * 60_000, retry: false });
}

// blindDevices trafik gönderdiği hâlde saldırı kaydı hiç göndermeyen cihazlardır. Yeni eklenen cihaz bir gün beklenir.
export function blindDevices(devices: Device[], c: Coverage | undefined, now: number): Device[] {
  return devices.filter((d) => {
    const f = c?.devices?.[d.devid];
    return d.status !== "blocked" && !!f?.traffic && !f.threat && now - d.first_seen > DAY;
  });
}
