import { Children, isValidElement, useRef, type KeyboardEvent, type ReactElement, type ReactNode } from "react";
import type { LucideIcon } from "lucide-react";
import { cn } from "../../lib/cn";
import { SparkArea } from "./viz/SparkArea";

export type StatTone = "accent" | "danger" | "warning" | "success" | "neutral";

const TILE: Record<StatTone, string> = {
  accent: "bg-accent/15 text-accent-text",
  danger: "bg-danger/15 text-danger-text",
  warning: "bg-warning/15 text-warning-text",
  success: "bg-success/15 text-success-text",
  neutral: "bg-surface-2 text-muted",
};

export type StatDelta = { text: string; tone: "up" | "down" | "flat" };

const DELTA: Record<StatDelta["tone"], { pill: string; dot: string }> = {
  up: { pill: "bg-success/15 text-success-text", dot: "bg-success" },
  down: { pill: "bg-danger/15 text-danger-text", dot: "bg-danger" },
  flat: { pill: "bg-surface-2 text-muted", dot: "bg-muted" },
};

type Props = {
  id?: string;
  icon?: LucideIcon;
  tone?: StatTone;
  label: string;
  value: ReactNode;
  delta?: StatDelta;
  deltaLabel?: string;
  spark?: number[];
  sparkColor?: string;
  // Verilirse kart bir sekmedir (role=tab); yoksa salt okunur KPI kartıdır.
  selected?: boolean;
  onSelect?: (id: string) => void;
  // Verilirse kart, sayfadaki ilgili listeyi açan bir düğmedir.
  onClick?: () => void;
  ariaLabel?: string;
  // Sekmenin yönettiği panelin kimliği (aria-controls).
  controls?: string;
  className?: string;
} & { [K in `data-${string}`]?: string };

// KPI / sekme kartı: simge, etiket, delta hapı, büyük tabular-nums sayı ve sparkline.
export function StatCard({ id = "", icon: Icon, tone = "accent", label, value, delta, deltaLabel, spark, sparkColor, selected, onSelect, onClick, ariaLabel, controls, className, ...rest }: Props) {
  const body = (
    <>
      <span className="flex items-center justify-between gap-2">
        <span className="flex min-w-0 items-center gap-2 text-sm text-muted">
          {Icon && (
            <span aria-hidden="true" className={cn("grid size-8 shrink-0 place-items-center rounded-control", TILE[tone])}>
              <Icon size={17} />
            </span>
          )}
          <span className="line-clamp-2">{label}</span>
        </span>
        {delta && (
          <span
            data-testid="stat-delta"
            title={deltaLabel}
            className={cn("num inline-flex shrink-0 items-center gap-1 rounded-full px-1.5 py-0.5 text-[0.6875rem] font-medium", DELTA[delta.tone].pill)}
          >
            <span aria-hidden="true" className={cn("size-1.5 rounded-full", DELTA[delta.tone].dot)} />
            {delta.text}
          </span>
        )}
      </span>
      <span className="flex items-end justify-between gap-3">
        <strong className="num text-[length:var(--fs-kpi)] font-semibold leading-none tracking-tight">{value}</strong>
        {spark && spark.length > 1 && (
          <span aria-hidden="true" className="hidden h-8 w-20 shrink-0 @[11rem]:block">
            <SparkArea data={spark} height={32} color={sparkColor} />
          </span>
        )}
      </span>
    </>
  );
  const base = "@container flex min-w-0 flex-col gap-3 rounded-card border bg-surface p-4 text-left text-fg shadow-[var(--shadow-card)] transition-colors duration-150 ease-out";
  if (onClick)
    return (
      <button {...rest} type="button" aria-label={ariaLabel} onClick={onClick} className={cn(base, "w-full cursor-pointer border-border hover:border-accent hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent", className)}>
        {body}
      </button>
    );
  if (selected === undefined) return <div {...rest} className={cn(base, "border-border", className)}>{body}</div>;
  return (
    <button
      {...rest}
      type="button"
      role="tab"
      id={id ? `stat-${id}` : undefined}
      data-stat={id}
      aria-selected={selected}
      aria-controls={controls}
      aria-label={ariaLabel}
      tabIndex={selected ? 0 : -1}
      onClick={() => onSelect?.(id)}
      className={cn(
        base,
        "w-full cursor-pointer shadow-none focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-accent",
        selected ? "border-accent ring-2 ring-accent/30" : "border-border hover:bg-surface-2",
        className,
      )}
    >
      {body}
    </button>
  );
}

// Eşit genişlikli kart sırası; tek sekme durağı + ok tuşlarıyla gezinme (sekme deseni).
export function StatTabs({ label, children, className }: { label: string; children: ReactNode; className?: string }) {
  const root = useRef<HTMLDivElement>(null);
  const cards = Children.toArray(children).filter(isValidElement) as ReactElement<Props>[];
  const onKeyDown = (e: KeyboardEvent<HTMLDivElement>) => {
    const keys = ["ArrowRight", "ArrowLeft", "Home", "End"];
    if (!keys.includes(e.key) || cards.length === 0) return;
    // Elle etkinleştirme: oklar yalnız odağı taşır; seçim Enter/Boşluk (tıklama) ile yapılır (ok basılı tutulunca sorgu yağmuru olmaz).
    const tabs = Array.from(root.current?.querySelectorAll<HTMLElement>('[role="tab"]') ?? []);
    const focused = tabs.findIndex((el) => el === document.activeElement);
    const cur = focused >= 0 ? focused : cards.findIndex((c) => c.props.selected);
    let next = cur < 0 ? 0 : cur;
    if (e.key === "ArrowRight") next = (cur + 1) % cards.length;
    else if (e.key === "ArrowLeft") next = (cur - 1 + cards.length) % cards.length;
    else if (e.key === "Home") next = 0;
    else next = cards.length - 1;
    e.preventDefault();
    tabs[next]?.focus();
  };
  return (
    <div
      ref={root}
      role="tablist"
      aria-label={label}
      onKeyDown={onKeyDown}
      className={cn("grid grid-cols-[repeat(auto-fit,minmax(min(100%,140px),1fr))] gap-3", className)}
    >
      {children}
    </div>
  );
}
