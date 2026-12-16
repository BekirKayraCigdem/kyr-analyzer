import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Device, SettingsState, UnknownSender } from "../../api/types";

// Cihaz listesi küresel filtreden bağımsızdır; aralık ne olursa olsun 60 sn'de bir yenilenir.
// Aynı sorgu anahtarı Cihazlar ve Genel Bakış sayfalarında önbelleği paylaşır.
export function useDevices(enabled = true) {
  return useQuery({
    queryKey: ["devices"],
    queryFn: () => apiGet<{ data: Device[] }>("/api/devices"),
    refetchInterval: 60_000,
    enabled,
    placeholderData: keepPreviousData,
    retry: false,
  });
}

export function useUnknownSenders() {
  return useQuery({
    queryKey: ["devices-unknown"],
    queryFn: () => apiGet<{ data: UnknownSender[] }>("/api/devices/unknown"),
    refetchInterval: 60_000,
    retry: false,
  });
}

export const devicePath = (devid: string) => `/api/devices/${encodeURIComponent(devid)}`;

// Kabul modu ["settings"] sorgusunu Ayarlar sayfasıyla paylaşır.
export function useSettingsState() {
  return useQuery({
    queryKey: ["settings"],
    queryFn: () => apiGet<{ data: SettingsState }>("/api/settings"),
    refetchInterval: 5000,
    retry: false,
  });
}

export function useAcceptMode(): string {
  const q = useSettingsState();
  return String(q.data?.data?.values["devices.accept_mode"] ?? "auto");
}
