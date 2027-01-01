import { Info } from "lucide-react";
import { useT } from "../../i18n";
import { cn } from "../../lib/cn";
import { Popover, PopoverContent, PopoverTrigger } from "./popover";

// Açıklamanın ilk cümlesi görünür, kalanı bilgi düğmesindedir: sayfa yazıyla dolmaz, içerik de kaybolmaz.
export function splitText(text: string): [string, string] {
  const m = /^(.*?[.!?])\s+(?=\p{Lu})(.+)$/su.exec(text);
  return m ? [m[1], m[2]] : [text, ""];
}

export function InfoText({ text, className }: { text: string; className?: string }) {
  const { t } = useT();
  const [lead, rest] = splitText(text);
  return (
    <p className={cn("m-0 text-muted", className)}>
      {lead}
      {rest && (
        <Popover>
          <PopoverTrigger asChild>
            <button type="button" aria-label={t("common.moreInfo")} className="ml-1 inline-grid size-6 cursor-pointer place-items-center rounded-full border-0 bg-transparent p-0 align-middle text-muted shadow-none hover:bg-surface-2 hover:text-fg focus-visible:outline-2 focus-visible:outline-accent">
              <Info size={15} aria-hidden="true" />
            </button>
          </PopoverTrigger>
          <PopoverContent align="start" className="max-w-sm leading-relaxed">{rest}</PopoverContent>
        </Popover>
      )}
    </p>
  );
}
