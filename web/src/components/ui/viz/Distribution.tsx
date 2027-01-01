import { cn } from "../../../lib/cn";
import { formatInt } from "../../../lib/format";
import { CategoryBar } from "./CategoryBar";

export type DistributionItem = { label: string; value: number; color: string; onClick?: () => void };

export const RISK_BG = { critical: "bg-danger", high: "bg-danger", medium: "bg-warning", low: "bg-success" } as const;

// Kritik ile yükseği ayıran dört basamak; tema renkleri tehdit sayfasıyla aynıdır.
export const SEV_BG = { critical: "bg-[var(--sev-critical)]", high: "bg-[var(--sev-high)]", medium: "bg-[var(--sev-medium)]", low: "bg-[var(--sev-low)]" } as const;

// Listenin dağılımını tek bakışta gösteren şerit; parçanın adına tıklamak o parçayı süzer. Toplam sıfırsa çizilmez.
export function Distribution({ title, items, className }: { title: string; items: DistributionItem[]; className?: string }) {
  const total = items.reduce((a, x) => a + x.value, 0);
  if (total === 0) return null;
  return (
    <section aria-label={title} className={cn("grid gap-3 rounded-card border border-border bg-surface p-4 shadow-[var(--shadow-card)]", className)}>
      <h2 className="m-0 text-base font-semibold">{title}</h2>
      <CategoryBar className="h-3" values={items.map((x) => x.value)} colors={items.map((x) => x.color)} labels={items.map((x) => `${x.label}: ${formatInt(x.value)}`)} />
      <ul className="m-0 flex list-none flex-wrap gap-x-5 gap-y-1.5 p-0 text-sm">
        {items.map((x) => {
          const body = (
            <>
              <span aria-hidden="true" className={cn("size-2.5 shrink-0 rounded-full", x.color)} />
              {x.label} <strong className="num">{formatInt(x.value)}</strong>
            </>
          );
          return (
            <li key={x.label}>
              {x.onClick && x.value > 0 ? (
                <button type="button" onClick={x.onClick} className="inline-flex cursor-pointer items-center gap-2 rounded border-0 bg-transparent p-0 text-sm text-fg shadow-none hover:bg-transparent hover:underline focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent">{body}</button>
              ) : (
                <span className="inline-flex items-center gap-2">{body}</span>
              )}
            </li>
          );
        })}
      </ul>
    </section>
  );
}
