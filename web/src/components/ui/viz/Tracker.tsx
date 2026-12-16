import { Tooltip, TooltipContent, TooltipProvider, TooltipTrigger } from "../tooltip";
import { cn } from "../../../lib/cn";

export type TrackerBlock = { tooltip: string; color: string };

// Tremor Tracker: durum çubukları (ör. cihaz başına son 24 saat). Her blok odaklanabilir ve ipucu verir.
export function Tracker({ data, className }: { data: TrackerBlock[]; className?: string }) {
  return (
    <TooltipProvider delayDuration={100}>
      <div className={cn("flex h-8 w-full items-stretch gap-px", className)}>
        {data.map((b, i) => (
          <Tooltip key={i}>
            <TooltipTrigger asChild>
              <div
                role="img"
                tabIndex={0}
                aria-label={b.tooltip}
                className={cn(
                  "min-w-px flex-1 rounded-[2px] outline-none transition-opacity hover:opacity-70 focus-visible:outline-2 focus-visible:outline-offset-1 focus-visible:outline-accent",
                  b.color,
                )}
              />
            </TooltipTrigger>
            <TooltipContent>{b.tooltip}</TooltipContent>
          </Tooltip>
        ))}
      </div>
    </TooltipProvider>
  );
}
