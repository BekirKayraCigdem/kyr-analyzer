import { lazy, Suspense, useState } from "react";
import { CalendarDays, Check } from "lucide-react";
import type { DateRange } from "react-day-picker";
import { useGlobalFilter } from "../lib/useGlobalFilter";
import { useT, type TKey } from "../i18n";
import { MAX_SPAN, type Range } from "../lib/filter";
import { cn } from "../lib/cn";
import { Button } from "./ui/button";
import { Skeleton } from "./ui/skeleton";
import { Input } from "./ui/input";
import { Label } from "./ui/label";
import { Popover, PopoverContent, PopoverTrigger } from "./ui/popover";

// react-day-picker yalnız özel aralık açıkken (pencere açılınca) yüklenir.
const Calendar = lazy(() => import("./ui/calendar").then((m) => ({ default: m.Calendar })));

const OPTIONS: [Range, TKey][] = [
  ["1h", "range.1h"],
  ["24h", "range.24h"],
  ["7d", "range.7d"],
  ["30d", "range.30d"],
];

const DAY = 86_400_000;
const pad = (n: number) => String(n).padStart(2, "0");
const toInput = (ms: number) => {
  const d = new Date(ms);
  return `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`;
};
// Yerel gün başı; geçersizse null.
const parseDay = (s: string): Date | null => {
  const m = /^(\d{4})-(\d{2})-(\d{2})$/.exec(s);
  if (!m) return null;
  const d = new Date(Number(m[1]), Number(m[2]) - 1, Number(m[3]));
  return Number.isNaN(d.getTime()) || d.getMonth() !== Number(m[2]) - 1 ? null : d;
};

export function TimeRangePicker() {
  const { filter, setRange, setCustomRange } = useGlobalFilter();
  const { t, lang } = useT();
  const [open, setOpen] = useState(false);
  const [from, setFrom] = useState("");
  const [to, setTo] = useState("");

  const current = filter.range
    ? t(OPTIONS.find(([v]) => v === filter.range)![1])
    : `${toInput(filter.from)} – ${toInput(filter.to)}`;

  const onOpenChange = (o: boolean) => {
    if (o) {
      setFrom(toInput(filter.from));
      setTo(toInput(filter.to));
    }
    setOpen(o);
  };

  const f = parseDay(from);
  const e = parseDay(to);
  // Bitiş günü dahildir: o günün son milisaniyesi.
  const fromMs = f?.getTime();
  const toMs = e ? e.getTime() + DAY - 1 : undefined;
  const valid = fromMs !== undefined && toMs !== undefined && fromMs < toMs && toMs - fromMs <= MAX_SPAN;
  const selected: DateRange | undefined = f ? { from: f, to: e ?? undefined } : undefined;

  return (
    <Popover open={open} onOpenChange={onOpenChange}>
      <PopoverTrigger asChild>
        <Button variant="outline" size="sm" aria-label={`${t("range.label")}: ${current}`} className="gap-1.5">
          <CalendarDays aria-hidden className="size-4" />
          <span className="num">{current}</span>
        </Button>
      </PopoverTrigger>
      <PopoverContent aria-label={t("range.label")} className="w-auto max-w-[calc(100vw-1rem)]">
        <div className="flex flex-col gap-3 sm:flex-row">
          <div role="group" aria-label={t("range.presets")} className="flex shrink-0 flex-col gap-0.5 sm:w-36">
            {OPTIONS.map(([v, l]) => (
              <button
                key={v}
                type="button"
                aria-pressed={filter.range === v}
                onClick={() => {
                  setRange(v);
                  setOpen(false);
                }}
                className={cn(
                  "flex h-8 items-center justify-between gap-2 rounded-control border-0 bg-transparent px-2 text-left text-sm shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent",
                  filter.range === v && "bg-surface-2 font-medium",
                )}
              >
                {t(l)}
                {filter.range === v && <Check aria-hidden className="size-4" />}
              </button>
            ))}
          </div>
          <div className="flex flex-col gap-2 sm:border-l sm:border-border sm:pl-3">
            <div className="text-xs font-medium text-muted">{t("range.customTitle")}</div>
            <Suspense fallback={<Skeleton className="h-[260px] w-[252px]" />}>
              <Calendar
                mode="range"
                numberOfMonths={1}
                selected={selected}
                defaultMonth={f ?? new Date(filter.from)}
                weekStartsOn={lang === "tr" ? 1 : 0}
                onSelect={(r) => {
                  setFrom(r?.from ? toInput(r.from.getTime()) : "");
                  setTo(r?.to ? toInput(r.to.getTime()) : "");
                }}
              />
            </Suspense>
            <div className="flex gap-2">
              <div className="flex flex-1 flex-col gap-1">
                <Label htmlFor="range-from">{t("range.from")}</Label>
                <Input id="range-from" type="date" value={from} onChange={(ev) => setFrom(ev.target.value)} />
              </div>
              <div className="flex flex-1 flex-col gap-1">
                <Label htmlFor="range-to">{t("range.to")}</Label>
                <Input id="range-to" type="date" value={to} onChange={(ev) => setTo(ev.target.value)} />
              </div>
            </div>
            {from !== "" && to !== "" && !valid && (
              <p role="alert" className="m-0 text-xs text-danger-text">
                {t("range.invalid")}
              </p>
            )}
            <Button
              size="sm"
              disabled={!valid}
              onClick={() => {
                setCustomRange(fromMs!, toMs!);
                setOpen(false);
              }}
            >
              {t("common.apply")}
            </Button>
          </div>
        </div>
      </PopoverContent>
    </Popover>
  );
}
