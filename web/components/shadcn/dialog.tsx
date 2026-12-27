"use client";

import { Dialog as Primitive } from "radix-ui";
import { X } from "lucide-react";
import type { ComponentProps } from "react";
import { cn } from "@/lib/utils";

export const Dialog = Primitive.Root;
export const DialogTrigger = Primitive.Trigger;
export const DialogTitle = Primitive.Title;

export function DialogContent({
  children, className, side, ...props
}: ComponentProps<typeof Primitive.Content> & { side?: "left" }) {
  return (
    <Primitive.Portal>
      <Primitive.Overlay data-slot="dialog-overlay" className="fixed inset-0 z-50 bg-ink/45 backdrop-blur-xs" />
      <Primitive.Content
        data-slot={side ? "sheet-content" : "dialog-content"}
        aria-describedby={undefined}
        className={cn(
          "fixed z-50 overflow-y-auto overscroll-contain bg-paper p-5 text-ink shadow-xl outline-none",
          side
            ? "inset-y-0 left-0 w-[min(90vw,20rem)]"
            : "inset-x-0 bottom-0 mx-auto max-h-[90dvh] max-w-lg rounded-t-3xl sm:bottom-auto sm:top-1/2 sm:-translate-y-1/2 sm:rounded-2xl sm:p-6",
          className,
        )}
        {...props}
      >
        {children}
        <Primitive.Close aria-label="Close dialog" className="absolute right-3 top-3 grid size-11 place-items-center rounded-xl text-muted hover:bg-cream">
          <X size={18} />
        </Primitive.Close>
      </Primitive.Content>
    </Primitive.Portal>
  );
}
