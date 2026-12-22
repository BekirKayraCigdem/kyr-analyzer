import { useMemo, type ReactNode } from "react";
import { cn } from "../../../lib/cn";

export type BarListItem = {
  id?: string; // adlar aynı olabiliyorsa ayırt edici anahtar
  name: string;
  hint?: string; // adın yanında soluk ek bilgi (ör. cihaz adı)
  value: number;
  href?: string;
  onClick?: () => void;
  icon?: ReactNode;
};

// Tremor BarList: değere göre azalan sıralı, orantılı çubuklu liste. Ad bağlantı/düğme olabilir.
export function BarList({
  data,
  valueFormatter = (v) => String(v),
  color = "bg-accent/25",
  className,
  "aria-label": ariaLabel,
}: {
  data: BarListItem[];
  valueFormatter?: (v: number) => string;
  color?: string;
  className?: string;
  "aria-label"?: string;
}) {
  const rows = useMemo(() => {
    const sorted = [...data].sort((a, b) => b.value - a.value);
    const max = Math.max(1, ...sorted.map((d) => d.value));
    return sorted.map((d) => ({ ...d, pct: Math.max(2, (d.value / max) * 100) }));
  }, [data]);

  return (
    <ul aria-label={ariaLabel} className={cn("m-0 flex list-none flex-col gap-1.5 p-0", className)}>
      {rows.map((d) => {
        const label = (
          <>
            {d.icon}
            <span className="truncate" title={d.hint ? `${d.name} · ${d.hint}` : d.name}>
              {d.name}
              {d.hint && <span className="text-xs text-muted"> {d.hint}</span>}
            </span>
          </>
        );
        const cls = "flex min-w-0 max-w-full items-center gap-2 text-sm text-fg";
        return (
          <li key={d.id ?? d.name} className="flex items-center justify-between gap-3">
            <div className="relative flex h-7 min-w-0 flex-1 items-center">
              <div aria-hidden className={cn("absolute inset-y-0 left-0 rounded-[4px]", color)} style={{ width: `${d.pct}%` }} />
              <div className="relative min-w-0 px-2">
                {d.href ? (
                  <a href={d.href} className={cn(cls, "no-underline hover:underline")}>
                    {label}
                  </a>
                ) : d.onClick ? (
                  <button
                    type="button"
                    onClick={d.onClick}
                    className={cn(cls, "border-0 bg-transparent p-0 text-left shadow-none hover:underline focus-visible:outline-2 focus-visible:outline-accent")}
                  >
                    {label}
                  </button>
                ) : (
                  <span className={cls}>{label}</span>
                )}
              </div>
            </div>
            <span className="num shrink-0 text-sm text-muted">{valueFormatter(d.value)}</span>
          </li>
        );
      })}
    </ul>
  );
}
