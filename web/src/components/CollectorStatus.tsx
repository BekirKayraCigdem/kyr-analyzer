import { useQuery } from "@tanstack/react-query";
import { apiGet } from "../api/client";
import type { Envelope, SystemInfo } from "../api/types";

export function CollectorStatus() {
  const sys = useQuery({
    queryKey: ["system"],
    queryFn: () => apiGet<Envelope<SystemInfo>>("/api/system"),
    refetchInterval: 30_000,
  });
  if (sys.isError) return <span className="collector muted">collector durumu alınamadı</span>;
  if (!sys.data) return null;
  if (!sys.data.data.collector_alive) {
    return (
      <span role="alert" className="collector dead">
        collector yanıt vermiyor
      </span>
    );
  }
  return <span className="collector ok">collector çalışıyor</span>;
}
