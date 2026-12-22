import { Activity, Ban, ChartArea, ChartPie, Globe2, LayoutGrid, List, Map as MapIcon, Radar, Router, ScrollText, Server, ShieldAlert, Swords, Tags, TriangleAlert, Users, type LucideIcon } from "lucide-react";
import { Dialog, DialogContent, DialogTitle } from "../../components/ui/dialog";
import { useT } from "../../i18n";
import { CATALOG, WIDGET_GROUPS, type WidgetType } from "./layout";

const ICONS: Record<WidgetType, LucideIcon> = {
  kpis: LayoutGrid, events: ChartArea, top: List, actions: ChartPie, logtabs: Tags, recent: ScrollText,
  threats: ShieldAlert, attacks: Swords, map: MapIcon, timeline: Activity, anoms: Radar, risk: TriangleAlert, bans: Ban,
  web: Globe2, people: Users, devices: Router, system: Server,
};

export function AddWidget({ onPick, onClose }: { onPick: (t: WidgetType) => void; onClose: () => void }) {
  const { t } = useT();
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined} className="max-h-[85vh] max-w-3xl overflow-y-auto">
        <DialogTitle>{t("ov.addWidget")}</DialogTitle>
        {WIDGET_GROUPS.map((g) => (
          <section key={g} aria-labelledby={`ov-grp-${g}`}>
            <h3 id={`ov-grp-${g}`} className="m-0 mb-2 text-xs font-medium text-muted">{t(`ov.grp.${g}`)}</h3>
            <ul className="ov-catalog m-0 grid list-none gap-2 p-0 sm:grid-cols-2">
              {(Object.keys(CATALOG) as WidgetType[]).filter((w) => CATALOG[w].group === g).map((w) => {
                const Icon = ICONS[w];
                return (
                  <li key={w}>
                    <button
                      type="button"
                      aria-labelledby={`ov-w-${w}`}
                      aria-describedby={`ov-d-${w}`}
                      onClick={() => onPick(w)}
                      className="flex h-full w-full items-start gap-3 rounded-control border border-border bg-transparent p-3 text-left text-fg shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
                    >
                      <Icon size={18} aria-hidden="true" className="mt-0.5 shrink-0 text-accent" />
                      <span className="grid gap-0.5">
                        <span id={`ov-w-${w}`} className="text-sm font-medium">{t(CATALOG[w].nameKey)}</span>
                        <span id={`ov-d-${w}`} className="text-xs text-muted">{t(`ov.desc.${w}`)}</span>
                      </span>
                    </button>
                  </li>
                );
              })}
            </ul>
          </section>
        ))}
      </DialogContent>
    </Dialog>
  );
}
