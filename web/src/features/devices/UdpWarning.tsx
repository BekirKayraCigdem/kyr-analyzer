import { AlertTriangle } from "lucide-react";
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
    <div className="grid gap-2 rounded-card border border-warning/60 bg-warning/10 p-4 text-sm" role="alert" data-testid="udp-warning">
      <strong className="flex items-center gap-2"><AlertTriangle size={16} aria-hidden="true" className="text-warning" />{t("devices.udp.title")}</strong>
      <p className="udp-devices m-0 mono text-xs">{udp.map((d) => d.devname || d.devid).join(", ")}</p>
      {udp.some((d) => d.vendor !== "paloalto") && (
        <>
          <p className="m-0">{t("devices.udp.body")}</p>
          <pre className="m-0 overflow-x-auto rounded-control bg-surface-2 p-3 text-xs">{FIX}</pre>
        </>
      )}
      {udp.some((d) => d.vendor === "paloalto") && <p className="m-0">{t("devices.udp.pan")}</p>}
      {drops > 0 && <p className="m-0">{t("devices.udp.drops", { n: formatInt(drops) })}</p>}
    </div>
  );
}
