import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Device } from "../../api/types";

// Cihaz listesi küresel filtreden bağımsızdır; aralık ne olursa olsun 60 sn'de bir yenilenir.
// Aynı sorgu anahtarı Cihazlar ve Genel Bakış sayfalarında önbelleği paylaşır.
export function useDevices() {
  return useQuery({
    queryKey: ["devices"],
    queryFn: () => apiGet<{ data: Device[] }>("/api/devices"),
    refetchInterval: 60_000,
    placeholderData: keepPreviousData,
    retry: false,
  });
}
