import type { ReactNode } from "react";
import { ActionBreakdown } from "../ActionBreakdown";
import { EventsChart } from "../EventsChart";
import { KpiCards } from "../KpiCards";
import { CATALOG, type Widget } from "../layout";
import { TopList, type TopMetric } from "../TopList";
import { DevicesWidget } from "./DevicesWidget";
import { LogTabsWidget } from "./LogTabsWidget";
import { RecentWidget } from "./RecentWidget";
import { SystemWidget } from "./SystemWidget";
import { ThreatsWidget } from "./ThreatsWidget";

const str = (v: unknown, d: string) => (typeof v === "string" ? v : d);
const num = (v: unknown, d: number) => (typeof v === "number" ? v : d);

// Katalog varsayılanları, widget'ın kendi opts'unun altında kalır. Başlık yoksa bileşen
// kendi varsayılanını (bugünkü sayfadaki başlık) kullanır; katalog adı yalnız "Widget ekle" listesindedir.
export function renderWidget(w: Widget): ReactNode {
  const cat = CATALOG[w.type];
  const title = w.title; // yoksa her bileşen kendi varsayılan başlığını kullanır
  const o = { ...cat.defaultOpts, ...w.opts };
  switch (w.type) {
    case "kpis":
      return <KpiCards key={w.id} />;
    case "events":
      return <EventsChart key={w.id} title={title} />;
    case "top":
      return <TopList key={w.id} title={title} dim={str(o.dim, "srcip")} metric={str(o.metric, "logs") as TopMetric} limit={num(o.limit, 10)} />;
    case "actions":
      return <ActionBreakdown key={w.id} title={title} />;
    case "threats":
      return <ThreatsWidget key={w.id} title={title} dim={str(o.dim, "signature")} limit={num(o.limit, 10)} />;
    case "logtabs":
      return <LogTabsWidget key={w.id} title={title} />;
    case "devices":
      return <DevicesWidget key={w.id} title={title} />;
    case "system":
      return <SystemWidget key={w.id} title={title} />;
    case "recent":
      return <RecentWidget key={w.id} title={title} limit={num(o.limit, 10)} />;
  }
}
