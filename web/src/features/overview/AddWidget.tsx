import { Dialog, DialogContent, DialogTitle } from "../../components/ui/dialog";
import { useT } from "../../i18n";
import { CATALOG, type WidgetType } from "./layout";

export function AddWidget({ onPick, onClose }: { onPick: (t: WidgetType) => void; onClose: () => void }) {
  const { t } = useT();
  return (
    <Dialog open onOpenChange={(o) => !o && onClose()}>
      <DialogContent aria-describedby={undefined}>
        <DialogTitle>{t("ov.addWidget")}</DialogTitle>
        <ul className="ov-catalog m-0 grid list-none gap-1.5 p-0">
          {(Object.keys(CATALOG) as WidgetType[]).map((w) => (
            <li key={w}>
              <button
                type="button"
                onClick={() => onPick(w)}
                className="h-9 w-full rounded-control border border-border bg-transparent px-3 text-left text-sm shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent"
              >
                {t(CATALOG[w].nameKey)}
              </button>
            </li>
          ))}
        </ul>
      </DialogContent>
    </Dialog>
  );
}
