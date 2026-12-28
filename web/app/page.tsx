"use client";
import Link from "next/link";
import { useEffect, useMemo, useRef, useState } from "react";
import { CalendarDays, ChevronDown, ChevronLeft, ChevronRight, Clock3, Plus, Search, ShoppingBag, Truck, Users, X } from "lucide-react";
import { Tabs } from "radix-ui";
import { LogoMark } from "@/components/Logo";
import { availableItem, dishDescription, portionFor } from "@/lib/dishes";
import { useStorefrontMenu } from "@/lib/useStorefrontMenu";
import { addBulk, cartKey, parseKey, pruneCart, setQty, useCart } from "@/lib/cart";
import { addDays, cutoffPhrase, dayParts, hoursLabel, longDay, money, priceFor, sizeName, windowLabel } from "@/lib/format";
import type { Item, MenuDay } from "@/lib/types";
import { Select } from "@/components/Select";
import { Button, Card, Chip, ErrorNote, Loading, Modal, Photo, Stepper } from "@/components/ui";
import { useSession } from "@/components/session";

function SizePicker({ item, size, onChange }: { item: Item; size: string; onChange: (s: string) => void }) {
  return (
    <div className="mt-3 flex w-fit flex-wrap rounded-xl bg-cream p-1" role="group" aria-label={`Size of ${item.name}`}>
      {item.sizes.map((z) => (
        <button key={z.size} type="button" aria-pressed={size === z.size} onClick={() => onChange(z.size)}
          className={`rounded-lg px-2.5 py-2 text-sm font-medium ${size === z.size ? "bg-white text-brand shadow-sm" : "text-muted hover:text-ink"}`}>{sizeName(z.size)}</button>
      ))}
    </div>
  );
}

function Portion({ item, size }: { item: Item; size?: string }) {
  const portion = portionFor(item, size);
  return portion ? <p className="mt-2 text-sm font-medium text-brand">{portion} per serving</p> : null;
}

function ItemCard({ item, date, cart, closed }: { item: Item; date: string; cart: Record<string, number> | undefined; closed: boolean }) {
  const [pickedSize, setSize] = useState("");
  const size = item.sizes.find((z) => z.size === pickedSize)?.size ??
    item.sizes.find((z) => cart?.[cartKey(item.id, z.size)])?.size ?? item.sizes[0]?.size ?? "";
  const sized = item.sizes.length > 0;
  const key = cartKey(item.id, sized ? size : undefined);
  const qty = cart?.[key] ?? 0;
  const parts = item.sizes.find((z) => z.size === size)?.components ?? [];
  const label = sized ? `${item.name} (${sizeName(size)})` : item.name;
  const [open, setOpen] = useState(false);
  const [selected, setSelected] = useState("");
  const photos = Array.from(new Set([item.photo_key, ...(item.photos ?? [])].filter(Boolean)));
  const active = photos.includes(selected) ? selected : photos[0];
  const details = (
    <>
        <p className="mt-1 text-sm text-muted">{dishDescription(item.description)}</p>
        {sized && <SizePicker item={item} size={size} onChange={setSize} />}
        <Portion item={item} size={size} />
        {parts.length > 0 && <p className="mt-2 flex-1 text-[13px] text-muted">{parts.map((c) => `${c.qty} × ${c.name}`).join(" · ")}</p>}
        <div className="mt-auto flex flex-wrap items-center justify-between gap-2 pt-4">
          <span className="text-lg font-semibold tabular-nums">{money(priceFor(item, size))}</span>
          {closed ? null : qty === 0 ? (
            <Button onClick={() => setQty(date, key, 1)} aria-label={`Add ${label}`}><Plus size={16} aria-hidden />Add</Button>
          ) : (
            <Stepper qty={qty} label={label} onChange={(n) => setQty(date, key, n)} />
          )}
        </div>
    </>
  );
  return (
    <article className="flex min-w-0 flex-col overflow-hidden rounded-2xl border border-line bg-paper shadow-panel transition-shadow hover:shadow-lift">
      <button type="button" className="relative" aria-label={`View ${item.name} details`} aria-haspopup="dialog" onClick={() => { setSelected(""); setOpen(true); }}>
        <Photo itemKey={photos[0]} name={item.name} className="aspect-[16/10] w-full" />
        <span className="absolute bottom-2 right-2 rounded-full bg-black/75 px-3 py-1.5 text-xs font-medium text-white">
          {photos.length > 1 ? `${photos.length} photos · Details` : "View details"}
        </span>
      </button>
      <div className="flex flex-1 flex-col p-4">
        <h3 className="text-lg font-semibold leading-snug">{item.name}</h3>
        {details}
      </div>
      {open && <Modal open title={item.name} onClose={() => setOpen(false)}>
        {active && (
          // eslint-disable-next-line @next/next/no-img-element
          <img src={`/media/${active}`} alt={item.name} className="max-h-[38dvh] w-full rounded-xl bg-cream object-contain" />
        )}
        {photos.length > 1 && <div className="my-3 flex gap-2 overflow-x-auto" role="group" aria-label="Dish photos">
          {photos.map((photo, index) => (
            <button key={photo} type="button" aria-label={`Show photo ${index + 1}`} aria-pressed={active === photo}
              onClick={() => setSelected(photo)} className="shrink-0 overflow-hidden rounded-lg border-2 border-transparent aria-pressed:border-brand">
              <Photo itemKey={photo} name="" className="h-14 w-16" />
            </button>
          ))}
        </div>}
        {details}
        <div className="mt-4 flex flex-wrap justify-between gap-3 border-t border-line pt-3 text-sm text-brand underline">
          <Link href="/reviews">Read reviews</Link>
          <Link href="/orders">Review a dish after delivery</Link>
        </div>
      </Modal>}
    </article>
  );
}

