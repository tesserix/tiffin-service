"use client";
import Link from "next/link";
import { useEffect, useMemo, useState } from "react";
import { api } from "@/lib/api";
import { addBulk, cartKey, parseKey, pruneCart, setQty, useCart } from "@/lib/cart";
import { addDays, cutoffPhrase, dayParts, longDay, money, priceFor, sizeName, windowLabel } from "@/lib/format";
import type { Item, MenuDay } from "@/lib/types";
import { Select } from "@/components/Select";
import { Button, Card, Chip, ErrorNote, Loading, Photo, Stepper } from "@/components/ui";
import { useSession } from "@/components/session";

function SizePicker({ item, size, onChange }: { item: Item; size: string; onChange: (s: string) => void }) {
  return (
    <div className="mt-2 inline-flex rounded-md border border-line p-0.5" role="group" aria-label={`Size of ${item.name}`}>
      {item.sizes.map((z) => (
        <button key={z.size} type="button" aria-pressed={size === z.size} onClick={() => onChange(z.size)}
          className={`rounded px-2.5 py-1 text-xs font-medium ${size === z.size ? "bg-ink text-white" : "text-muted hover:text-ink"}`}>{sizeName(z.size)}</button>
      ))}
    </div>
  );
}

function ItemCard({ item, date, cart, closed }: { item: Item; date: string; cart: Record<string, number> | undefined; closed: boolean }) {
  const [size, setSize] = useState<string>(item.sizes[0]?.size ?? "");
  const sized = item.sizes.length > 0;
  const key = cartKey(item.id, sized ? size : undefined);
  const qty = cart?.[key] ?? 0;
  const parts = item.sizes.find((z) => z.size === size)?.components ?? [];
  const label = sized ? `${item.name} (${sizeName(size)})` : item.name;
  return (
    <article className="flex flex-col overflow-hidden rounded-lg border border-line bg-white">
      <Photo itemKey={item.photo_key} name={item.name} className="aspect-[16/10] w-full" />
      <div className="flex flex-1 flex-col p-3">
        <h3 className="text-[15px] font-semibold leading-snug">{item.name}</h3>
        <p className="mt-0.5 line-clamp-2 text-[13px] text-muted">{item.description}</p>
        {sized && <SizePicker item={item} size={size} onChange={setSize} />}
        {parts.length > 0 && <p className="mt-2 flex-1 text-[13px] text-muted">{parts.map((c) => `${c.qty} × ${c.name}`).join(" · ")}</p>}
        <div className="mt-3 flex items-center justify-between">
          <span className="font-semibold tabular-nums">{money(priceFor(item, size))}</span>
          {closed ? null : qty === 0 ? (
            <Button size="sm" variant="ghost" onClick={() => setQty(date, key, 1)} aria-label={`Add ${label}`}>Add</Button>
          ) : (
            <Stepper qty={qty} label={label} onChange={(n) => setQty(date, key, n)} />
          )}
        </div>
      </div>
    </article>
  );
}

