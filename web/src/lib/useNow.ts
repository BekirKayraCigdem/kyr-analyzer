import { useEffect, useState } from "react";

// Her intervalMs'te güncellenen şimdiki zaman (epoch ms); göreli süreler ve rozetler bayatlamaz.
export function useNow(intervalMs: number): number {
  const [now, setNow] = useState(() => Date.now());
  useEffect(() => {
    const id = setInterval(() => setNow(Date.now()), intervalMs);
    return () => clearInterval(id);
  }, [intervalMs]);
  return now;
}
