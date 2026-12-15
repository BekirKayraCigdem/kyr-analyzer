import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../api/client";
import type { Me } from "../api/types";

// ["me"] sorgusu AuthGate ile paylaşılır; rol buradan okunur.
export function useMe() {
  const q = useQuery({
    queryKey: ["me"],
    queryFn: async () => (await apiGet<{ data: Me }>("/api/auth/me")).data,
    retry: false,
  });
  const me = q.data;
  return { ...q, me, isAdmin: me?.role === "yonetici", isViewer: me?.role === "izleyici" };
}
