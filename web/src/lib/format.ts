const nf = (digits: number) =>
  new Intl.NumberFormat("tr-TR", { minimumFractionDigits: digits, maximumFractionDigits: digits });
const nf0 = nf(0);
const nf1 = nf(1);
const nf2 = nf(2);

// Intl bazı sürümlerde NBSP üretir; birimden önce düz boşluk kullanılır.
const sp = (s: string) => s.replace(/[  ]/g, " ");

export function formatBytes(n: number): string {
  const units = ["B", "KB", "MB", "GB", "TB"];
  let v = Math.abs(n);
  let i = 0;
  while (v >= 1024 && i < units.length - 1) {
    v /= 1024;
    i++;
  }
  const sign = n < 0 ? "-" : "";
  return sp(`${sign}${i === 0 ? nf0.format(v) : nf1.format(v)} ${units[i]}`);
}

export function formatCount(n: number): string {
  const steps: [number, string][] = [
    [1e9, "Mr"],
    [1e6, "Mn"],
    [1e3, "bin"],
  ];
  for (const [base, unit] of steps) {
    if (Math.abs(n) >= base) return sp(`${nf1.format(n / base)} ${unit}`);
  }
  return sp(nf0.format(n));
}

export function formatRate(eps: number): string {
  return sp(nf2.format(eps));
}

const DAY = 86_400_000;

export function formatTime(ms: number, step?: number): string {
  const d = new Date(ms);
  if (step !== undefined && step >= DAY) {
    return d.toLocaleDateString("tr-TR", { day: "2-digit", month: "2-digit", year: "numeric" });
  }
  return d.toLocaleTimeString("tr-TR", { hour: "2-digit", minute: "2-digit", hour12: false });
}
