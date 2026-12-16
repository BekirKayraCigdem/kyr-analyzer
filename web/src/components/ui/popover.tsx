import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as P from "@radix-ui/react-popover";
import { cn } from "../../lib/cn";

export const Popover = P.Root;
export const PopoverTrigger = P.Trigger;
export const PopoverAnchor = P.Anchor;
export const PopoverClose = P.Close;

export const PopoverContent = forwardRef<ElementRef<typeof P.Content>, ComponentPropsWithoutRef<typeof P.Content>>(
  function PopoverContent({ className, align = "end", sideOffset = 6, ...p }, ref) {
    return (
      <P.Portal>
        <P.Content
          ref={ref}
          align={align}
          sideOffset={sideOffset}
          className={cn(
            "z-50 rounded-card border border-border bg-surface p-3 text-sm text-fg shadow-[var(--shadow-md)] outline-none",
            className,
          )}
          {...p}
        />
      </P.Portal>
    );
  },
);
