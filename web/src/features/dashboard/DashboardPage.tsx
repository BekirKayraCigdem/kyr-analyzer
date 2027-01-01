import { useEffect } from "react";
import { LayoutDashboard } from "lucide-react";
import { useLocation } from "react-router";
import { PageHeader } from "../../components/ui/page-header";
import { TooltipProvider } from "../../components/ui/tooltip";
import { useOverviewQuery } from "../../components/useOverviewQuery";
import type { Summary } from "../../api/types";
import { useT } from "../../i18n";
import { formatInt } from "../../lib/format";
import { AlertFeed } from "./AlertFeed";
import { DevicesTable } from "./DevicesTable";
import { KpiRow } from "./KpiRow";
import { MainChart } from "./MainChart";
import { TodayPanel } from "../today/TodayPanel";

export function DashboardPage() {
  const { t } = useT();
  const { hash } = useLocation();
  const logs = useOverviewQuery<Summary>("/api/stats/summary").data?.data.logs;

  // /#alerts (bildirim zilinin "Tümünü gör" bağlantısı) uyarı akışına kaydırır.
  useEffect(() => {
    if (hash === "#alerts") document.getElementById("alerts")?.scrollIntoView({ block: "start" });
  }, [hash]);

  return (
    <TooltipProvider delayDuration={200}>
      <section className="page min-w-0">
        <PageHeader icon={LayoutDashboard} title={t("nav.overview")} summary={logs === undefined ? undefined : t("dash.summary", { n: formatInt(logs) })} />
        <TodayPanel />
        <KpiRow />
        {/* 1280 px ve üstü: grafik + sağda akış; daha dar: akış grafiğin altına iner. */}
        <div className="grid min-w-0 grid-cols-1 gap-4 min-[1280px]:grid-cols-[minmax(0,1fr)_360px]">
          <MainChart />
          <AlertFeed />
        </div>
        <DevicesTable />
      </section>
    </TooltipProvider>
  );
}
