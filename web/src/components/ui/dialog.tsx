import { forwardRef, type ComponentPropsWithoutRef, type ElementRef, type HTMLAttributes } from "react";
import * as D from "@radix-ui/react-dialog";
import { X } from "lucide-react";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";

export const Dialog = D.Root;
export const DialogTrigger = D.Trigger;
export const DialogClose = D.Close;
export const DialogTitle = forwardRef<ElementRef<typeof D.Title>, ComponentPropsWithoutRef<typeof D.Title>>(
  function DialogTitle({ className, ...p }, ref) {
    return <D.Title ref={ref} className={cn("m-0 text-base font-semibold", className)} {...p} />;
  },
);
export const DialogDescription = forwardRef<ElementRef<typeof D.Description>, ComponentPropsWithoutRef<typeof D.Description>>(
  function DialogDescription({ className, ...p }, ref) {
    return <D.Description ref={ref} className={cn("m-0 text-sm text-muted", className)} {...p} />;
  },
);

export const DialogOverlay = forwardRef<ElementRef<typeof D.Overlay>, ComponentPropsWithoutRef<typeof D.Overlay>>(
  function DialogOverlay({ className, ...p }, ref) {
    return <D.Overlay ref={ref} className={cn("kyr-anim-fade fixed inset-0 z-50 bg-overlay", className)} {...p} />;
  },
);

export const DialogContent = forwardRef<ElementRef<typeof D.Content>, ComponentPropsWithoutRef<typeof D.Content> & { hideClose?: boolean }>(
  function DialogContent({ className, children, hideClose, ...p }, ref) {
    const { t } = useT();
    return (
      <D.Portal>
        <DialogOverlay />
        <D.Content
          ref={ref}
          className={cn(
            "kyr-anim-fade fixed left-1/2 top-1/2 z-50 grid w-[min(440px,calc(100vw-32px))] -translate-x-1/2 -translate-y-1/2 gap-3 overflow-y-auto max-h-[calc(100dvh-2rem)] rounded-card border border-border bg-surface p-6 text-fg",
            className,
          )}
          {...p}
        >
          {children}
          {!hideClose && (
            <D.Close
              aria-label={t("common.close")}
              className="absolute right-3 top-3 grid h-7 w-7 place-items-center rounded-control border-0 bg-transparent p-0 text-muted hover:bg-surface-2 hover:text-fg"
            >
              <X size={16} aria-hidden="true" />
            </D.Close>
          )}
        </D.Content>
      </D.Portal>
    );
  },
);

export function DialogFooter({ className, ...p }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn("mt-2 flex justify-end gap-2", className)} {...p} />;
}
