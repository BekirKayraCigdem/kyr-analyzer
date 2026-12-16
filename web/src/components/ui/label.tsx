import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as L from "@radix-ui/react-label";
import { cn } from "../../lib/cn";

export const Label = forwardRef<ElementRef<typeof L.Root>, ComponentPropsWithoutRef<typeof L.Root>>(function Label(
  { className, ...p },
  ref,
) {
  return <L.Root ref={ref} className={cn("text-sm font-medium text-fg peer-disabled:opacity-50", className)} {...p} />;
});
