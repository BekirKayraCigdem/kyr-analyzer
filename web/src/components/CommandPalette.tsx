import { lazy, Suspense, useEffect, useRef, useState } from "react";
import { Search } from "lucide-react";
import { useT } from "../i18n";

const CommandPaletteDialog = lazy(() => import("./CommandPaletteDialog").then((m) => ({ default: m.CommandPaletteDialog })));

const SHORTCUT = typeof navigator !== "undefined" && /Mac|iPhone|iPad/.test(navigator.platform) ? "⌘K" : "Ctrl K";

// Cmd+K / Ctrl+K ile açılan komut paleti; tetikleyici düğme üst çubukta durur.
// Gövde (cmdk, Radix Dialog) ilk açılışta tembel yüklenir.
export function CommandPalette() {
  const { t } = useT();
  const [open, setOpen] = useState(false);
  const [loaded, setLoaded] = useState(false);
  const trigger = useRef<HTMLButtonElement>(null);

  useEffect(() => {
    const onKey = (e: KeyboardEvent) => {
      if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "k") {
        e.preventDefault();
        setLoaded(true);
        setOpen((o) => !o);
      }
    };
    document.addEventListener("keydown", onKey);
    return () => document.removeEventListener("keydown", onKey);
  }, []);

  return (
    <>
      <button
        ref={trigger}
        type="button"
        aria-label={t("cmdk.trigger")}
        className="cmdk-trigger inline-flex h-9 shrink-0 items-center gap-2 rounded-control border border-border bg-transparent px-3 max-md:px-2.5 text-sm text-muted hover:bg-surface-2"
        onClick={() => {
          setLoaded(true);
          setOpen(true);
        }}
      >
        <Search size={14} aria-hidden="true" />
        <span className="max-md:hidden">{t("cmdk.trigger")}</span>
        <kbd className="mono rounded max-md:hidden border border-border px-1 text-xs">{SHORTCUT}</kbd>
      </button>
      {loaded && (
        <Suspense fallback={null}>
          <CommandPaletteDialog open={open} onOpenChange={setOpen} triggerRef={trigger} />
        </Suspense>
      )}
    </>
  );
}
