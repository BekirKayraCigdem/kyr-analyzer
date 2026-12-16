import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as M from "@radix-ui/react-dropdown-menu";
import { cn } from "../../lib/cn";

export const DropdownMenu = M.Root;
export const DropdownMenuTrigger = M.Trigger;
export const DropdownMenuGroup = M.Group;

export const DropdownMenuContent = forwardRef<ElementRef<typeof M.Content>, ComponentPropsWithoutRef<typeof M.Content>>(
  function DropdownMenuContent({ className, sideOffset = 4, ...p }, ref) {
    return (
      <M.Portal>
        <M.Content
          ref={ref}
          sideOffset={sideOffset}
          className={cn("z-50 min-w-40 rounded-control border border-border bg-surface p-1 text-sm text-fg", className)}
          {...p}
        />
      </M.Portal>
    );
  },
);

export const DropdownMenuItem = forwardRef<ElementRef<typeof M.Item>, ComponentPropsWithoutRef<typeof M.Item>>(
  function DropdownMenuItem({ className, ...p }, ref) {
    return (
      <M.Item
        ref={ref}
        className={cn(
          "flex cursor-pointer select-none items-center gap-2 rounded px-2 py-1.5 outline-none data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[highlighted]:bg-surface-2",
          className,
        )}
        {...p}
      />
    );
  },
);

export const DropdownMenuLabel = forwardRef<ElementRef<typeof M.Label>, ComponentPropsWithoutRef<typeof M.Label>>(
  function DropdownMenuLabel({ className, ...p }, ref) {
    return <M.Label ref={ref} className={cn("px-2 py-1.5 text-xs text-muted", className)} {...p} />;
  },
);

export const DropdownMenuSeparator = forwardRef<ElementRef<typeof M.Separator>, ComponentPropsWithoutRef<typeof M.Separator>>(
  function DropdownMenuSeparator({ className, ...p }, ref) {
    return <M.Separator ref={ref} className={cn("-mx-1 my-1 h-px bg-border", className)} {...p} />;
  },
);
