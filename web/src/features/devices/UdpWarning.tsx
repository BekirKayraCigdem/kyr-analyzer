import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../../api/client";
import { formatInt } from "../../lib/format";
import { useT } from "../../i18n";
import type { Device, Envelope, SystemInfo } from "../../api/types";

const FIX = "config log syslogd setting\n    set mode reliable\nend";

export function UdpWarning({ devices }: { devices: Device[] }) {
  const { t } = useT();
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
      <strong>{t("devices.udp.title")}</strong>
      <p className="udp-devices">{udp.map((d) => d.devname || d.devid).join(", ")}</p>
      <p>{t("devices.udp.body")}</p>
      <pre>{FIX}</pre>
      {drops > 0 && <p>{t("devices.udp.drops", { n: formatInt(drops) })}</p>}
    </div>
  );
}
