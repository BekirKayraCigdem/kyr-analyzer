import { isValidIp, useIpCard } from "./useIpCard";

// Tıklanınca IP kartını açar; boş, "::" ya da geçerli IP olmayan değerler düz metin kalır.
export function IpLink({ ip }: { ip: string }) {
  const { open } = useIpCard();
  if (ip === "" || ip === "::" || !isValidIp(ip)) return <>{ip === "" ? "—" : ip}</>;
  return (
    <button
      type="button"
      className="ip-link"
      onClick={(e) => {
        e.stopPropagation();
        open(ip);
      }}
    >
      {ip}
    </button>
  );
}
