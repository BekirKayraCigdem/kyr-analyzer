import { keepPreviousData, useQuery } from "@tanstack/react-query";
import { apiGet } from "../api/client";
import type { Envelope } from "../api/types";
import { useGlobalFilter } from "../lib/useGlobalFilter";

// Göreli aralıklarda ortak çıpa 60 sn'de bir ilerler, anahtar değişir ve yenileme tetiklenir;
// keepPreviousData önceki veriyi gösterdiği için kutular titremez.
// ignoreDevices: küresel cihaz filtresini (devid) sorguya katma (ör. cihaz başına sayılar).
export function useOverviewQuery<T>(path: string, extra: Record<string, string> = {}, opts: { ignoreDevices?: boolean } = {}) {
  const { apiParams } = useGlobalFilter();
  const params = new URLSearchParams(apiParams);
  if (opts.ignoreDevices) params.delete("devid");
  for (const [k, v] of Object.entries(extra)) params.set(k, v);
  return useQuery({
    queryKey: ["overview", path, params.toString()],
    queryFn: () => apiGet<Envelope<T>>(path, params),
    placeholderData: keepPreviousData,
    retry: false,
  });
}
