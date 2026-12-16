import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as T from "@radix-ui/react-tabs";
import { cn } from "../../lib/cn";

export const Tabs = T.Root;

export const TabsList = forwardRef<ElementRef<typeof T.List>, ComponentPropsWithoutRef<typeof T.List>>(function TabsList(
  { className, ...p },
  ref,
) {
  return <T.List ref={ref} className={cn("inline-flex items-center gap-1 border-b border-border", className)} {...p} />;
});

export const TabsTrigger = forwardRef<ElementRef<typeof T.Trigger>, ComponentPropsWithoutRef<typeof T.Trigger>>(
  function TabsTrigger({ className, ...p }, ref) {
    return (
      <T.Trigger
        ref={ref}
        className={cn(
          "-mb-px h-9 rounded-none border-0 border-b-2 border-transparent bg-transparent px-3 py-0 text-sm font-medium text-muted shadow-none transition-colors hover:text-fg focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-accent disabled:opacity-50 data-[state=active]:border-accent data-[state=active]:text-fg",
          className,
        )}
        {...p}
      />
    );
  },
);

export const TabsContent = forwardRef<ElementRef<typeof T.Content>, ComponentPropsWithoutRef<typeof T.Content>>(
  function TabsContent({ className, ...p }, ref) {
    return <T.Content ref={ref} className={cn("pt-3 focus-visible:outline-2 focus-visible:outline-accent", className)} {...p} />;
  },
);
