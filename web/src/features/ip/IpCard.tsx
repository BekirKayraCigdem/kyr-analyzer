import { lazy, Suspense } from "react";
import { useIpCard } from "./useIpCard";

// Kart gövdesi (Sheet, harita, BarList) yalnız bir IP açılınca yüklenir; ana pakette yer tutmaz.
const IpCardBody = lazy(() => import("./IpCardBody").then((m) => ({ default: m.IpCardBody })));

export function IpCard() {
  const { ip, close } = useIpCard();
  if (!ip) return null;
  return (
    <Suspense fallback={null}>
      <IpCardBody ip={ip} onClose={close} />
    </Suspense>
  );
}
