import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { TypeCount } from "../../api/types";

// Son 24 saatin tür/alt tür sayımı; sekme sayıları ve sayfa toplamı aynı önbelleği paylaşır.
export function useLogCounts() {
  return useQuery({
    queryKey: ["log-counts"],
    queryFn: () => apiGet<{ data: TypeCount[] }>("/api/logs/counts").then((r) => r.data),
    refetchInterval: 60_000,
  });
}
