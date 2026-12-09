import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Envelope } from "../../api/types";
import { useGlobalFilter } from "../../lib/useGlobalFilter";

// Göreli aralıklar 60 sn'de bir yenilenir; çıpa da aynı anda ilerler.
export function useOverviewQuery<T>(path: string, extra: Record<string, string> = {}) {
  const { filter, apiParams } = useGlobalFilter();
  const params = new URLSearchParams(apiParams);
  for (const [k, v] of Object.entries(extra)) params.set(k, v);
  return useQuery({
    queryKey: ["overview", path, params.toString()],
    queryFn: () => apiGet<Envelope<T>>(path, params),
    refetchInterval: filter.range ? 60_000 : false,
    retry: false,
  });
}
