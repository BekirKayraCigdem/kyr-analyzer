import { useCallback } from "react";
import { useSearchParams } from "react-router";

// IPv4 (nokta-onlu) ya da IPv6 (iki nokta içeren, URL ayrıştırıcısının kabul ettiği) metni.
export function isValidIp(s: string): boolean {
  if (/^\d{1,3}(\.\d{1,3}){3}$/.test(s)) return s.split(".").every((o) => Number(o) <= 255 && (o === "0" || !o.startsWith("0")));
  if (!s.includes(":") || !/^[0-9a-fA-F:.]+$/.test(s)) return false;
  try {
    new URL(`http://[${s}]/`);
    return true;
  } catch {
    return false;
  }
}

// Kart durumu URL'deki ip= parametresindedir; açmak geçmişe girdi ekler (geri düğmesi kartı kapatır).
export function useIpCard() {
  const [search, setSearch] = useSearchParams();
  const raw = search.get("ip");
  const ip = raw && isValidIp(raw) ? raw : null;
  const open = useCallback(
    (v: string) =>
      setSearch((prev) => {
        const p = new URLSearchParams(prev);
        p.set("ip", v);
        return p;
      }),
    [setSearch],
  );
  const close = useCallback(
    () =>
      setSearch(
        (prev) => {
          const p = new URLSearchParams(prev);
          p.delete("ip");
          return p;
        },
        { replace: true },
      ),
    [setSearch],
  );
  return { ip, open, close };
}
