import { useEffect, useRef, useState } from "react";

export const LIVE_STEPS = [5, 10, 30, 60] as const; // saniye

// Canlı izleme: her `seconds` saniyede bir `onTick` çağrılır. Sekme gizliyken, önceki istek sürerken ya da okuyucu
// listenin başında değilken (paused true) atlanır; yoksa okunan satırlar yerinden oynar.
export function useLive(seconds: number, o: { busy: () => boolean; paused: () => boolean; onTick: () => void }): boolean {
  const opts = useRef(o);
  opts.current = o;
  const [waiting, setWaiting] = useState(false);
  useEffect(() => {
    setWaiting(false);
    if (!seconds) return;
    const id = setInterval(() => {
      if (document.hidden) return;
      const p = opts.current.paused();
      setWaiting(p);
      if (!p && !opts.current.busy()) opts.current.onTick();
    }, seconds * 1000);
    return () => clearInterval(id);
  }, [seconds]);
  return waiting;
}

// freshCount yeni listede öncekinde olmayan kayıtların sayısıdır. Hiç ortak kayıt yoksa arada sayfaya sığmayan kayıt da olabilir.
export function freshCount(prev: string[], next: string[]): { n: number; more: boolean } {
  const old = new Set(prev);
  const n = next.filter((id) => !old.has(id)).length;
  return { n, more: prev.length > 0 && next.length > 0 && n === next.length };
}
