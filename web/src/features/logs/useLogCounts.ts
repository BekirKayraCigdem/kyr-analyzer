import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { TypeCount } from "../../api/types";
import { useGlobalFilter } from "../../lib/useGlobalFilter";

// Son 24 saatin tür/alt tür sayımı; seçili cihazlara uyar, seçili aralığa uymaz.
export function useLogCounts() {
  const { filter } = useGlobalFilter();
  const params = new URLSearchParams(filter.devids.map((d) => ["devid", d]));
  return useQuery({
    queryKey: ["log-counts", params.toString()],
    queryFn: () => apiGet<{ data: TypeCount[] }>("/api/logs/counts", params).then((r) => r.data),
    refetchInterval: 60_000,
  });
}
