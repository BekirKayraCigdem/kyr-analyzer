import { isValidIp } from "../features/ip/useIpCard";

export type Identity = { key: string; name: string; host: string };

// Kişinin başlığı: AD adı, yoksa bilgisayar adı, yoksa hesap ya da adres. Kalan bilgi alt satıra düşer.
export function userLabel(u: Identity): { title: string; sub: string } {
  if (u.name) return { title: u.name, sub: [u.key, u.host].filter(Boolean).join(" · ") };
  if (u.host && isValidIp(u.key)) return { title: u.host, sub: u.key };
  return { title: u.key, sub: u.host };
}