function BulkPanel({ days: allDays }: { days: MenuDay[] }) {
  const days = useMemo(() => allDays.filter((d) => d.open), [allDays]);
  const items = useMemo(() => {
    const m = new Map<string, { item: Item; dates: string[] }>();
    for (const d of days) for (const it of d.items) (m.get(it.id) ?? m.set(it.id, { item: it, dates: [] }).get(it.id)!).dates.push(d.date);
    return [...m.values()].filter((v) => v.dates.length > 1).sort((a, b) => b.dates.length - a.dates.length);
  }, [days]);
  const [itemId, setItemId] = useState("");
  const [bulkSize, setBulkSize] = useState("");
  const [qty, setQ] = useState(1);
  const [picked, setPicked] = useState<string[]>([]);
  const current = items.find((i) => i.item.id === (itemId || items[0]?.item.id));
  if (!current) return null;
  const dates = current.dates;
  const size = current.item.sizes.find((z) => z.size === bulkSize)?.size ?? current.item.sizes[0]?.size;
  const chosen = picked.filter((d) => dates.includes(d));
  const toggle = (d: string) => setPicked(chosen.includes(d) ? chosen.filter((x) => x !== d) : [...chosen, d]);
  const weekdays = dates.filter((d) => !dayParts(d).weekend);
  return (
    <div className="rounded-lg border border-line bg-cream p-4">
      <h2 className="text-2xl font-semibold tracking-tight">Plan your week</h2>
      <p className="mt-1 text-muted">Pick one meal, choose the days, and we add it to your cart in one go.</p>
      <div className="mt-4 flex flex-wrap items-end gap-3">
        <div className="min-w-48 flex-1">
          <span className="mb-1 block text-sm font-medium">Meal</span>
          <Select label="Meal" value={current.item.id} onChange={(v) => { setItemId(v); setPicked([]); }}
            options={items.map(({ item, dates: ds }) => ({ value: item.id, label: item.name, hint: `${item.sizes.length > 1 ? "from " : ""}${money(item.price_cents)} · ${ds.length} days` }))} />
        </div>
        {size && <div><span className="mb-1 block text-sm font-medium">Size</span><SizePicker item={current.item} size={size} onChange={setBulkSize} /></div>}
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
              className={`rounded-md px-4 py-2 text-sm font-semibold transition-colors ${on ? "bg-ink text-white" : "bg-white hover:bg-line"}`}>
              {p.dow} {p.dom}
            </button>
          );
        })}
      </div>
      <div className="mt-4 flex flex-wrap items-center gap-2">
        <Button size="sm" variant="ghost" onClick={() => setPicked(dates)}>All days</Button>
        <Button size="sm" variant="ghost" onClick={() => setPicked(weekdays)}>Weekdays</Button>
        <Button size="sm" variant="ghost" onClick={() => setPicked([])}>Clear</Button>
        <Button className="ml-auto" disabled={!chosen.length} onClick={() => { addBulk(cartKey(current.item.id, size), qty, chosen); setPicked([]); }}>
          Add {chosen.length || ""} {chosen.length === 1 ? "day" : "days"} to cart
        </Button>
      </div>
    </div>
  );
}

const closedText: Record<string, string> = {
  paused: "The kitchen is not taking new orders right now.",
  closed_day: "The kitchen is closed on this day.",
  cutoff: "Ordering for this day has closed.",
  sold_out: "This day is fully booked.",
};

