import { useId, useState, type KeyboardEvent } from "react";
import { cn } from "../../../lib/cn";

export type TrackerBlock = { tooltip: string; color: string };

// Tremor Tracker: durum çubukları (ör. cihaz başına son 24 saat). Tüm şerit TEK sekme durağıdır;
// içinde ←/→ (Home/End) ile bloklar gezilir, etkin bloğun ipucu görünür (aria-activedescendant).
// Fare üzerine gelince de aynı ipucu çıkar. Bloklar tek tek odaklanmaz (satır başına 24 durak olmasın).
export function Tracker({ data, className, label }: { data: TrackerBlock[]; className?: string; label?: string }) {
  const uid = useId();
  const [active, setActive] = useState<number | null>(null);
  const [focused, setFocused] = useState(false);
  const cur = active ?? (focused ? data.length - 1 : null);
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    if (data.length === 0) return;
    const last = data.length - 1;
    const from = cur ?? last;
    let next: number | null = null;
    if (e.key === "ArrowRight") next = Math.min(last, from + 1);
    else if (e.key === "ArrowLeft") next = Math.max(0, from - 1);
    else if (e.key === "Home") next = 0;
    else if (e.key === "End") next = last;
    else if (e.key === "Escape") {
      setActive(null);
      return;
    }
    if (next === null) return;
    e.preventDefault();
    e.stopPropagation();
    setActive(next);
  };
  const tip = cur !== null ? data[cur] : undefined;
  return (
    <div className="relative">
      <div
        role="group"
        tabIndex={0}
        aria-label={label}
        aria-activedescendant={cur !== null ? `${uid}-${cur}` : undefined}
        onKeyDown={onKeyDown}
        onFocus={() => setFocused(true)}
        onBlur={() => {
          setFocused(false);
          setActive(null);
        }}
        onMouseLeave={() => setActive(null)}
        className={cn("flex h-8 w-full items-stretch gap-px rounded-[3px] outline-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent", className)}
      >
        {data.map((b, i) => (
          <div
            key={i}
            id={`${uid}-${i}`}
            role="img"
            aria-label={b.tooltip}
            onMouseEnter={() => setActive(i)}
            className={cn("min-w-px flex-1 rounded-[2px] transition-opacity", cur === i && "opacity-70", b.color)}
          />
        ))}
      </div>
      {/* aria-activedescendant img çocuklarını çoğu ekran okuyucu okumaz: etkin bloğun metni canlı bölgeye yansıtılır. */}
      <span aria-live="polite" className="sr-only" data-testid="tracker-live">
        {focused && tip ? tip.tooltip : ""}
      </span>
      {tip && (
        <div
          role="tooltip"
          className="pointer-events-none absolute bottom-full left-1/2 z-10 mb-1 -translate-x-1/2 whitespace-nowrap rounded-control border border-border bg-surface-2 px-2 py-1 text-xs text-fg"
        >
          {tip.tooltip}
        </div>
      )}
    </div>
  );
}
