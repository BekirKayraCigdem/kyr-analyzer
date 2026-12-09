// Göreli aralıkların ortak "şimdi" çıpası: dakikaya yuvarlanır, tüm tüketiciler aynı değeri görür.
const MINUTE = 60_000;
const floorMinute = (t: number) => Math.floor(t / MINUTE) * MINUTE;

let anchor = floorMinute(Date.now());
const listeners = new Set<() => void>();
let timer: ReturnType<typeof setInterval> | null = null;

export function refreshAnchor(): void {
  const next = floorMinute(Date.now());
  if (next === anchor) return;
  anchor = next;
  listeners.forEach((l) => l());
}

export function getAnchor(): number {
  return anchor;
}

export function subscribeAnchor(l: () => void): () => void {
  listeners.add(l);
  if (!timer) timer = setInterval(refreshAnchor, MINUTE);
  refreshAnchor();
  return () => {
    listeners.delete(l);
    if (listeners.size === 0 && timer) {
      clearInterval(timer);
      timer = null;
    }
  };
}