export default function Home() {
  const { config, user, ready } = useSession();
  const cart = useCart();
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [selected, setSelected] = useState<string | null>(null);

  useEffect(() => {
    api<{ days: MenuDay[] }>("/menu")
      .then((r) => { setDays(r.days); pruneCart(new Set(r.days.filter((d) => d.open).map((d) => d.date))); })
      .catch((e: Error) => setError(e.message));
  }, []);

  const byDate = useMemo(() => new Map((days ?? []).map((d) => [d.date, d])), [days]);
  const strip = useMemo(() => (config ? Array.from({ length: 14 }, (_, i) => addDays(config.today, i)) : []), [config]);
  const active = selected && byDate.has(selected) ? selected : (days?.find((d) => d.open) ?? days?.[0])?.date ?? null;
  const activeDay = active ? byDate.get(active) : undefined;

  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  const itemsCents = Object.entries(cart).reduce((sum, [date, lines]) =>
    sum + Object.entries(lines).reduce((s, [key, q]) => {
      const { item_id, size } = parseKey(key);
      const it = byDate.get(date)?.items.find((i) => i.id === item_id);
      return s + q * (it ? priceFor(it, size) : 0);
    }, 0), 0);

  const label = (date: string) => {
    if (config && date === config.today) return "Today";
    if (config && date === addDays(config.today, 1)) return "Tomorrow";
    const p = dayParts(date);
    return `${p.dow} ${p.dom}`;
  };
  const thalis = activeDay?.items.filter((i) => i.kind === "thali") ?? [];
  const singles = activeDay?.items.filter((i) => i.kind !== "thali") ?? [];
  const grid = (list: Item[], d: MenuDay) => (
    <div className="grid grid-cols-2 gap-4 md:grid-cols-3 lg:grid-cols-4 xl:grid-cols-5">
      {list.map((it) => <ItemCard key={it.id} item={it} date={d.date} cart={cart[d.date]} closed={!d.open} />)}
    </div>
  );

  return (
    <main className="mx-auto max-w-7xl px-6 pb-28 pt-5">
      <div className="flex flex-wrap items-center justify-between gap-x-6 gap-y-3 rounded-2xl bg-brand-soft p-5 sm:p-7">
        <div>
          <h1 className="mb-2 text-2xl font-semibold tracking-tight text-brand sm:text-3xl">Home-cooked meals, delivered</h1>
          <p className="text-sm text-muted">Order up to 14 days ahead. Free delivery within {config?.delivery_bands[0]?.max_km ?? 7} km. Free changes until 24 hours before.</p>
        </div>
        {config?.loyalty.enabled && <Link href="/rewards" className="rounded-full bg-white px-4 py-2 text-sm font-medium text-brand shadow-sm hover:underline">Earn points on every order</Link>}
      </div>

      {config?.paused && <p role="status" className="mt-4 rounded-md border border-line bg-cream px-4 py-2.5 text-sm">{closedText.paused}</p>}
      {ready && !user && <p className="mt-4 text-sm text-muted">You can browse without an account. To order, you will sign in and share your delivery address.</p>}
      {error && <div className="mt-4"><ErrorNote message={error} /></div>}
      {!days && !error && <Loading label="Loading the menu" />}
      {days && days.length === 0 && <Card className="mt-5">The menu for the coming days is being planned. Please check back soon.</Card>}

      {days && days.length > 0 && (
        <>
          <div className="no-scrollbar -mx-6 mt-4 flex gap-1.5 overflow-x-auto px-6" role="tablist" aria-label="Days">
            {strip.map((date) => {
              const d = byDate.get(date);
              const on = active === date;
              const count = Object.values(cart[date] ?? {}).reduce((a, b) => a + b, 0);
              return (
                <button key={date} role="tab" aria-selected={on} disabled={!d} onClick={() => setSelected(date)}
                  className={`shrink-0 rounded-xl border px-3.5 py-3 text-sm font-medium transition-colors ${on ? "border-brand bg-brand text-white" : d ? "border-line bg-white hover:bg-cream" : "border-transparent text-muted/50"} ${d && !d.open && !on ? "text-muted" : ""}`}>
                  {label(date)}
                  {count > 0 && <span className="ml-1.5 rounded bg-brand px-1.5 text-xs text-white">{count}</span>}
                </button>
              );
            })}
          </div>

          {activeDay && (
            <section className="mt-5" aria-label={`Menu for ${longDay(activeDay.date)}`}>
              <div className="mb-3 flex flex-wrap items-baseline justify-between gap-2 border-b border-line pb-2">
                <h2 className="text-lg font-semibold">{longDay(activeDay.date)}</h2>
                <p className="text-sm text-muted">
                  Delivery {windowLabel(activeDay.delivery_start, activeDay.delivery_end)}
                  {activeDay.open && config && <> · Order by {cutoffPhrase(activeDay.cutoff_at, config.timezone, config.today)}</>}
                  {activeDay.open && activeDay.left !== undefined && <> · <span className={activeDay.left <= 5 ? "font-medium text-chili" : ""}>{activeDay.left} meals left</span></>}
                </p>
              </div>
              {activeDay.note && <p className="mb-3 text-sm"><Chip>Note</Chip> {activeDay.note}</p>}
              {!activeDay.open && <p role="status" className="mb-4 rounded-md border border-line bg-cream px-4 py-2.5 text-sm">{closedText[activeDay.reason ?? "cutoff"]} <Link className="font-semibold underline" href={`/chat?date=${activeDay.date}`}>Ask the kitchen</Link> or pick another day.</p>}
              {thalis.length > 0 && <><h3 className="mb-2 text-sm font-semibold uppercase tracking-wide text-muted">Thalis</h3>{grid(thalis, activeDay)}</>}
              {singles.length > 0 && <><h3 className="mb-2 mt-6 text-sm font-semibold uppercase tracking-wide text-muted">À la carte</h3>{grid(singles, activeDay)}</>}
            </section>
          )}

          <div className="mt-8"><BulkPanel days={days} /></div>
        </>
      )}

      {meals > 0 && (
        <div className="pointer-events-none fixed inset-x-0 bottom-4 z-40 px-6">
          <Link href="/checkout" className="pointer-events-auto mx-auto flex max-w-xl items-center justify-between rounded-md bg-ink px-5 py-3 text-white shadow-lg hover:bg-black">
            <span className="rounded bg-white/15 px-2 py-0.5 text-sm font-semibold tabular-nums">{meals}</span>
            <span className="font-semibold">{user ? "View cart" : "Sign in to order"}</span>
            <span className="font-semibold tabular-nums">{money(itemsCents)}</span>
          </Link>
        </div>
      )}
    </main>
  );
}
