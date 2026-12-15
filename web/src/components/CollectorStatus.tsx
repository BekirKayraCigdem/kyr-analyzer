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
  if (sys.isError) return <span className="collector muted">{t("collector.unknown")}</span>;
  if (!sys.data) return null;
  if (!sys.data.data.collector_alive) {
    return (
      <span role="alert" className="collector dead">
        {t("collector.dead")}
      </span>
    );
  }
  return <span className="collector ok">{t("collector.ok")}</span>;
}
