import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as T from "@radix-ui/react-tooltip";
import { cn } from "../../lib/cn";

export const TooltipProvider = T.Provider;
export const Tooltip = T.Root;
export const TooltipTrigger = T.Trigger;

export const TooltipContent = forwardRef<ElementRef<typeof T.Content>, ComponentPropsWithoutRef<typeof T.Content>>(
  function TooltipContent({ className, sideOffset = 4, ...p }, ref) {
    return (
      <T.Portal>
        <T.Content
          ref={ref}
          sideOffset={sideOffset}
          className={cn("z-50 rounded-control border border-border bg-surface-2 px-2 py-1 text-xs text-fg", className)}
          {...p}
        />
      </T.Portal>
    );
  },
);
