import type { DragEvent, ReactNode } from "react";
import type { Width } from "./layout";

const WIDTH_LABELS: [Width, string][] = [
  [4, "Dar"],
  [6, "Orta"],
  [12, "Geniş"],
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
        <span className="ov-handle" draggable aria-label="Sürükle" title="Sürükle" onDragStart={start} onDragEnd={actions.onDragEnd}>
          ⠿
        </span>
        <button type="button" aria-label="Yukarı taşı" disabled={first} onClick={actions.onUp}>
          ↑
        </button>
        <button type="button" aria-label="Aşağı taşı" disabled={last} onClick={actions.onDown}>
          ↓
        </button>
        <select aria-label="Genişlik" value={w} onChange={(e) => actions.onResize(Number(e.target.value) as Width)}>
          {WIDTH_LABELS.map(([v, l]) => (
            <option key={v} value={v}>
              {l}
            </option>
          ))}
        </select>
        <button type="button" aria-label="Ayarlar" onClick={actions.onSettings}>
          ⚙
        </button>
        <button type="button" aria-label="Kaldır" onClick={actions.onRemove}>
          ✕
        </button>
      </div>
      {children}
    </div>
  );
}
