import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Device, Envelope, SeriesPoint, SettingsState, UnknownSender } from "../../api/types";
import { HOURS, hourStartOf } from "./activity";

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

// Son 24 saatin cihaz başına etkinliği. Küresel zaman/cihaz filtresinden bağımsızdır; saat sınırına
// hizalı `from` ile 24 kova tam olur; anahtar yalnız saatte bir değişir (önbellekte kayıt birikmez),
// güncellik refetchInterval ile sağlanır ve `to` her istekte dakikaya yuvarlanarak güncel alınır.
export function useDeviceActivity(now: number) {
  const from = hourStartOf(now) - (HOURS - 1) * 3_600_000;
  const to = Math.floor(now / 60_000) * 60_000;
  return useQuery({
    queryKey: ["devices-activity", from],
    queryFn: () => apiGet<Envelope<SeriesPoint[]>>("/api/stats/timeseries", new URLSearchParams({ from: String(from), to: String(to), group: "devid" })),
    placeholderData: keepPreviousData,
    refetchInterval: 60_000,
    retry: false,
  });
}
