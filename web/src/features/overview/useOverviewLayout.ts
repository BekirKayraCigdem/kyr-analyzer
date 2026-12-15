import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { useMemo } from "react";
import { apiDelete, apiGet, apiPut } from "../../api/client";
import type { Envelope } from "../../api/types";
import { DEFAULT_LAYOUT, sanitizeLayout, type Layout } from "./layout";

const PATH = "/api/me/prefs/overview";
const KEY = ["prefs", "overview"] as const;

export function useOverviewLayout(): {
  layout: Layout;
  isError: boolean;
  isLoading: boolean;
  save: (l: Layout) => Promise<void>;
  reset: () => Promise<void>;
} {
  const qc = useQueryClient();
  const q = useQuery({ queryKey: KEY, queryFn: () => apiGet<Envelope<unknown>>(PATH) });
  const saveM = useMutation({
    mutationFn: (l: Layout) => apiPut(PATH, l),
    onSuccess: (_d, l) => {
      qc.setQueryData(KEY, { data: l });
      void qc.invalidateQueries({ queryKey: KEY });
    },
  });
  const resetM = useMutation({
    mutationFn: () => apiDelete(PATH),
    onSuccess: () => {
      qc.setQueryData(KEY, { data: null });
      void qc.invalidateQueries({ queryKey: KEY });
    },
  });

  const raw = q.isError ? null : (q.data?.data ?? null);
  const layout = useMemo(() => (raw == null ? DEFAULT_LAYOUT : sanitizeLayout(raw)), [raw]);
  return {
    layout,
    isError: q.isError,
    isLoading: q.isLoading,
    save: (l) => saveM.mutateAsync(l),
    reset: () => resetM.mutateAsync(),
  };
}
