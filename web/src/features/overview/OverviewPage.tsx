import { ActionBreakdown } from "./ActionBreakdown";
import { EventsChart } from "./EventsChart";
import { KpiCards } from "./KpiCards";
import { TopList } from "./TopList";

export function OverviewPage() {
  return (
    <section className="page overview">
      <h2>Genel Bakış</h2>
      <KpiCards />
      <EventsChart />
      <div className="grid">
        <TopList title="Kaynak IP (trafik)" dim="srcip" metric="bytes" />
        <TopList title="Hedef IP (trafik)" dim="dstip" metric="bytes" />
        <TopList title="Uygulama" dim="app" metric="logs" />
        <TopList title="Hedef ülke" dim="dstcountry" metric="logs" />
        <ActionBreakdown />
      </div>
    </section>
  );
}
