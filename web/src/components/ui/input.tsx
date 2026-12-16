import { forwardRef, type InputHTMLAttributes } from "react";
import { cn } from "../../lib/cn";

export const fieldClass =
  "h-8 w-full rounded-control border border-border bg-surface px-2.5 text-sm text-fg placeholder:text-muted transition-colors hover:border-muted focus-visible:border-accent focus-visible:outline-2 focus-visible:outline-offset-0 focus-visible:outline-accent disabled:cursor-not-allowed disabled:opacity-50 aria-[invalid=true]:border-danger aria-[invalid=true]:outline-danger";

export const Input = forwardRef<HTMLInputElement, InputHTMLAttributes<HTMLInputElement>>(function Input(
  { className, type = "text", ...p },
  ref,
) {
  return <input ref={ref} type={type} className={cn(fieldClass, className)} {...p} />;
});
