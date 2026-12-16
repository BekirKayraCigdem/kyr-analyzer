import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

// Sayfa başlığı: simge + h1 (+ isteğe bağlı tek cümlelik özet). Simge süstür (aria-hidden); erişilebilir ad yalnız metindir.
export function PageTitle({ icon: Icon, children, summary }: { icon: LucideIcon; children: ReactNode; summary?: ReactNode }) {
  return (
    <div className="grid min-w-0 gap-1">
      <h1 className="m-0 flex items-center gap-2 text-[1.375rem] font-semibold leading-tight tracking-tight">
        <Icon size={22} aria-hidden="true" className="shrink-0 text-accent" />
        <span>{children}</span>
      </h1>
      {summary && <p className="m-0 text-sm text-muted">{summary}</p>}
    </div>
  );
}
