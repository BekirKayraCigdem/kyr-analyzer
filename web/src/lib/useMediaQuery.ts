import { useSyncExternalStore } from "react";

// Ortam sorgusu eşleşmesi. matchMedia yoksa (jsdom) `fallback` döner; böylece testler masaüstü yerleşimiyle çalışır.
export function useMediaQuery(query: string, fallback = true): boolean {
  return useSyncExternalStore(
    (cb) => {
      if (typeof window.matchMedia !== "function") return () => {};
      const mq = window.matchMedia(query);
      mq.addEventListener?.("change", cb);
      return () => mq.removeEventListener?.("change", cb);
    },
    () => (typeof window.matchMedia === "function" ? window.matchMedia(query).matches : fallback),
    () => fallback,
  );
}
