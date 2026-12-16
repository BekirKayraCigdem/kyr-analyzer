import type { ReactNode } from "react";
import { cn } from "../../lib/cn";
import { Label } from "./label";

// Form alanı: etiket + denetim + yardım metni + satır içi hata. Hata role=alert ile duyurulur.
export function Field({
  label,
  htmlFor,
  help,
  error,
  className,
  children,
}: {
  label: ReactNode;
  htmlFor?: string;
  help?: ReactNode;
  error?: ReactNode;
  className?: string;
  children: ReactNode;
}) {
  return (
    <div className={cn("grid gap-1.5", className)}>
      <Label htmlFor={htmlFor}>{label}</Label>
      {children}
      {help && <p className="m-0 text-xs text-muted">{help}</p>}
      {error && (
        <p role="alert" className="m-0 text-xs text-danger-text">
          {error}
        </p>
      )}
    </div>
  );
}

// Küçük, tek satırlık form hatası (kutu/hata özeti için).
export function FormError({ children }: { children: ReactNode }) {
  return (
    <p role="alert" className="form-error m-0 rounded-control border border-danger/40 bg-danger/10 px-3 py-2 text-sm text-danger-text">
      {children}
    </p>
  );
}
