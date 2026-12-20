"use client";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { api } from "@/lib/api";
import { addBulk, pruneCart, setQty, useCart } from "@/lib/cart";
import { addDays, dayParts, longDay, money } from "@/lib/format";
import type { Item, MenuDay } from "@/lib/types";
import { Button, Card, Chip, ErrorNote, Loading, Photo, Stepper } from "@/components/ui";
import { useSession } from "@/components/session";

function ItemCard({ item, date, qty, closed }: { item: Item; date: string; qty: number; closed: boolean }) {
  return (
    <Card className="flex gap-4 p-3 sm:p-4">
      <Photo itemKey={item.photo_key} name={item.name} kind={item.kind} className="h-24 w-24 shrink-0 rounded-xl sm:h-28 sm:w-28" />
      <div className="flex min-w-0 flex-1 flex-col">
        <div className="flex items-start justify-between gap-2">
          <h3 className="text-lg font-semibold leading-snug">{item.name}</h3>
          {item.kind === "thali" && <Chip tone="brand">Thali</Chip>}
        </div>
        <p className="mt-0.5 line-clamp-2 text-sm text-muted">{item.description}</p>
        <div className="mt-auto flex items-center justify-between pt-2">
          <span className="font-display text-lg font-semibold">{money(item.price_cents)}</span>
          {closed ? (
            <span className="text-sm text-muted">Closed</span>
          ) : qty === 0 ? (
            <Button size="sm" variant="soft" onClick={() => setQty(date, item.id, 1)}>Add</Button>
          ) : (
            <Stepper qty={qty} label={item.name} onChange={(n) => setQty(date, item.id, n)} />
          )}
        </div>
      </div>
    </Card>
  );
}

function BulkPanel({ days: allDays }: { days: MenuDay[] }) {
  const days = useMemo(() => allDays.filter((d) => d.open !== false), [allDays]);
  const items = useMemo(() => {
    const m = new Map<string, { item: Item; dates: string[] }>();
    for (const d of days) for (const it of d.items) (m.get(it.id) ?? m.set(it.id, { item: it, dates: [] }).get(it.id)!).dates.push(d.date);
    return [...m.values()].filter((v) => v.dates.length > 1).sort((a, b) => b.dates.length - a.dates.length);
  }, [days]);
  const [itemId, setItemId] = useState("");
  const [qty, setQ] = useState(1);
  const [picked, setPicked] = useState<string[]>([]);
  const current = items.find((i) => i.item.id === (itemId || items[0]?.item.id));
  if (!current) return null;
  const dates = current.dates;
  const chosen = picked.filter((d) => dates.includes(d));
  const toggle = (d: string) => setPicked(chosen.includes(d) ? chosen.filter((x) => x !== d) : [...chosen, d]);
  const weekdays = dates.filter((d) => !dayParts(d).weekend);
  return (
    <Card className="bg-saffron-soft/50">
      <h2 className="text-xl font-semibold">Order in bulk</h2>
      <p className="mt-0.5 text-sm text-muted">Pick one meal, choose the days, and we add it to your cart in one go.</p>
      <div className="mt-4 flex flex-wrap items-end gap-3">
        <label className="min-w-48 flex-1">
          <span className="mb-1 block text-sm font-medium">Meal</span>
          <select value={current.item.id} onChange={(e) => { setItemId(e.target.value); setPicked([]); }} className="w-full rounded-xl border border-line bg-white px-3 py-2.5">
            {items.map(({ item, dates: ds }) => (
              <option key={item.id} value={item.id}>{item.name} — {money(item.price_cents)} ({ds.length} days)</option>
            ))}
          </select>
        </label>
        <div>
          <span className="mb-1 block text-sm font-medium">Per day</span>
          <Stepper qty={qty} label="meals per day" onChange={(n) => setQ(Math.max(1, n))} />
        </div>
      </div>
      <div className="mt-4 flex flex-wrap gap-2" role="group" aria-label="Days">
        {dates.map((d) => {
          const p = dayParts(d);
          const on = chosen.includes(d);
          return (
            <button key={d} type="button" aria-pressed={on} onClick={() => toggle(d)}
              className={`rounded-xl border px-3 py-1.5 text-sm transition-colors ${on ? "border-saffron bg-saffron text-white" : "border-line bg-white hover:border-saffron"}`}>
              {p.dow} {p.dom}
            </button>
          );
        })}
      </div>
      <div className="mt-4 flex flex-wrap items-center gap-2">
        <Button size="sm" variant="ghost" onClick={() => setPicked(dates)}>All days</Button>
        <Button size="sm" variant="ghost" onClick={() => setPicked(weekdays)}>Weekdays</Button>
        <Button size="sm" variant="ghost" onClick={() => setPicked([])}>Clear</Button>
        <Button className="ml-auto" disabled={!chosen.length} onClick={() => { addBulk(current.item.id, qty, chosen); setPicked([]); }}>
          Add {chosen.length || ""} {chosen.length === 1 ? "day" : "days"} to cart
        </Button>
      </div>
    </Card>
  );
}

