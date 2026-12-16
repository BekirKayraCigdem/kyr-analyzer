import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as S from "@radix-ui/react-scroll-area";
import { cn } from "../../lib/cn";

export const ScrollArea = forwardRef<ElementRef<typeof S.Root>, ComponentPropsWithoutRef<typeof S.Root>>(
  function ScrollArea({ className, children, ...p }, ref) {
    return (
      <S.Root ref={ref} className={cn("relative overflow-hidden", className)} {...p}>
        <S.Viewport className="size-full rounded-[inherit]">{children}</S.Viewport>
        {(["vertical", "horizontal"] as const).map((o) => (
          <S.Scrollbar
            key={o}
            orientation={o}
            className={cn("flex touch-none select-none p-px", o === "vertical" ? "h-full w-2 flex-col" : "h-2 flex-col")}
          >
            <S.Thumb className="relative flex-1 rounded-full bg-border" />
          </S.Scrollbar>
        ))}
        <S.Corner />
      </S.Root>
    );
  },
);
