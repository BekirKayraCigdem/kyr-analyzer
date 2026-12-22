import { createContext, useContext, type ReactNode } from "react";
import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";

const NONE: Record<string, string> = {};
const Names = createContext(NONE);

// Yerel adreslerin cihaz adları (AD, DNS ya da FortiGate kaydı) bir kez alınır, her adresin yanında kullanılır.
export function HostNamesProvider({ children }: { children: ReactNode }) {
  const q = useQuery({
    queryKey: ["hosts"],
    queryFn: () => apiGet<{ data: Record<string, string> }>("/api/hosts"),
    staleTime: 5 * 60_000,
    refetchInterval: 5 * 60_000,
    retry: false,
  });
  return <Names.Provider value={q.data?.data ?? NONE}>{children}</Names.Provider>;
}

// Adresin bilinen adı; yoksa boş metin.
export function useHostName(): (ip: string) => string {
  const names = useContext(Names);
  return (ip) => (Object.hasOwn(names, ip) ? names[ip] : "");
}
