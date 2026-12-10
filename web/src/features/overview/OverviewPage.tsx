import type { Device } from "../../api/types";
import { UdpWarning } from "../devices/UdpWarning";
import { useDevices } from "../devices/useDevices";
import { ActionBreakdown } from "./ActionBreakdown";
import { EventsChart } from "./EventsChart";
import { KpiCards } from "./KpiCards";
import { TopList } from "./TopList";

const NO_DEVICES: Device[] = [];

export function OverviewPage() {
  const devs = useDevices();
  return (
    <section className="page overview">
      <h2>Genel Bakış</h2>
      <UdpWarning devices={devs.data?.data ?? NO_DEVICES} />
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