function BulkPanel({ strip, byDate }: { strip: string[]; byDate: Map<string, MenuDay> }) {
  const serviceDates = useMemo(() => strip.filter((d) => new Date(d + "T00:00:00Z").getUTCDay() !== 0), [strip]);
  const days = useMemo(() => serviceDates.map((d) => byDate.get(d)).filter((day): day is MenuDay => !!day?.open), [serviceDates, byDate]);
  const items = useMemo(() => {
    const m = new Map<string, { item: Item; dates: string[] }>();
    for (const d of days) for (const it of d.items) (m.get(it.id) ?? m.set(it.id, { item: it, dates: [] }).get(it.id)!).dates.push(d.date);
    return [...m.values()].filter((v) => v.dates.length > 1).sort((a, b) => b.dates.length - a.dates.length);
  }, [days]);
  const [itemId, setItemId] = useState("");
  const [bulkSize, setBulkSize] = useState("");
  const [qty, setQ] = useState(1);
  const [picked, setPicked] = useState<string[]>([]);
  const current = items.find((i) => i.item.id === itemId) ?? items[0];
  if (!current) return null;
  const dates = current.dates;
  const size = current.item.sizes.find((z) => z.size === bulkSize)?.size ?? current.item.sizes[0]?.size;
  const chosen = itemId && current.item.id !== itemId ? [] : picked.filter((d) => dates.includes(d));
  const pickDates = (dates: string[]) => { setItemId(current.item.id); setPicked(dates); };
  const toggle = (d: string) => pickDates(chosen.includes(d) ? chosen.filter((x) => x !== d) : [...chosen, d]);
  const weekdays = dates.filter((d) => !dayParts(d).weekend);
  return (
    <details className="group mt-4 rounded-2xl border border-line bg-paper open:pb-4">
      <summary className="flex cursor-pointer list-none items-center gap-3 rounded-2xl bg-brand-soft p-4 text-brand-dark [&::-webkit-details-marker]:hidden">
        <CalendarDays aria-hidden className="hidden shrink-0 sm:block" />
        <span className="flex-1">
          <span className="block font-semibold">Preorder for the week</span>
          <span className="mt-1 block text-sm">Know your plans? Ordering for the whole week helps our family prepare fresh meals and deliver on time.</span>
        </span>
        <ChevronDown aria-hidden className="shrink-0 group-open:rotate-180" />
      </summary>
      <div className="px-4">
        <p className="mt-4 text-sm text-muted">Choose one dish across the next two weeks. For different meals, add dishes from each date’s menu below.</p>
        <div className="mt-4 flex flex-wrap items-end gap-3">
          <div className="min-w-0 basis-full sm:flex-1">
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
        <Portion item={current.item} size={size} />
        <div className="mt-4 grid grid-cols-3 gap-2 sm:grid-cols-6" role="group" aria-label="Days">
          {serviceDates.map((d) => {
            const day = byDate.get(d);
            const unavailable = !day ? "Pending" : !day.open ? (day.reason === "sold_out" ? "Sold out" : "Closed") : !dates.includes(d) ? "Not served" : "";
            const p = dayParts(d);
            const on = chosen.includes(d);
            return (
              <button key={d} type="button" disabled={!!unavailable} aria-pressed={on} onClick={() => toggle(d)}
                className={`min-h-11 rounded-lg border border-line px-1 py-2 text-sm font-semibold transition-colors disabled:bg-cream disabled:text-muted ${on ? "bg-ink text-white" : "bg-white hover:bg-line"}`}>
                {p.dow} {p.dom} {p.mon}
                {unavailable && <span className="block text-xs font-normal">{unavailable}</span>}
              </button>
            );
          })}
        </div>
        <div className="mt-4 flex flex-wrap items-center gap-2">
          <Button size="sm" variant="ghost" onClick={() => pickDates(dates)}>All days</Button>
          <Button size="sm" variant="ghost" onClick={() => pickDates(weekdays)}>Weekdays</Button>
          <Button size="sm" variant="ghost" onClick={() => setPicked([])}>Clear</Button>
          <Button className="ml-auto" disabled={!chosen.length} onClick={() => { addBulk(cartKey(current.item.id, size), qty, chosen); setPicked([]); }}>
            Add {chosen.length || ""} {chosen.length === 1 ? "day" : "days"} to cart
          </Button>
        </div>
      </div>
    </details>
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
  const { days, community, error } = useStorefrontMenu();
  const [query, setQuery] = useState("");
  const [category, setCategory] = useState("All dishes");
  const dates = useRef<HTMLDivElement>(null);
  const [selected, setSelected] = useState<string | null>(null);

  useEffect(() => {
    if (days) pruneCart(new Set(days.filter(d => d.open).map(d => d.date)));
  }, [days]);

  const byDate = useMemo(() => new Map((days ?? []).map((d) => [d.date, d])), [days]);
  const today = config?.today;
  const strip = useMemo(() => today
    ? Array.from({ length: 14 }, (_, index) => addDays(today, index))
    : [], [today]);
  const active = selected && byDate.has(selected) ? selected : (days?.find((d) => d.open) ?? days?.[0])?.date ?? null;
  const activeDay = active ? byDate.get(active) : undefined;

  const meals = Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0);
  const needsReview = days && Object.entries(cart).some(([date, lines]) => Object.keys(lines).some((key) => {
    const { item_id, size } = parseKey(key);
    return !availableItem(byDate.get(date), item_id, size);
  }));
  const itemsCents = Object.entries(cart).reduce((sum, [date, lines]) =>
    sum + Object.entries(lines).reduce((s, [key, q]) => {
      const { item_id, size } = parseKey(key);
      const it = byDate.get(date)?.items.find((i) => i.id === item_id);
      return s + q * (it ? priceFor(it, size) : 0);
    }, 0), 0);

  useEffect(() => {
    const current = dates.current?.querySelector<HTMLElement>('[aria-selected="true"]');
    const row = dates.current;
    if (!row || !current) return;
    const offset = current.getBoundingClientRect().left - row.getBoundingClientRect().left;
    if (offset < 0 || offset + current.offsetWidth > row.clientWidth) {
      row.scrollBy({ left: offset - (row.clientWidth - current.offsetWidth) / 2 });
    }
  }, [active, strip]);

  const term = query.trim().toLowerCase();
  const menuItems = activeDay?.items ?? [];
  const mixed = menuItems.some((i) => i.kind === "thali") && menuItems.some((i) => i.kind !== "thali");
  const matches = menuItems.filter((item) => {
    if (mixed && category !== "All dishes" && (category === "Thalis") !== (item.kind === "thali")) return false;
    return [item.name, dishDescription(item.description)].some((text) => text.toLowerCase().includes(term));
  });
  const thalis = matches.filter((i) => i.kind === "thali");
  const singles = matches.filter((i) => i.kind !== "thali");
  const grid = (list: Item[], d: MenuDay) => (
    <div className="grid gap-5 min-[540px]:grid-cols-2 lg:grid-cols-3 xl:grid-cols-4">
      {list.map((it) => <ItemCard key={d.date + it.id} item={it} date={d.date} cart={cart[d.date]} closed={!d.open} />)}
    </div>
  );

  return (
    <main className="mx-auto max-w-7xl px-4 pb-28 pt-5 sm:px-6 sm:pt-8">
      <section className="rounded-3xl border border-[#eedfbd] bg-butter px-5 py-5 text-brand-dark sm:px-8 sm:py-7">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <h1 className="font-display text-3xl tracking-tight sm:text-4xl">Home-cooked meals, delivered</h1>
          {config?.loyalty?.enabled && <Link href="/rewards" className="text-sm font-semibold text-chili hover:underline">Earn points on every order →</Link>}
        </div>
        <ul className="mt-3 flex flex-wrap gap-x-6 gap-y-2 text-sm">
          <li className="flex items-center gap-2"><CalendarDays size={17} />Plan up to 14 days ahead</li>
          {config?.delivery_bands?.[0]?.cents === 0 && <li className="flex items-center gap-2"><Truck size={17} />Free delivery within {config.delivery_bands[0].max_km} km</li>}
          {config && config.free_lead_minutes > 0 && <li className="flex items-center gap-2"><Clock3 size={17} />Free cancellation until {hoursLabel(config.free_lead_minutes)} before delivery</li>}
        </ul>
        {community && (
          <section aria-label="Our community" className="mt-4 flex flex-wrap gap-2 text-sm">
            <span className="inline-flex items-center gap-2 rounded-full bg-white/70 px-3 py-1.5">
              <Users size={16} aria-hidden />
              <span><strong className="tabular-nums">{community.customers.toLocaleString("en-AU")}</strong> {community.customers === 1 ? "customer" : "customers"}</span>
            </span>
            {community.orders != null && (
              <span className="inline-flex items-center gap-2 rounded-full bg-white/70 px-3 py-1.5">
                <ShoppingBag size={16} aria-hidden />
                <span><strong className="tabular-nums">{community.orders.toLocaleString("en-AU")}</strong> orders placed</span>
              </span>
            )}
          </section>
        )}
      </section>

      {config?.paused && <p role="status" className="mt-4 rounded-md border border-line bg-cream px-4 py-2.5 text-sm">{closedText.paused}</p>}
      {ready && !user && <p className="mt-4 text-sm text-muted">You can browse without an account. To order, you will sign in and share your delivery address.</p>}
      {error && <div className="mt-4"><ErrorNote message={error} /></div>}
      {!days && !error && <Loading label="Loading the menu" />}
      {days && (
        <>
          <BulkPanel strip={strip} byDate={byDate} />
          <div className="mt-6 mb-3 flex items-center justify-between">
            <h2 className="text-lg">Delivery date</h2>
            {strip.length > 3 && <div className="flex gap-2 md:hidden">
              {([-1, 1] as const).map((direction) => (
                <button key={direction} aria-label={direction < 0 ? "Earlier dates" : "Later dates"}
                  className="grid size-10 place-items-center rounded-full border border-line bg-white hover:bg-brand-soft"
                  onClick={() => dates.current?.scrollBy({ left: direction * dates.current.clientWidth * .85 })}>
                  {direction < 0 ? <ChevronLeft size={18} /> : <ChevronRight size={18} />}
                </button>
              ))}
            </div>}
          </div>
          <Tabs.Root value={active ?? ""} onValueChange={(date) => { setSelected(date); setQuery(""); setCategory("All dishes"); }}>
            <Tabs.List ref={dates} aria-label="Delivery dates for the next 14 days" className="no-scrollbar flex gap-2 overflow-x-auto p-1 md:grid md:grid-cols-7">
              {(today ? strip : days.map((day) => day.date)).map((date, index) => {
                const d = byDate.get(date);
                const closed = config?.schedule?.[new Date(date + "T00:00:00Z").getUTCDay()]?.open === false;
                const count = Object.values(cart[date] ?? {}).reduce((a, b) => a + b, 0);
                const { dow, dom, mon } = dayParts(date);
                return (
                  <Tabs.Trigger key={date} value={date} disabled={!d}
                    className="relative flex min-w-20 flex-1 flex-col items-center justify-center gap-0.5 rounded-xl border border-line bg-white px-1 py-2 text-xs font-medium text-muted enabled:hover:border-brand disabled:bg-cream disabled:border-dashed data-[state=active]:border-brand data-[state=active]:bg-brand data-[state=active]:text-white">
                    <span>{today && index === 0 ? "Today" : today && index === 1 ? "Tomorrow" : dow}</span>
                    <strong className="text-sm">{dom} {mon}</strong>
                    {!d && <span>{closed ? "Closed" : "Pending"}</span>}
                    {d && !d.open && <span>{d.reason === "sold_out" ? "Sold out" : "Closed"}</span>}
                    {count > 0 && <span className="absolute top-0 right-0 rounded-full bg-amber-200 px-1.5 text-xs text-ink">{count}</span>}
                  </Tabs.Trigger>
                );
              })}
            </Tabs.List>
            {days.length === 0 && <Card className="mt-5">The menu for the coming days is being planned. Please check back soon.</Card>}
            {activeDay && (
              <Tabs.Content value={activeDay.date} className="mt-6">
                <div className="mb-5 flex flex-wrap items-center justify-between gap-3">
                  <div>
                    <h2 className="text-2xl">{longDay(activeDay.date)}</h2>
                    <p className="mt-1 text-sm text-muted">
                      Delivery {windowLabel(activeDay.delivery_start, activeDay.delivery_end)}
                      {activeDay.open && config && <> · Order by {cutoffPhrase(activeDay.cutoff_at, config.timezone, config.today)}</>}
                      {activeDay.open && activeDay.left !== undefined && <> · <span className={activeDay.left <= 5 ? "font-medium text-chili" : ""}>{activeDay.left} meals left</span></>}
                    </p>
                  </div>
                  {activeDay.items.length > 0 && (
                    <div className="flex w-full items-center rounded-xl border border-line bg-white pl-3 shadow-xs focus-within:border-brand focus-within:ring-2 focus-within:ring-brand/20 sm:w-72">
                      <Search size={18} aria-hidden className="text-muted" />
                      <input type="search" aria-label="Search dishes" placeholder="Search dishes" value={query}
                        onChange={(e) => setQuery(e.target.value)}
                        className="min-h-11 min-w-0 flex-1 px-3 text-base focus-visible:outline-none! [&::-webkit-search-cancel-button]:hidden" />
                      {query && <button aria-label="Clear search" className="grid size-11 place-items-center" onClick={() => setQuery("")}><X size={17} /></button>}
                    </div>
                  )}
                </div>
                {mixed && <div role="group" aria-label="Dish type" className="mb-4 flex flex-wrap gap-2">
                  {["All dishes", "Thalis", "À la carte"].map((label) => (
                    <button key={label} aria-pressed={category === label} onClick={() => setCategory(label)}
                      className="min-h-11 rounded-full border border-line bg-paper px-3 text-sm font-medium hover:border-brand aria-pressed:border-brand aria-pressed:bg-brand aria-pressed:text-white">
                      {label}
                    </button>
                  ))}
                </div>}
                {term && !matches.length && <Card><p role="status">No dishes match your search.</p></Card>}
                {activeDay.open && !activeDay.items.length && <Card>No dishes scheduled yet. Choose another date.</Card>}
                {activeDay.note && <p className="mb-3 text-sm"><Chip>Note</Chip> {activeDay.note}</p>}
                {!activeDay.open && <p role="status" className="mb-4 rounded-md border border-line bg-cream px-4 py-2.5 text-sm">{closedText[activeDay.reason ?? "cutoff"]} <Link className="font-semibold underline" href={`/chat?date=${activeDay.date}`}>Ask the kitchen</Link> or pick another day.</p>}
                {thalis.length > 0 && <><h3 className="mb-2 text-sm font-semibold uppercase tracking-wide text-muted">Thalis</h3>{grid(thalis, activeDay)}</>}
                {singles.length > 0 && <><h3 className="mb-2 mt-6 text-sm font-semibold uppercase tracking-wide text-muted">À la carte</h3>{grid(singles, activeDay)}</>}
              </Tabs.Content>
            )}
          </Tabs.Root>

        </>
      )}

      <div className="mt-8 flex justify-center border-t border-line pt-6"><LogoMark size={144} /></div>

      {meals > 0 && (
        <div className="pointer-events-none fixed inset-x-0 bottom-4 z-40 px-6">
          <Link href="/checkout" className="pointer-events-auto mx-auto flex max-w-xl items-center justify-between rounded-2xl bg-brand-dark px-5 py-4 text-white shadow-lg hover:bg-black">
            <span className="rounded bg-white/15 px-2 py-0.5 text-sm font-semibold tabular-nums">{meals}</span>
            <span className="font-semibold">{needsReview ? "Review cart" : user ? "View cart" : "Sign in to order"}</span>
            {!needsReview && <span className="font-semibold tabular-nums">{money(itemsCents)}</span>}
          </Link>
        </div>
      )}
    </main>
  );
}
