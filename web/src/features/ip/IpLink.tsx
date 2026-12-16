import { isValidIp, useIpCard } from "./useIpCard";

// Tıklanınca IP kartını açar; boş, "::" ya da geçerli IP olmayan değerler düz metin kalır.
export function IpLink({ ip }: { ip: string }) {
  const { open } = useIpCard();
  if (ip === "" || ip === "::" || !isValidIp(ip)) return <>{ip === "" ? "—" : ip}</>;
  return (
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
}
