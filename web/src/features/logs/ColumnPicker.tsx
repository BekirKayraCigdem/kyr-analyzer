import { Columns3 } from "lucide-react";
import { useT } from "../../i18n";
import { columnLabel, LOG_COLUMNS } from "../../lib/logQuery";

type Props = { cols: string[]; defaultCols: string[]; onChange: (cols: string[]) => void };

// cols boşsa varsayılan sütunlar geçerlidir.
export function ColumnPicker({ cols, defaultCols, onChange }: Props) {
  const { t } = useT();
  const active = cols.length > 0 ? cols : defaultCols;
  const toggle = (c: string) => {
    const next = active.includes(c) ? active.filter((x) => x !== c) : [...active, c];
    onChange(next);
  };
  return (
    <details className="group relative">
      <summary className="inline-flex h-8 cursor-pointer list-none items-center gap-1.5 rounded-control border border-border px-2.5 text-xs font-medium text-fg hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent [&::-webkit-details-marker]:hidden">
        <Columns3 size={14} aria-hidden="true" />
        {t("cols.title")}
      </summary>
      <div className="absolute right-0 z-20 mt-1 w-[min(560px,calc(100vw-2rem))] rounded-card border border-border bg-surface p-3 shadow-md">
        <button
          type="button"
          onClick={() => onChange([])}
          className="mb-2 h-7 rounded-control border border-border bg-transparent px-2 text-xs text-fg hover:bg-surface-2"
        >
          {t("common.resetDefault")}
        </button>
        <div className="grid max-h-64 grid-cols-2 gap-x-3 gap-y-1 overflow-y-auto text-xs sm:grid-cols-3">
          {LOG_COLUMNS.map((c) => (
            <label key={c} className="flex min-w-0 items-center gap-1.5 text-fg">
              <input type="checkbox" checked={active.includes(c)} onChange={() => toggle(c)} className="size-3.5 accent-[var(--accent)]" />
              <span className="truncate">{columnLabel(c, t)}</span>
            </label>
          ))}
        </div>
      </div>
    </details>
  );
}
