import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import { Command as C } from "cmdk";
import { Search } from "lucide-react";
import { cn } from "../../lib/cn";

export const Command = forwardRef<ElementRef<typeof C>, ComponentPropsWithoutRef<typeof C>>(function Command(
  { className, ...p },
  ref,
) {
  return <C ref={ref} className={cn("flex w-full flex-col overflow-hidden rounded-card bg-surface text-fg", className)} {...p} />;
});

export const CommandInput = forwardRef<ElementRef<typeof C.Input>, ComponentPropsWithoutRef<typeof C.Input>>(
  function CommandInput({ className, ...p }, ref) {
    return (
      <div className="flex items-center gap-2 border-b border-border px-3">
        <Search size={16} aria-hidden="true" className="text-muted" />
        <C.Input
          ref={ref}
          className={cn("h-11 w-full rounded-none border-0 bg-transparent px-0 text-sm text-fg outline-none placeholder:text-muted", className)}
          {...p}
        />
      </div>
    );
  },
);

export const CommandList = forwardRef<ElementRef<typeof C.List>, ComponentPropsWithoutRef<typeof C.List>>(
  function CommandList({ className, ...p }, ref) {
    return <C.List ref={ref} className={cn("max-h-80 overflow-y-auto p-1", className)} {...p} />;
  },
);

export const CommandEmpty = forwardRef<ElementRef<typeof C.Empty>, ComponentPropsWithoutRef<typeof C.Empty>>(
  function CommandEmpty({ className, ...p }, ref) {
    return <C.Empty ref={ref} className={cn("px-3 py-6 text-center text-sm text-muted", className)} {...p} />;
  },
);

export const CommandGroup = forwardRef<ElementRef<typeof C.Group>, ComponentPropsWithoutRef<typeof C.Group>>(
  function CommandGroup({ className, ...p }, ref) {
    return (
      <C.Group
        ref={ref}
        className={cn("[&_[cmdk-group-heading]]:px-2 [&_[cmdk-group-heading]]:py-1.5 [&_[cmdk-group-heading]]:text-xs [&_[cmdk-group-heading]]:text-muted", className)}
        {...p}
      />
    );
  },
);

export const CommandItem = forwardRef<ElementRef<typeof C.Item>, ComponentPropsWithoutRef<typeof C.Item>>(
  function CommandItem({ className, ...p }, ref) {
    return (
      <C.Item
        ref={ref}
        className={cn(
          "flex cursor-pointer select-none items-center gap-2 rounded px-2 py-2 text-sm data-[disabled=true]:opacity-50 data-[selected=true]:bg-surface-2",
          className,
        )}
        {...p}
      />
    );
  },
);
