import { DayPicker, type DayPickerProps } from "react-day-picker";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { cn } from "../../lib/cn";

// shadcn tarzı Calendar: react-day-picker + Tailwind sınıfları (stil dosyası içe aktarılmaz).
export function Calendar({ className, classNames, ...p }: DayPickerProps) {
  return (
    <DayPicker
      showOutsideDays
      className={cn("p-1", className)}
      classNames={{
        months: "relative flex flex-col gap-4",
        month: "flex flex-col gap-2",
        month_caption: "flex h-8 items-center justify-center text-sm font-medium",
        nav: "absolute inset-x-0 top-0 flex items-center justify-between",
        button_previous:
          "inline-flex size-8 items-center justify-center rounded-control border-0 bg-transparent p-0 text-muted shadow-none hover:bg-surface-2 hover:text-fg focus-visible:outline-2 focus-visible:outline-accent",
        button_next:
          "inline-flex size-8 items-center justify-center rounded-control border-0 bg-transparent p-0 text-muted shadow-none hover:bg-surface-2 hover:text-fg focus-visible:outline-2 focus-visible:outline-accent",
        month_grid: "border-collapse",
        weekday: "size-8 text-xs font-normal text-muted",
        week: "",
        day: "size-8 p-0 text-center text-sm",
        day_button:
          "size-8 rounded-control border-0 bg-transparent p-0 text-fg shadow-none hover:bg-surface-2 focus-visible:outline-2 focus-visible:outline-accent",
        today: "font-semibold text-accent-text",
        outside: "opacity-40",
        disabled: "opacity-30",
        selected: "[&>button]:bg-accent-strong [&>button]:text-on-accent [&>button:hover]:bg-accent-strong-hover",
        range_middle: "bg-accent-soft [&>button]:bg-transparent [&>button]:text-fg",
        hidden: "invisible",
        ...classNames,
      }}
      components={{
        Chevron: ({ orientation }) =>
          orientation === "left" ? <ChevronLeft aria-hidden className="size-4" /> : <ChevronRight aria-hidden className="size-4" />,
      }}
      {...p}
    />
  );
}
