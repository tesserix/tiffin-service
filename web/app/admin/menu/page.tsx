"use client";
import Link from "next/link";
import { ChevronLeft, ChevronRight } from "lucide-react";
import { CatalogueSetup } from "./CatalogueSetup";
import { useState } from "react";
import { api } from "@/lib/api";
import { addDays, dayParts, dayLabel, longDay } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Item, MenuDay } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, Chip, ErrorNote, Loading, Modal, inputCls } from "@/components/ui";

export default function MenuPlanner() {
  const { config } = useSession();
  const menu = useLoad(() => api<{ days: MenuDay[] }>("/admin/menu"), "menu");
  const items = useLoad(() => api<{ items: Item[] }>("/admin/items"), "items");
  const [week, setWeek] = useState(0);
  const [search, setSearch] = useState("");
  const [review, setReview] = useState(false);
  const [days, setDays] = useState<string[]>([]);
  const [chosen, setChosen] = useState<Set<string>>(new Set());
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState<string | null>(null);
  const [removing, setRemoving] = useState<string[]>([]);
  const [busy, setBusy] = useState(false);
  if (!config || !menu.data || !items.data) {
    const failure = menu.error ?? items.error;
    return failure ? <><ErrorNote message={failure} /><Button onClick={() => { menu.reload(); items.reload(); }}>Retry</Button></> : <Loading />;
  }

  const today = config.today;
  const all = Array.from({ length: 30 }, (_, i) => addDays(today, i));
  const byDate = new Map(menu.data.days.map((d) => [d.date, d]));
  const dates = all.slice(week * 7, week * 7 + 7);
  const available = items.data.items.filter((i) => i.active || chosen.has(i.id) ||
    days.some((d) => byDate.get(d)?.items.some((dish) => dish.id === i.id)));
  const matches = available.filter((i) => i.name.toLowerCase().includes(search.trim().toLowerCase()));
  const loadFrom = (date: string) => {
    setChosen(new Set(byDate.get(date)?.items.map((i) => i.id) ?? []));
    setSearch("");
  };
  const reset = () => {
    setDays([]);
    setChosen(new Set());
    setSearch("");
  };
  const toggleDay = (date: string) => {
    setSaved(null);
    if (days.includes(date)) {
      if (days.length === 1) reset();
      else setDays(days.filter((d) => d !== date));
    } else {
      if (!days.length && !chosen.size) loadFrom(date);
      setDays([...days, date].sort());
    }
  };
  const toggleItem = (id: string) => {
    const next = new Set(chosen);
    if (next.has(id)) next.delete(id);
    else next.add(id);
    setChosen(next);
  };
  const published = days.filter((d) => byDate.has(d));
  const needsReview = days.length > 1 && published.length > 0;
  const apply = async (remove: boolean) => {
    if (busy) return;
    const targets = remove ? removing : days;
    const completed: string[] = [];
    setBusy(true);
    setError(null);
    setSaved(null);
    try {
      for (const d of targets) {
        await api(`/admin/menu/${d}`, { method: "PUT", body: { item_ids: remove ? [] : [...chosen] } });
        completed.push(d);
      }
      setSaved(`${remove ? "Removed" : "Updated"} ${targets.length} ${targets.length === 1 ? "day" : "days"}.`);
      if (!remove || days.every((date) => targets.includes(date))) {
        setChosen(new Set());
        setSearch("");
      }
    } catch (e) {
      setError(`${completed.length} of ${targets.length} saved. Check ${longDay(targets[completed.length])}. ${(e as Error).message}`);
    } finally {
      setDays(days.filter((d) => !completed.includes(d)));
      setReview(false);
      setRemoving([]);
      setBusy(false);
      menu.reload();
    }
  };

  return (
    <div className="space-y-5">
      <div>
        <h1 className="text-2xl font-semibold">Menu planner</h1>
        <p className="mt-1 text-muted">Select a date to edit its menu. Select more dates to serve the same dishes. Customers see the next 14 days.</p>
      </div>
      <ErrorNote message={error ?? menu.error ?? items.error} />
      {saved && <p role="status" className="rounded-md border border-[#bfe9d2] bg-leaf-soft px-4 py-2.5 text-leaf">{saved}</p>}
      <Modal open={review} onClose={() => !busy && setReview(false)} title="Use the same menu on these dates?">
        <p>This replaces the dishes on {published.length} scheduled {published.length === 1 ? "date" : "dates"}. Existing orders stay unchanged.</p>
        <ul className="my-4 space-y-1">{days.map((d) => <li key={d}>{longDay(d)} · {byDate.has(d) ? "Replace" : "New"}</li>)}</ul>
        <h3 className="font-semibold">New menu</h3>
        <p className="mt-1 text-sm text-muted">{available.filter((i) => chosen.has(i.id)).map((i) => i.name + (i.active ? "" : " (hidden)")).join(", ")}</p>
        <div className="mt-4 flex flex-wrap justify-end gap-2">
          <Button variant="ghost" disabled={busy} onClick={() => setReview(false)}>Back</Button>
          <Button disabled={busy} onClick={() => apply(false)}>{busy ? "Saving…" : "Confirm menu"}</Button>
        </div>
      </Modal>
      <Modal open={!!removing.length} onClose={() => !busy && setRemoving([])} title="Remove from sale?">
        <p>Customers can no longer order for these dates. Existing orders still need to be fulfilled.</p>
        <ul className="my-4 font-medium">{removing.map((d) => <li key={d}>{longDay(d)}</li>)}</ul>
        <div className="flex justify-end gap-2">
          <Button variant="ghost" disabled={busy} onClick={() => setRemoving([])}>Cancel</Button>
          <Button variant="danger" disabled={busy} onClick={() => apply(true)}>{busy ? "Removing…" : removing.length === 1 ? "Remove day" : "Remove days"}</Button>
        </div>
      </Modal>
      <fieldset disabled={busy} className="grid min-w-0 gap-4 xl:grid-cols-[1fr_22rem]">
        <Card className="h-fit overflow-hidden p-0">
          <div className="flex items-center justify-between gap-1 border-b border-line p-3">
            <Button size="sm" variant="ghost" aria-label="Previous week" disabled={!week} onClick={() => setWeek(week - 1)}><ChevronLeft size={16} /></Button>
            <h2 aria-live="polite" className="text-center text-sm font-semibold">{dayLabel(dates[0])} – {dayLabel(dates[dates.length - 1])}</h2>
            <Button size="sm" variant="ghost" aria-label="Next week" disabled={(week + 1) * 7 >= all.length} onClick={() => setWeek(week + 1)}><ChevronRight size={16} /></Button>
          </div>
          <ul className="max-h-[52dvh] divide-y divide-line overflow-y-auto xl:max-h-none">
            {dates.map((d) => {
              const p = dayParts(d);
              const m = byDate.get(d);
              const selected = days.includes(d);
              const active = m?.items.filter((i) => i.active) ?? [];
              return (
                <li key={d} className={selected ? "bg-leaf-soft" : "hover:bg-cream/50"}>
                  <label className="flex cursor-pointer items-start gap-3 p-4">
                    <input type="checkbox" className="mt-1 size-4 shrink-0 accent-[#1f4d3a]" checked={selected} onChange={() => toggleDay(d)} aria-label={`Select ${longDay(d)}`} />
                    <span className="min-w-0 flex-1">
                      <span className="flex flex-wrap items-center justify-between gap-2">
                        <span className="font-semibold">{p.dow} {p.dom} {p.mon}{d === today && " · Today"}</span>
                        {m ? <Chip tone={active.length ? "good" : "warn"}>{!active.length ? "All hidden" : d < addDays(today, 14) ? "Published" : "Scheduled"}</Chip> :
                          <span className="text-sm text-muted">No menu</span>}
                      </span>
                      {m && <span className="mt-1 block text-sm text-muted wrap-anywhere">{m.items.map((i) => i.name + (i.active ? "" : " (hidden)")).join(", ")}</span>}
                    </span>
                  </label>
                  {m && <div className="flex flex-wrap gap-2 px-4 pb-3 sm:pl-11">
                    {!!days.length && <Button variant="ghost" size="sm" onClick={() => loadFrom(d)}>Copy dishes</Button>}
                    <Button variant="ghost" className="text-chili" size="sm" onClick={() => setRemoving([d])}>Remove day</Button>
                  </div>}
                </li>
              );
            })}
          </ul>
        </Card>
        <Card className="h-fit space-y-3 xl:sticky xl:top-20">
          <div className="flex items-center justify-between gap-2">
            <h2 className="font-semibold">{days.length === 1 ? longDay(days[0]) : days.length ? `${days.length} dates selected` : "Choose dishes"}</h2>
            <Button size="sm" variant="ghost" onClick={reset}>Reset</Button>
          </div>
          {days.length > 1 && <p className="text-sm text-muted">{days.map(dayLabel).join(", ")}</p>}
          <input type="search" className={inputCls} aria-label="Find dishes" placeholder="Find dishes" value={search} onChange={(e) => setSearch(e.target.value)} />
          <ul className="max-h-[40dvh] overflow-y-auto">
            {!matches.length && <li className="py-3 text-sm text-muted">{search ? "No matching dishes." : <Link href="/admin/items" className="underline">Add or enable an item</Link>}</li>}
            {matches.map((i) => (
              <li key={i.id}>
                <label className="flex min-h-11 cursor-pointer items-center gap-2.5 rounded-lg px-2 py-2 hover:bg-cream">
                  <input type="checkbox" className="size-4 shrink-0 accent-[#1f4d3a]" checked={chosen.has(i.id)} onChange={() => toggleItem(i.id)} />
                  <span className="min-w-0 flex-1 wrap-anywhere">{i.name}</span>
                  {!i.active ? <Chip tone="warn">Hidden</Chip> : i.kind === "thali" && <Chip>Thali</Chip>}
                </label>
              </li>
            ))}
          </ul>
          <p className="text-sm text-muted" role="status">
            {chosen.size} selected · {!days.length ? "Choose a date to save" : !chosen.size ? "Choose at least one dish" : `${days.length} selling ${days.length === 1 ? "day" : "days"}`}
          </p>
          <Button className="w-full" disabled={!days.length || !chosen.size} onClick={() => needsReview ? setReview(true) : apply(false)}>
            {busy ? "Saving…" : needsReview ? "Review changes" : published.length ? "Save changes" : "Publish menu"}
          </Button>
          {!!published.length && <Button variant="ghost" className="w-full text-chili" onClick={() => setRemoving(published)}>Remove selected dates ({published.length})</Button>}
        </Card>
      </fieldset>
      <CatalogueSetup items={items.data.items} reload={items.reload} />
    </div>
  );
}
