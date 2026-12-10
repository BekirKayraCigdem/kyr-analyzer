import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import type { Device, Envelope, SystemInfo } from "../../api/types";

const FIX = "config log syslogd setting\n    set mode reliable\nend";

export function UdpWarning({ devices }: { devices: Device[] }) {
  const sys = useQuery({
    queryKey: ["system"],
    queryFn: () => apiGet<Envelope<SystemInfo>>("/api/system"),
    refetchInterval: 30_000,
  });
  const udp = devices.filter((d) => d.transport === "udp");
  if (udp.length === 0) return null;
  const drops = sys.data?.data?.last_24h?.udp_kernel_drops ?? 0;
  return (
    <div className="udp-warning" role="alert" data-testid="udp-warning">
      <strong>UDP ile gönderen cihaz var</strong>
      <p className="udp-devices">{udp.map((d) => d.devname || d.devid).join(", ")}</p>
      <p>UDP'de yük altında paket kaybı engellenemez. Kayıpsız toplama için FortiGate'i TCP reliable moda geçirin:</p>
      <pre>{FIX}</pre>
      {drops > 0 && <p>Son 24 saatte çekirdek {drops} UDP paketini düşürdü.</p>}
    </div>
  );
}
