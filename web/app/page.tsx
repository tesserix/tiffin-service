"use client";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { api } from "@/lib/api";
import { addBulk, pruneCart, setQty, useCart } from "@/lib/cart";
import { addDays, dayParts, longDay, money } from "@/lib/format";
import type { Item, MenuDay } from "@/lib/types";
import { Button, Card, ErrorNote, Loading, Photo, Stepper } from "@/components/ui";
import { useSession } from "@/components/session";

function ItemCard({ item, date, qty, closed }: { item: Item; date: string; qty: number; closed: boolean }) {
  return (
    <article className="group flex flex-col">
      <div className="relative overflow-hidden rounded-2xl">
        <Photo itemKey={item.photo_key} name={item.name} kind={item.kind} className="aspect-[4/3] w-full transition-transform duration-300 group-hover:scale-[1.03]" />
        {!closed && (
          <div className="absolute bottom-3 right-3">
            {qty === 0 ? (
              <button onClick={() => setQty(date, item.id, 1)} aria-label={`Add ${item.name}`}
                className="flex h-10 w-10 items-center justify-center rounded-full bg-white text-2xl font-medium shadow-md transition-transform hover:scale-105 active:scale-95">+</button>
            ) : (
              <div className="rounded-full bg-white shadow-md"><Stepper qty={qty} label={item.name} onChange={(n) => setQty(date, item.id, n)} /></div>
            )}
          </div>
        )}
        {item.kind === "thali" && <span className="absolute left-3 top-3 rounded-full bg-white px-2.5 py-1 text-xs font-bold">Thali</span>}
      </div>
      <h3 className="mt-2.5 text-[17px] font-bold leading-snug">{item.name}</h3>
      <p className="mt-0.5 text-[15px] font-semibold">{money(item.price_cents)}</p>
      <p className="mt-0.5 line-clamp-2 text-sm text-muted">{item.description}</p>
    </article>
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
    <div className="rounded-3xl bg-cream p-6 sm:p-8">
      <h2 className="text-2xl font-extrabold tracking-tight">Plan your week</h2>
      <p className="mt-1 text-muted">Pick one meal, choose the days, and we add it to your cart in one go.</p>
      <div className="mt-4 flex flex-wrap items-end gap-3">
        <label className="min-w-48 flex-1">
          <span className="mb-1 block text-sm font-medium">Meal</span>
          <select value={current.item.id} onChange={(e) => { setItemId(e.target.value); setPicked([]); }} className="w-full rounded-xl border border-line bg-white px-3 py-3">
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
              className={`rounded-full px-4 py-2 text-sm font-semibold transition-colors ${on ? "bg-ink text-white" : "bg-white hover:bg-line"}`}>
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
    </div>
  );
}

