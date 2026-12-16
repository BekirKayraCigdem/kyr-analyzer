import { cn } from "../../lib/cn";

export type SegmentedOption<V extends string> = { value: V; label: string };

// Küçük, tek seçimli düğme grubu (ör. 24s / 7g / 30g). aria-pressed ile durum bildirir.
export function Segmented<V extends string>({
  value,
  onChange,
  options,
  label,
  className,
}: {
  value: V;
  onChange: (v: V) => void;
  options: SegmentedOption<V>[];
  label: string;
  className?: string;
}) {
  return (
    <div role="group" aria-label={label} className={cn("inline-flex rounded-control border border-border bg-surface p-0.5", className)}>
      {options.map((o) => (
        <button
          key={o.value}
          type="button"
          aria-pressed={o.value === value}
          onClick={() => onChange(o.value)}
          className={cn(
            "h-7 rounded-[6px] border-0 px-2.5 py-0 text-xs font-medium transition-colors duration-150 ease-out focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent",
            o.value === value ? "bg-surface-2 text-fg" : "bg-transparent text-muted hover:text-fg",
          )}
        >
          {o.label}
        </button>
      ))}
    </div>
  );
}
