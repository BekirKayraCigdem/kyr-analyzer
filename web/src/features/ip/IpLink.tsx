import { useHostName } from "./HostNames";
import { isValidIp, useIpCard } from "./useIpCard";

// Tıklanınca IP kartını açar, bilinen cihaz adını yanına yazar (bare: ad zaten başka yerde yazılıysa yazmaz); boş, "::" ya da geçerli IP olmayan değerler düz metin kalır.
export function IpLink({ ip, bare = false }: { ip: string; bare?: boolean }) {
  const { open } = useIpCard();
  const name = useHostName()(ip);
  if (ip === "" || ip === "::" || !isValidIp(ip)) return <>{ip === "" ? "—" : ip}</>;
  const link = (
    <button
      type="button"
      className="ip-link mono cursor-pointer rounded border-0 bg-transparent p-0 text-xs text-accent-text underline shadow-none hover:bg-transparent focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent"
      onClick={(e) => {
        e.stopPropagation();
        open(ip);
      }}
    >
      {ip}
    </button>
  );
  if (bare || !name) return link;
  return (
    <span className="inline-flex max-w-full items-baseline gap-1.5">
      {link}
      <span title={name} className="max-w-36 truncate font-sans text-xs text-muted">{name}</span>
    </span>
  );
}
