"use client";
import { VegetarianSets } from "./VegetarianSets";
import { useState } from "react";
import { api } from "@/lib/api";
import { addDays, dayParts, longDay } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Item, MenuDay } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, Chip, ErrorNote, Loading } from "@/components/ui";

export default function MenuPlanner() {
  const { config } = useSession();
  const menu = useLoad(() => api<{ days: MenuDay[] }>("/admin/menu"), "menu");
  const items = useLoad(() => api<{ items: Item[] }>("/admin/items"), "items");
  const [days, setDays] = useState<string[]>([]);
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState<string | null>(null);
  if (!config || !menu.data || !items.data) return <Loading />;

  const today = config.today;
  const all = Array.from({ length: 30 }, (_, i) => addDays(today, i));
  const byDate = new Map(menu.data.days.map((d) => [d.date, d]));
  const toggleDay = (d: string) => setDays(days.includes(d) ? days.filter((x) => x !== d) : [...days, d]);
  const loadFrom = (d: string) => { setChosen(new Set(byDate.get(d)?.items.map((i) => i.id) ?? [])); };
  const apply = async () => {
    setError(null);
    setSaved(null);
    try {
      for (const d of days) await api(`/admin/menu/${d}`, { method: "PUT", body: { item_ids: [...chosen] } });
      setSaved(`Saved ${days.length} ${days.length === 1 ? "day" : "days"}. Customers can order ${days.filter((d) => d < addDays(today, 14)).length} of them now.`);
      menu.reload();
    } catch (e) {
      setError((e as Error).message);
    }
  };

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-semibold">Menu planner</h1>
        <p className="mt-1 text-muted">Publish up to 30 days ahead. Customers only see the next 14 days, and the window moves forward each morning.</p>
      </div>
      <VegetarianSets items={items.data.items} reload={items.reload} />
      <ErrorNote message={error ?? menu.error ?? items.error} />
      {saved && <p role="status" className="rounded-md border border-[#bfe9d2] bg-leaf-soft px-4 py-2.5 text-leaf">{saved}</p>}
      <div className="grid gap-4 xl:grid-cols-[1fr_22rem]">
        <Card className="p-0">
          <ul className="divide-y divide-line">
            {all.map((d) => {
              const p = dayParts(d);
              const m = byDate.get(d);
              const visible = d < addDays(today, 14);
              return (
                <li key={d}>
                  <label className="flex cursor-pointer items-center gap-3 px-4 py-3 hover:bg-cream/60">
                    <input type="checkbox" className="h-4 w-4 accent-[#ff3008]" checked={days.includes(d)} onChange={() => toggleDay(d)} aria-label={`Select ${longDay(d)}`} />
                    <span className="w-24 shrink-0"><span className="block font-medium">{p.dow} {p.dom} {p.mon}</span>{visible ? <span className="text-xs text-leaf">Visible to customers</span> : <span className="text-xs text-muted">Not visible yet</span>}</span>
                    <span className="flex min-w-0 flex-1 flex-wrap gap-1.5">
                      {m ? m.items.map((i) => <Chip key={i.id} tone={i.active ? "neutral" : "bad"}>{i.name}</Chip>) : <span className="text-sm text-muted">Nothing published</span>}
                    </span>
                    {m && <button type="button" className="shrink-0 text-xs text-brand-dark underline" onClick={(e) => { e.preventDefault(); loadFrom(d); }}>Use this set</button>}
                  </label>
                </li>
              );
            })}
          </ul>
        </Card>
        <Card className="h-fit xl:sticky xl:top-20">
          <h2 className="text-lg font-semibold">Items for the selected days</h2>
          <p className="mb-3 text-sm text-muted">{days.length ? `${days.length} day${days.length > 1 ? "s" : ""} selected` : "Tick the days you want to set."}</p>
          <ul className="max-h-96 space-y-1 overflow-y-auto">
            {items.data.items.filter((i) => i.active).map((i) => (
              <li key={i.id}>
                <label className="flex cursor-pointer items-center gap-2.5 rounded-lg px-2 py-1.5 hover:bg-cream">
                  <input type="checkbox" className="h-4 w-4 accent-[#ff3008]" checked={chosen.has(i.id)} onChange={() => { const n = new Set(chosen); if (n.has(i.id)) n.delete(i.id); else n.add(i.id); setChosen(n); }} />
                  <span className="flex-1">{i.name}</span>{i.kind === "thali" && <Chip tone="brand">Thali</Chip>}
                </label>
              </li>
            ))}
          </ul>
          <div className="mt-4 flex gap-2">
            <Button className="flex-1" disabled={!days.length} onClick={apply}>Apply to {days.length || "…"} {days.length === 1 ? "day" : "days"}</Button>
            <Button variant="ghost" onClick={() => { setDays([]); setChosen(new Set()); }}>Reset</Button>
          </div>
        </Card>
      </div>
    </div>
  );
}
