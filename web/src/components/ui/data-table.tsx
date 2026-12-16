import { ChevronLeft, ChevronRight, ChevronsUpDown } from "lucide-react";
import type { HTMLAttributes, ReactNode } from "react";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { NativeSelect } from "./native-select";

// Tablo kartı: yuvarlak köşeli tek çerçeve; başlık (isteğe bağlı), gövde ve alt bilgi aynı kartta.
export function DataTableCard({ className, ...props }: HTMLAttributes<HTMLDivElement>) {
  return <div className={cn("flex min-w-0 flex-col overflow-hidden rounded-card border border-border bg-surface text-fg", className)} {...props} />;
}

// Başlık hücresi sınıfı: büyük harf, 11-12 px, soluk, hafif dolgulu.
export const TH_CLASS = "whitespace-nowrap border-b border-border bg-surface-2 px-3 py-2.5 text-left text-[0.6875rem] font-semibold uppercase tracking-wider text-muted";
export const TD_CLASS = "border-b border-border px-3 py-3";

// Yalnız gerçekten sıralanabilen sütunlarda kullanılır (süs değil, işlev); aria-sort/ikon çağıran sağlar.
export function SortIcon({ dir }: { dir?: "asc" | "desc" }) {
  return <ChevronsUpDown size={12} aria-hidden="true" className={cn("shrink-0", dir ? "text-fg" : "text-muted/70")} />;
}

export type Pager = { page: number; hasPrev: boolean; hasNext: boolean; onPrev: () => void; onNext: () => void; nextBusy?: boolean };

// Alt bilgi: solda aralık metni, ortada Önceki/Sonraki (+ geçerli sayfa), sağda "N / sayfa" seçimi.
export function TableFooter({
  text,
  pager,
  pageSize,
  sizes,
  onPageSize,
  className,
  children,
}: {
  text: ReactNode;
  pager?: Pager;
  pageSize?: number;
  sizes?: number[];
  onPageSize?: (n: number) => void;
  className?: string;
  children?: ReactNode;
}) {
  const { t } = useT();
  return (
    <div className={cn("flex flex-wrap items-center justify-between gap-3 border-t border-border px-4 py-3 text-sm", className)}>
      <p aria-live="polite" className="num m-0 text-muted">{text}</p>
      {pager && (
        <nav aria-label={t("table.pager")} className="flex items-center gap-1.5">
          <button type="button" disabled={!pager.hasPrev} onClick={pager.onPrev} className={PAGER_BTN}>
            <ChevronLeft size={14} aria-hidden="true" />
            {t("table.prev")}
          </button>
          <span aria-current="page" className="num grid h-8 min-w-8 place-items-center rounded-control border border-accent bg-accent/10 px-2 text-sm font-medium">{pager.page}</span>
          <button type="button" disabled={!pager.hasNext || pager.nextBusy} onClick={pager.onNext} className={PAGER_BTN}>
            {t("table.next")}
            <ChevronRight size={14} aria-hidden="true" />
          </button>
        </nav>
      )}
      {children}
      {pageSize !== undefined && sizes && onPageSize && (
        <div className="w-32">
          <NativeSelect aria-label={t("table.pageSize")} value={String(pageSize)} onChange={(e) => onPageSize(Number(e.target.value))}>
            {sizes.map((n) => (
              <option key={n} value={n}>
                {t("table.perPage", { n })}
              </option>
            ))}
          </NativeSelect>
        </div>
      )}
    </div>
  );
}

const PAGER_BTN =
  "inline-flex h-8 items-center gap-1 rounded-control border border-border bg-transparent px-2.5 text-sm text-fg transition-colors hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-50";
