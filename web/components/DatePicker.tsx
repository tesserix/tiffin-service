"use client";
import { CalendarDays, ChevronLeft, ChevronRight, Clock3 } from "lucide-react";
import { useState } from "react";
import { addDays, clock12, dayLabel } from "@/lib/format";
import { Popover, PopoverContent, PopoverTrigger } from "./shadcn/popover";
import { Button } from "./ui";

type Props = { value: string; onChange: (value: string) => void; label: string };
const trigger = "inline-flex min-h-11 items-center justify-center gap-2 rounded-xl border border-line bg-white px-3 text-sm font-semibold shadow-xs hover:border-brand data-[state=open]:ring-2 data-[state=open]:ring-brand/20";

export function DatePicker({ value, onChange, label, min, max }: Props & { min?: string; max?: string }) {
  const [open, setOpen] = useState(false);
  const [month, setMonth] = useState(value.slice(0, 7));
  const first = month + "-01";
  const start = new Date(first + "T00:00:00");
  const previous = addDays(first, -1).slice(0, 7);
  const next = addDays(first, 31).slice(0, 7);
  return (
    <Popover open={open} onOpenChange={v => { setMonth(value.slice(0, 7)); setOpen(v); }}>
      <PopoverTrigger aria-label={label} className={trigger}>
        <CalendarDays size={16} className="text-brand" />{dayLabel(value)}
      </PopoverTrigger>
      <PopoverContent aria-label={label} collisionPadding={8} className="w-80 max-w-[calc(100vw-16px)] p-2">
        <div className="flex items-center justify-between">
          <Button variant="soft" aria-label="Previous month" disabled={!!min && previous < min.slice(0, 7)} onClick={() => setMonth(previous)}><ChevronLeft size={16} /></Button>
          <strong aria-live="polite">{start.toLocaleDateString("en-AU", { month: "long", year: "numeric" })}</strong>
          <Button variant="soft" aria-label="Next month" disabled={!!max && next > max.slice(0, 7)} onClick={() => setMonth(next)}><ChevronRight size={16} /></Button>
        </div>
        <div className="mt-2 grid grid-cols-7 text-center text-sm">
          {["Mo","Tu","We","Th","Fr","Sa","Su"].map(name => <span className="py-2 text-xs text-muted" key={name}>{name}</span>)}
          {Array.from({length: 42}, (_, i) => {
            const date = addDays(first, i - (start.getDay() + 6) % 7);
            if (!date.startsWith(month)) return <span key={date} />;
            return <button key={date} type="button" aria-pressed={value === date}
              disabled={!!min && date < min || !!max && date > max}
              aria-label={new Date(date + "T00:00:00").toLocaleDateString("en-AU", { dateStyle: "full" })}
              onClick={() => { onChange(date); setOpen(false); }}
              className="min-h-10 rounded-xl hover:bg-brand-soft disabled:opacity-35 aria-pressed:bg-brand aria-pressed:font-semibold aria-pressed:text-white">
              {Number(date.slice(-2))}
            </button>;
          })}
        </div>
      </PopoverContent>
    </Popover>
  );
}

export function DayNavigator({ day, today, onChange }: { day: string; today: string; onChange: Props["onChange"] }) {
  return <div className="flex flex-wrap items-center gap-1">
    <Button className="size-11 p-0" variant="ghost" aria-label="Previous day" onClick={() => onChange(addDays(day, -1))}><ChevronLeft size={17} /></Button>
    <DatePicker label="Day" value={day} onChange={onChange} />
    <Button className="size-11 p-0" variant="ghost" aria-label="Next day" onClick={() => onChange(addDays(day, 1))}><ChevronRight size={17} /></Button>
    <Button variant="soft" onClick={() => onChange(today)}>Today</Button>
  </div>;
}

export function TimePicker({ value, onChange, label }: Props) {
  const [hour, minute] = value.split(":");
  return <Popover>
    <PopoverTrigger aria-label={label} className={trigger}><Clock3 size={16} />{clock12(value)}</PopoverTrigger>
    <PopoverContent aria-label={label} className="grid w-52 grid-cols-2 gap-2 p-2">
      {["Hour", "Minute"].map((name, index) => (
        <div key={name}>
          <p className="py-2 text-center text-xs font-semibold text-muted">{name}</p>
          <div className="max-h-48 overflow-y-auto">
            {Array.from({ length: index ? 60 : 24 }, (_, i) => {
              const n = String(i).padStart(2, "0");
              return <button type="button" key={n} className="block min-h-11 w-full rounded-lg text-sm hover:bg-brand-soft aria-pressed:bg-brand aria-pressed:text-white"
                aria-pressed={n === (index ? minute : hour)} onClick={() => onChange(index ? hour + ":" + n : n + ":" + minute)}>
                {index ? n : clock12(n + ":00")}
              </button>;
            })}
          </div>
        </div>
      ))}
    </PopoverContent>
  </Popover>;
}
