import { useQuery } from "@tanstack/react-query";
import { useT } from "../i18n";
import { apiGet } from "../api/client";
import type { Envelope, SystemInfo } from "../api/types";

export function CollectorStatus() {
  const { t } = useT();
  const sys = useQuery({
    queryKey: ["system"],
    queryFn: () => apiGet<Envelope<SystemInfo>>("/api/system"),
    refetchInterval: 30_000,
  });
  if (sys.isError) return <span className="collector muted" title={t("collector.unknown")}><span className="max-sm:sr-only">{t("collector.unknown")}</span></span>;
  if (!sys.data) return null;
  if (!sys.data.data.collector_alive) {
    return (
      <span role="alert" className="collector dead">
        <span className="max-sm:sr-only">{t("collector.dead")}</span>
      </span>
    );
  }
  return <span className="collector ok" title={t("collector.ok")}><span className="max-sm:sr-only">{t("collector.ok")}</span></span>;
}
