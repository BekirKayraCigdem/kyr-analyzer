import type { HTMLAttributes } from "react";
import { cn } from "../../lib/cn";

// Son şekle yakın iskelet; hareket azaltıldığında animasyon yok.
export function Skeleton({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return <div aria-hidden="true" className={cn("rounded-control bg-surface-2 motion-safe:animate-pulse", className)} {...props} />;
}
