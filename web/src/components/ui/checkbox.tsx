import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as C from "@radix-ui/react-checkbox";
import { Check, Minus } from "lucide-react";
import { cn } from "../../lib/cn";

export const Checkbox = forwardRef<ElementRef<typeof C.Root>, ComponentPropsWithoutRef<typeof C.Root>>(function Checkbox(
  { className, ...p },
  ref,
) {
  return (
    <C.Root
      ref={ref}
      className={cn(
        "peer inline-flex size-4 shrink-0 items-center justify-center rounded-[4px] border border-muted bg-surface p-0 text-on-accent shadow-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:border-accent-strong data-[state=checked]:bg-accent-strong data-[state=indeterminate]:border-accent-strong data-[state=indeterminate]:bg-accent-strong",
        className,
      )}
      {...p}
    >
      <C.Indicator>
        {p.checked === "indeterminate" ? <Minus aria-hidden className="size-3" /> : <Check aria-hidden className="size-3" />}
      </C.Indicator>
    </C.Root>
  );
});
