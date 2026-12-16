import { cn } from "../lib/cn";
import { SEVERITY_BG, SEVERITY_KEY, SEVERITY_TINT, normalizeSeverity, type Severity } from "../lib/severity";
import { useT } from "../i18n";

// Nokta + metin + hafif zemin: renk tek başına bilgi taşımaz.
export function SeverityBadge({ level, className }: { level: Severity | string; className?: string }) {
  const { t } = useT();
  const s = normalizeSeverity(level);
  return (
    <span
      data-severity={s}
      className={cn("inline-flex items-center gap-1.5 rounded-full px-2 py-0.5 text-xs font-medium text-fg", SEVERITY_TINT[s], className)}
    >
      <span aria-hidden className={cn("size-1.5 rounded-full", SEVERITY_BG[s])} />
      {t(SEVERITY_KEY[s])}
    </span>
  );
}
