import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as S from "@radix-ui/react-switch";
import { cn } from "../../lib/cn";

export const Switch = forwardRef<ElementRef<typeof S.Root>, ComponentPropsWithoutRef<typeof S.Root>>(function Switch(
  { className, ...p },
  ref,
) {
  return (
    <S.Root
      ref={ref}
      className={cn(
        "peer inline-flex h-5 w-9 shrink-0 cursor-pointer items-center rounded-full border border-transparent bg-border p-0 shadow-none transition-colors focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-50 data-[state=checked]:bg-accent-strong",
        className,
      )}
      {...p}
    >
      <S.Thumb className="pointer-events-none block size-4 translate-x-0.5 rounded-full bg-fg shadow-none transition-transform data-[state=checked]:translate-x-[18px] data-[state=checked]:bg-on-accent" />
    </S.Root>
  );
});