export default function Home() {
  const { config } = useSession();
  const cart = useCart();
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);

  useEffect(() => {
    api<{ days: MenuDay[] }>("/menu")
      .then((r) => { setDays(r.days); pruneCart(new Set(r.days.filter((d) => d.open !== false).map((d) => d.date))); })
      .catch((e: Error) => setError(e.message));
  }, []);

  const byDate = useMemo(() => new Map((days ?? []).map((d) => [d.date, d])), [days]);
  const strip = useMemo(() => (config ? Array.from({ length: 14 }, (_, i) => addDays(config.today, i)) : []), [config]);
  const active = selected && byDate.has(selected) ? selected : days?.[0]?.date ?? null;
  const activeDay = active ? byDate.get(active) : undefined;

  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  const itemsCents = Object.entries(cart).reduce((sum, [date, lines]) =>
    sum + Object.entries(lines).reduce((s, [id, q]) => s + q * (byDate.get(date)?.items.find((i) => i.id === id)?.price_cents ?? 0), 0), 0);

  return (
    <main className="mx-auto max-w-5xl px-4 pb-32 pt-8">
      <section className="mb-8">
        <h1 className="max-w-xl text-4xl font-semibold leading-tight sm:text-5xl">Home-cooked, <span className="text-saffron">ordered ahead.</span></h1>
        <p className="mt-3 max-w-xl text-lg text-muted">
          Pick the days you want over the next fortnight. Cooked fresh each morning, delivered by {config?.delivery_time ?? "noon"}.
        </p>
      </section>

      {error && <ErrorNote message={error} />}
      {!days && !error && <Loading label="Loading the menu" />}
      {days && days.length === 0 && <Card>The menu for the coming days is being planned. Please check back soon.</Card>}

      {days && days.length > 0 && (
        <>
          <div className="no-scrollbar -mx-4 flex gap-2 overflow-x-auto px-4 pb-3" role="tablist" aria-label="Days">
            {strip.map((date) => {
              const p = dayParts(date);
              const has = byDate.has(date);
              const on = active === date;
              const count = Object.values(cart[date] ?? {}).reduce((a, b) => a + b, 0);
              return (
                <button key={date} role="tab" aria-selected={on} disabled={!has} onClick={() => setSelected(date)}
                  className={`relative flex w-16 shrink-0 flex-col items-center rounded-2xl border px-2 py-2.5 transition-colors ${
                    on ? "border-ink bg-ink text-cream" : has ? "border-line bg-paper hover:border-saffron" : "border-dashed border-line bg-transparent text-muted/60"}`}>
                  <span className="text-xs uppercase tracking-wide">{p.dow}</span>
                  <span className="font-display text-2xl leading-none">{p.dom}</span>
                  <span className="text-xs">{p.mon}</span>
                  {count > 0 && <span className="absolute -right-1 -top-1 flex h-5 min-w-5 items-center justify-center rounded-full bg-saffron px-1 text-xs font-medium text-white">{count}</span>}
                </button>
              );
            })}
          </div>

          {activeDay && (
            <section className="mt-4" aria-label={`Menu for ${longDay(activeDay.date)}`}>
              <h2 className="mb-3 text-2xl font-semibold">{longDay(activeDay.date)}</h2>
              {activeDay.open === false && <p role="status" className="mb-3 rounded-xl border border-line bg-paper px-4 py-2.5 text-muted">Ordering for this day has closed. Pick another day to order.</p>}
              <div className="grid gap-3 sm:grid-cols-2">
                {activeDay.items.map((it) => <ItemCard key={it.id} item={it} date={activeDay.date} qty={cart[activeDay.date]?.[it.id] ?? 0} closed={activeDay.open === false} />)}
              </div>
            </section>
          )}

          <div className="mt-10"><BulkPanel days={days} /></div>
        </>
      )}

      {meals > 0 && (
        <div className="fixed inset-x-0 bottom-0 z-40 border-t border-line bg-paper/95 px-4 py-3 backdrop-blur">
          <div className="mx-auto flex max-w-5xl items-center justify-between gap-3">
            <div>
              <p className="font-medium">{meals} {meals === 1 ? "meal" : "meals"} · {Object.keys(cart).length} {Object.keys(cart).length === 1 ? "day" : "days"}</p>
              <p className="text-sm text-muted">{money(itemsCents)} before delivery</p>
            </div>
            <Link href="/checkout"><Button>Review &amp; checkout</Button></Link>
          </div>
        </div>
      )}
    </main>
  );
}