export default function Home() {
  const { config, user, ready } = useSession();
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
  const active = selected && byDate.has(selected) ? selected : (days?.find((d) => d.open !== false) ?? days?.[0])?.date ?? null;
  const activeDay = active ? byDate.get(active) : undefined;

  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  const itemsCents = Object.entries(cart).reduce((sum, [date, lines]) =>
    sum + Object.entries(lines).reduce((s, [id, q]) => s + q * (byDate.get(date)?.items.find((i) => i.id === id)?.price_cents ?? 0), 0), 0);

  const label = (date: string) => {
    if (config && date === config.today) return "Today";
    if (config && date === addDays(config.today, 1)) return "Tomorrow";
    const p = dayParts(date);
    return `${p.dow} ${p.dom}`;
  };
  const thalis = activeDay?.items.filter((i) => i.kind === "thali") ?? [];
  const singles = activeDay?.items.filter((i) => i.kind !== "thali") ?? [];
  const grid = (list: Item[], d: MenuDay) => (
    <div className="grid grid-cols-2 gap-x-4 gap-y-7 md:grid-cols-3 lg:grid-cols-4">
      {list.map((it) => <ItemCard key={it.id} item={it} date={d.date} qty={cart[d.date]?.[it.id] ?? 0} closed={d.open === false} />)}
    </div>
  );

  return (
    <main className="mx-auto max-w-6xl px-4 pb-32 pt-5">
      <section className="relative overflow-hidden rounded-3xl bg-gradient-to-br from-brand to-[#ff7a45] px-6 py-8 text-white sm:px-10 sm:py-12">
        <div className="relative z-10 max-w-lg">
          <h1 className="text-4xl font-extrabold leading-[1.05] tracking-tight sm:text-5xl">Home-cooked meals, delivered.</h1>
          <p className="mt-3 text-lg text-white/90">Order a day or a whole fortnight ahead. Cooked fresh each morning, at your door by {config?.delivery_time ?? "12:00"}.</p>
          <div className="mt-5 flex flex-wrap gap-2 text-sm font-semibold">
            <span className="rounded-full bg-white px-3.5 py-1.5 text-ink">Free delivery within {config?.delivery_bands[0]?.max_km ?? 7} km</span>
            <span className="rounded-full bg-black/25 px-3.5 py-1.5">Order up to 14 days ahead</span>
            <span className="rounded-full bg-black/25 px-3.5 py-1.5">Free changes until 24 h before</span>
          </div>
        </div>
        <div aria-hidden className="absolute right-10 top-1/2 hidden -translate-y-1/2 select-none text-[10rem] leading-none sm:block">🍛</div>
      </section>

      {ready && !user && (
        <p className="mt-4 rounded-2xl bg-cream px-4 py-3 text-[15px]"><strong>Browse freely.</strong> To place an order you&apos;ll sign in and share your delivery address, so we can deliver and keep you updated.</p>
      )}

      {error && <div className="mt-4"><ErrorNote message={error} /></div>}
      {!days && !error && <Loading label="Loading the menu" />}
      {days && days.length === 0 && <Card className="mt-6">The menu for the coming days is being planned. Please check back soon.</Card>}

      {days && days.length > 0 && (
        <>
          <div className="no-scrollbar sticky top-[57px] z-20 -mx-4 mt-5 flex gap-2 overflow-x-auto bg-white/95 px-4 py-3 backdrop-blur" role="tablist" aria-label="Days">
            {strip.map((date) => {
              const has = byDate.has(date);
              const on = active === date;
              const count = Object.values(cart[date] ?? {}).reduce((a, b) => a + b, 0);
              return (
                <button key={date} role="tab" aria-selected={on} disabled={!has} onClick={() => setSelected(date)}
                  className={`relative shrink-0 rounded-full px-4 py-2.5 text-sm font-semibold transition-colors ${on ? "bg-ink text-white" : has ? "bg-cream hover:bg-line" : "bg-transparent text-muted/50 line-through"}`}>
                  {label(date)}
                  {count > 0 && <span className="ml-2 inline-flex h-5 min-w-5 items-center justify-center rounded-full bg-brand px-1.5 text-xs text-white">{count}</span>}
                </button>
              );
            })}
          </div>

          {activeDay && (
            <section className="mt-3" aria-label={`Menu for ${longDay(activeDay.date)}`}>
              <h2 className="text-2xl font-extrabold tracking-tight">{longDay(activeDay.date)}</h2>
              {activeDay.open === false && <p role="status" className="mt-3 rounded-2xl bg-cream px-4 py-3 text-muted">Ordering for this day has closed. Pick another day to order.</p>}
              {thalis.length > 0 && <><h3 className="mb-3 mt-6 text-xl">Thalis</h3>{grid(thalis, activeDay)}</>}
              {singles.length > 0 && <><h3 className="mb-3 mt-9 text-xl">À la carte</h3>{grid(singles, activeDay)}</>}
            </section>
          )}

          <div className="mt-12"><BulkPanel days={days} /></div>
        </>
      )}

      {meals > 0 && (
        <div className="pointer-events-none fixed inset-x-0 bottom-4 z-40 px-4">
          <Link href="/checkout" className="pointer-events-auto mx-auto flex max-w-xl items-center justify-between rounded-full bg-ink px-6 py-4 text-white shadow-xl hover:bg-black">
            <span className="flex h-7 min-w-7 items-center justify-center rounded-full bg-brand px-2 text-sm font-bold">{meals}</span>
            <span className="font-bold">{user ? "View cart" : "Sign in to order"}</span>
            <span className="font-bold tabular-nums">{money(itemsCents)}</span>
          </Link>
        </div>
      )}
    </main>
  );
}
