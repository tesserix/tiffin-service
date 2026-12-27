"use client";
import { Check, ChevronsUpDown } from "lucide-react";
import { useState } from "react";
import { Command, CommandEmpty, CommandInput, CommandItem, CommandList } from "@/components/shadcn/command";
import { Popover, PopoverContent, PopoverTrigger } from "@/components/shadcn/popover";
import { cn } from "@/lib/utils";

export type Option = { value: string; label: string; hint?: string; disabled?: boolean };

type Props = {
  value: string;
  onChange: (value: string) => void;
  options: Option[];
  label: string;
  placeholder?: string;
  className?: string;
};

export function Select({ value, onChange, options, label, placeholder = "Select…", className }: Props) {
  const [open, setOpen] = useState(false);
  const current = options.find((o) => o.value === value);
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        role="combobox"
        aria-expanded={open}
        aria-label={label}
        className={cn(
          "flex min-h-11 w-full items-center justify-between gap-2 rounded-xl border border-line bg-white shadow-xs px-3 py-2 text-left text-sm text-ink hover:bg-white focus-visible:outline-2 data-[state=open]:border-ink data-[state=open]:bg-white",
          className,
        )}
      >
        <span className={cn("truncate", !current && "text-muted")}>{current?.label ?? placeholder}</span>
        <ChevronsUpDown className="size-4 shrink-0 text-muted" aria-hidden />
      </PopoverTrigger>
      <PopoverContent align="start" collisionPadding={10} className="w-[var(--radix-popover-trigger-width)] max-w-[calc(100vw-20px)] min-w-56 overflow-hidden rounded-2xl p-1 shadow-xl">
        <Command>
          <CommandInput placeholder="Search…" aria-label={`Search ${label}`} />
          <CommandList>
            <CommandEmpty>No matches.</CommandEmpty>
            {options.map((o) => (
              <CommandItem
                key={o.value}
                value={o.value || "__empty"}
                keywords={[o.label, o.hint ?? ""]}
                disabled={o.disabled}
                className="min-h-11 cursor-pointer rounded-xl px-3 data-[selected=true]:bg-brand-soft"
                onSelect={() => {
                  onChange(o.value);
                  setOpen(false);
                }}
              >
                <Check className={cn("size-4", o.value === value ? "opacity-100" : "opacity-0")} aria-hidden />
                <span className="min-w-0 flex-1 whitespace-normal break-words">{o.label}</span>
                {o.hint && <span className="text-xs text-muted">{o.hint}</span>}
              </CommandItem>
            ))}
          </CommandList>
        </Command>
      </PopoverContent>
    </Popover>
  );
}
