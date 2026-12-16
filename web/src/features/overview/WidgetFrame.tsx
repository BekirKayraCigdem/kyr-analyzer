import type { DragEvent, ReactNode } from "react";
import { ArrowDown, ArrowUp, GripVertical, Settings, X } from "lucide-react";
import { Button } from "../../components/ui/button";
import { NativeSelect } from "../../components/ui/native-select";
import { cn } from "../../lib/cn";
import { useT, type TKey } from "../../i18n";
import type { Width } from "./layout";

const WIDTH_LABELS: [Width, TKey][] = [
  [4, "ov.frame.w4"],
  [6, "ov.frame.w6"],
  [12, "ov.frame.w12"],
];

// Izgara kolon aralığı: dar ekranda (≤900px) her widget tam genişlik olur.
export const SPAN: Record<Width, string> = {
  4: "col-span-4 max-[900px]:col-span-12",
  6: "col-span-6 max-[900px]:col-span-12",
  12: "col-span-12",
};

export interface FrameActions {
  onUp: () => void;
  onDown: () => void;
  onResize: (w: Width) => void;
  onSettings: () => void;
  onRemove: () => void;
  onDragStart: (e: DragEvent) => void;
  onDragEnd: () => void;
  onDrop: () => void;
}

// Düzenleme modunda widget'ı sarar: sürükleme tutacağı ve işlem düğmeleri.
export function WidgetFrame({
  id,
  w,
  first,
  last,
  actions,
  children,
}: {
  id: string;
  w: Width;
  first: boolean;
  last: boolean;
  actions: FrameActions;
  children: ReactNode;
}) {
  const { t } = useT();
  const over = (e: DragEvent) => {
    e.preventDefault();
    if (e.dataTransfer) e.dataTransfer.dropEffect = "move";
  };
  // Firefox, dragstart içinde setData çağrılmadan sürüklemeyi başlatmaz.
  const start = (e: DragEvent) => {
    e.dataTransfer.setData("text/plain", id);
    e.dataTransfer.effectAllowed = "move";
    actions.onDragStart(e);
  };
  const drop = (e: DragEvent) => {
    e.preventDefault();
    actions.onDrop();
  };
  return (
    <div
      className={cn("ov-item editing @container min-w-0 rounded-card outline-1 outline-dashed outline-offset-4 outline-muted", `ov-w-${w}`, SPAN[w])}
      onDragOver={over}
      onDrop={drop}
    >
      <div className="ov-frame-bar mb-1.5 flex items-center gap-1.5">
        <span
          className="ov-handle grid h-8 w-7 cursor-grab select-none place-items-center rounded-control text-muted hover:bg-surface-2 hover:text-fg"
          draggable
          role="img"
          aria-label={t("ov.frame.drag")}
          title={t("ov.frame.drag")}
          onDragStart={start}
          onDragEnd={actions.onDragEnd}
        >
          <GripVertical size={16} aria-hidden="true" />
        </span>
        <Button variant="outline" size="icon" className="h-8 w-8" aria-label={t("ov.frame.up")} disabled={first} onClick={actions.onUp}>
          <ArrowUp size={14} aria-hidden="true" />
        </Button>
        <Button variant="outline" size="icon" className="h-8 w-8" aria-label={t("ov.frame.down")} disabled={last} onClick={actions.onDown}>
          <ArrowDown size={14} aria-hidden="true" />
        </Button>
        <div className="w-28">
          <NativeSelect aria-label={t("ov.frame.width")} value={w} onChange={(e) => actions.onResize(Number(e.target.value) as Width)}>
            {WIDTH_LABELS.map(([v, l]) => (
              <option key={v} value={v}>
                {t(l)}
              </option>
            ))}
          </NativeSelect>
        </div>
        <Button variant="outline" size="icon" className="ml-auto h-8 w-8" aria-label={t("ov.frame.settings")} onClick={actions.onSettings}>
          <Settings size={14} aria-hidden="true" />
        </Button>
        <Button variant="outline" size="icon" className="h-8 w-8 hover:text-danger" aria-label={t("ov.frame.remove")} onClick={actions.onRemove}>
          <X size={14} aria-hidden="true" />
        </Button>
      </div>
      {children}
    </div>
  );
}
