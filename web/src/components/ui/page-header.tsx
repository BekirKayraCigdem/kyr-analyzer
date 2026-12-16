import type { LucideIcon } from "lucide-react";
import type { ReactNode } from "react";

// Sayfa başlığı: Lucide simgesi + h1 (≈24 px, semibold) + tek cümlelik özet (canlı sayılarla).
// Simge süstür (aria-hidden); erişilebilir ad yalnız başlık metnidir. `actions` sağa hizalanır.
export function PageHeader({ icon: Icon, title, summary, actions }: { icon: LucideIcon; title: ReactNode; summary?: ReactNode; actions?: ReactNode }) {
  return (
    <header className="flex flex-wrap items-start justify-between gap-3">
      <div className="grid min-w-0 gap-1">
        <h1 className="m-0 flex items-center gap-2.5 text-[length:var(--fs-h1)] font-semibold leading-tight tracking-tight">
          <Icon size={24} aria-hidden="true" className="size-5 shrink-0 text-muted sm:size-6" />
          <span>{title}</span>
        </h1>
        {summary && <p className="m-0 text-sm text-muted">{summary}</p>}
      </div>
      {actions && <div className="flex flex-wrap items-center gap-2">{actions}</div>}
    </header>
  );
}
