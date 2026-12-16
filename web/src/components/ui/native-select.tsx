import { forwardRef, type SelectHTMLAttributes } from "react";
import { ChevronDown } from "lucide-react";
import { cn } from "../../lib/cn";
import { fieldClass } from "./input";

// Yerel <select> (klavye, mobil seçici ve form uyumu için) alan stiliyle. Radix Select gerektirmeyen
// kısa, düz listelerde kullanılır.
export const NativeSelect = forwardRef<HTMLSelectElement, SelectHTMLAttributes<HTMLSelectElement>>(function NativeSelect(
  { className, children, ...p },
  ref,
) {
  return (
    <div className="relative w-full">
      <select ref={ref} className={cn(fieldClass, "appearance-none pr-8", className)} {...p}>
        {children}
      </select>
      <ChevronDown aria-hidden="true" className="pointer-events-none absolute right-2 top-1/2 size-4 -translate-y-1/2 text-muted" />
    </div>
  );
});
