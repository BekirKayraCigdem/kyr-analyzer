import { forwardRef, type ComponentPropsWithoutRef, type ElementRef } from "react";
import * as S from "@radix-ui/react-select";
import { Check, ChevronDown } from "lucide-react";
import { cn } from "../../lib/cn";
import { fieldClass } from "./input";

export const Select = S.Root;
export const SelectGroup = S.Group;
export const SelectValue = S.Value;

export const SelectTrigger = forwardRef<ElementRef<typeof S.Trigger>, ComponentPropsWithoutRef<typeof S.Trigger>>(
  function SelectTrigger({ className, children, ...p }, ref) {
    return (
      <S.Trigger
        ref={ref}
        className={cn(fieldClass, "flex items-center justify-between gap-2 text-left shadow-none data-[placeholder]:text-muted", className)}
        {...p}
      >
        {children}
        <S.Icon asChild>
          <ChevronDown aria-hidden className="size-4 shrink-0 text-muted" />
        </S.Icon>
      </S.Trigger>
    );
  },
);

export const SelectContent = forwardRef<ElementRef<typeof S.Content>, ComponentPropsWithoutRef<typeof S.Content>>(
  function SelectContent({ className, children, position = "popper", ...p }, ref) {
    return (
      <S.Portal>
        <S.Content
          ref={ref}
          position={position}
          sideOffset={4}
          className={cn(
            "z-50 max-h-72 min-w-[var(--radix-select-trigger-width)] overflow-hidden rounded-control border border-border bg-surface text-sm text-fg shadow-[var(--shadow-md)]",
            className,
          )}
          {...p}
        >
          <S.Viewport className="p-1">{children}</S.Viewport>
        </S.Content>
      </S.Portal>
    );
  },
);

export const SelectItem = forwardRef<ElementRef<typeof S.Item>, ComponentPropsWithoutRef<typeof S.Item>>(
  function SelectItem({ className, children, ...p }, ref) {
    return (
      <S.Item
        ref={ref}
        className={cn(
          "relative flex cursor-pointer select-none items-center rounded py-1.5 pl-7 pr-2 outline-none data-[disabled]:pointer-events-none data-[disabled]:opacity-50 data-[highlighted]:bg-surface-2",
          className,
        )}
        {...p}
      >
        <span className="absolute left-2 flex size-4 items-center justify-center">
          <S.ItemIndicator>
            <Check aria-hidden className="size-3.5" />
          </S.ItemIndicator>
        </span>
        <S.ItemText>{children}</S.ItemText>
      </S.Item>
    );
  },
);

export const SelectLabel = forwardRef<ElementRef<typeof S.Label>, ComponentPropsWithoutRef<typeof S.Label>>(
  function SelectLabel({ className, ...p }, ref) {
    return <S.Label ref={ref} className={cn("px-2 py-1.5 text-xs text-muted", className)} {...p} />;
  },
);
