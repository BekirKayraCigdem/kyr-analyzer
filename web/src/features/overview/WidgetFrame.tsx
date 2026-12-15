import type { DragEvent, ReactNode } from "react";
import { useT, type TKey } from "../../i18n";
import type { Width } from "./layout";

const WIDTH_LABELS: [Width, TKey][] = [
  [4, "ov.frame.w4"],
  [6, "ov.frame.w6"],
  [12, "ov.frame.w12"],
];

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
    <div className={`ov-item w-${w} editing`} onDragOver={over} onDrop={drop}>
      <div className="ov-frame-bar">
        <span className="ov-handle" draggable aria-label={t("ov.frame.drag")} title={t("ov.frame.drag")} onDragStart={start} onDragEnd={actions.onDragEnd}>
          ⠿
        </span>
        <button type="button" aria-label={t("ov.frame.up")} disabled={first} onClick={actions.onUp}>
          ↑
        </button>
        <button type="button" aria-label={t("ov.frame.down")} disabled={last} onClick={actions.onDown}>
          ↓
        </button>
        <select aria-label={t("ov.frame.width")} value={w} onChange={(e) => actions.onResize(Number(e.target.value) as Width)}>
          {WIDTH_LABELS.map(([v, l]) => (
            <option key={v} value={v}>
              {t(l)}
            </option>
          ))}
        </select>
        <button type="button" aria-label={t("ov.frame.settings")} onClick={actions.onSettings}>
          ⚙
        </button>
        <button type="button" aria-label={t("ov.frame.remove")} onClick={actions.onRemove}>
          ✕
        </button>
      </div>
      {children}
    </div>
  );
}
