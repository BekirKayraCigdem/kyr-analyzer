import type { HTMLAttributes } from "react";
import { cva, type VariantProps } from "class-variance-authority";
import { cn } from "../../lib/cn";

// Arka plan %15 alfa; metin, tint üzerinde ≥ 4.5:1 olan -text belirteçlerinden.
export const badgeVariants = cva(
  "inline-flex items-center gap-1 rounded-full border border-transparent px-2 py-0.5 text-xs font-medium",
  {
    variants: {
      variant: {
        neutral: "bg-surface-2 text-muted",
        accent: "bg-accent/15 text-accent-text",
        success: "bg-success/15 text-success-text",
        warning: "bg-warning/15 text-warning-text",
        danger: "bg-danger/15 text-danger-text",
      },
    },
    defaultVariants: { variant: "neutral" },
  },
);

export function Badge({ className, variant, ...props }: HTMLAttributes<HTMLSpanElement> & VariantProps<typeof badgeVariants>) {
  return <span className={cn(badgeVariants({ variant }), className)} {...props} />;
}
