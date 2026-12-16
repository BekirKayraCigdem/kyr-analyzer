import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as D from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { DialogDescription, DialogOverlay, DialogTitle } from "./dialog";

// Sağdan kayan çekmece (Radix Dialog üzerinde): Esc kapatır, odak tetikleyiciye döner.
export const Sheet = D.Root;
export const SheetTrigger = D.Trigger;
export const SheetClose = D.Close;
export const SheetTitle = DialogTitle;
export const SheetDescription = DialogDescription;

export const SheetContent = forwardRef<ElementRef<typeof D.Content>, ComponentPropsWithoutRef<typeof D.Content>>(
  function SheetContent({ className, children, ...p }, ref) {
    const { t } = useT();
    return (
      <D.Portal>
        <DialogOverlay />
        <D.Content
          ref={ref}
          className={cn(
            "kyr-anim-slide fixed inset-y-0 right-0 z-50 flex w-[min(480px,100vw)] flex-col gap-3 overflow-y-auto border-l border-border bg-surface p-6 text-fg",
            className,
          )}
          {...p}
        >
          {children}
          <D.Close
            aria-label={t("common.close")}
            className="absolute right-3 top-3 grid h-7 w-7 place-items-center rounded-control border-0 bg-transparent p-0 text-muted hover:bg-surface-2 hover:text-fg"
          >
            <X size={16} aria-hidden="true" />
          </D.Close>
        </D.Content>
      </D.Portal>
    );
  },
);
