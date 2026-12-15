import { useEffect, useRef, type ReactNode } from "react";
import { useT } from "../i18n";

export function DetailDrawer({ title, onClose, children }: { title: string; onClose: () => void; children: ReactNode }) {
  const { t } = useT();
  const root = useRef<HTMLElement>(null);
  const close = useRef(onClose);
  close.current = onClose;
  useEffect(() => {
    const key = (e: KeyboardEvent) => e.key === "Escape" && close.current();
    const out = (e: PointerEvent) => {
      if (!root.current?.contains(e.target as Node)) close.current();
    };
    document.addEventListener("keydown", key);
    document.addEventListener("pointerdown", out);
    return () => {
      document.removeEventListener("keydown", key);
      document.removeEventListener("pointerdown", out);
    };
  }, []);
  return (
    <aside ref={root} className="drawer" role="dialog" aria-label={title}>
      <header>
        <h2>{title}</h2>
        <button type="button" onClick={onClose}>
          {t("common.close")}
        </button>
      </header>
      <div className="drawer-body">{children}</div>
    </aside>
  );
}
