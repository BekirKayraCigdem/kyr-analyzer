import type { ReactNode } from "react";
import { cn } from "../../lib/cn";

// Araç çubuğu kartı: solda süzgeç/arama denetimleri, sağda (end) eylem düğmeleri; `below` aynı kartın ikinci satırıdır
// (ör. süzgeç çipleri).
export function Toolbar({ children, end, below, label, className }: { children?: ReactNode; end?: ReactNode; below?: ReactNode; label?: string; className?: string }) {
  return (
    <div role="toolbar" aria-label={label} className={cn("@container flex flex-col gap-3 rounded-card border border-border bg-surface px-4 py-3", className)}>
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div className="flex min-w-0 flex-1 flex-wrap items-center gap-2">{children}</div>
        {end && <div className="flex flex-wrap items-center gap-2 @max-sm:w-full">{end}</div>}
      </div>
      {below}
    </div>
  );
}
