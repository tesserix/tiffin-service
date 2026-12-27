"use client";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Collection, advanceOrder } from "@/components/Payment";
import { useOrderUpdates } from "@/lib/useOrderUpdates";
import { api } from "@/lib/api";
import { addDays, longDay, money, statusLabel } from "@/lib/format";
import { useContact } from "@/lib/useContact";
import { useLoad } from "@/lib/useLoad";
import type { Card as KCard } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, Chip, ErrorNote, Loading, statusTone } from "@/components/ui";

const next: Record<string, string> = { placed: "accepted", accepted: "preparing", preparing: "ready", ready: "out_for_delivery", out_for_delivery: "delivered" };
const verb: Record<string, string> = { accepted: "Accept", preparing: "Start cooking", ready: "Mark ready", out_for_delivery: "Out for delivery", delivered: "Delivered" };

export default function Queue() {
  return <Suspense><KitchenRoute /></Suspense>;
}

function KitchenRoute() {
  const date = useSearchParams().get("date");
  const initial = date && /^\d{4}-\d{2}-\d{2}$/.test(date) ? date : null;
  return <Kitchen key={initial} initial={initial} />;
}

function Kitchen({ initial }: { initial: string | null }) {
  const { config, user } = useSession();
  const [query, setQuery] = useState("");
  const [filter, setFilter] = useState("open");
  const [busy, setBusy] = useState(false);
  const [date, setDate] = useState<string | null>(null);
  const day = date ?? initial ?? config?.today ?? "";
  const [actionError, setActionError] = useState<string | null>(null);
  const queue = useLoad(() => api<{ date: string; cards: KCard[] }>(`/admin/queue?date=${day}`), day);
  const { revealed, open, hide } = useContact(queue.error ? "" : day + user?.id);
  const { reload: reloadQ } = queue;
  const connected = useOrderUpdates("staff", !!day, reloadQ);
  const work = async (card: KCard, line: string, action: string) => {
    hide();
    setBusy(true);
    setActionError(null);
    try {
      await api(`/admin/queue/${card.id}/work`, { body: { line, action } });
    } catch (e) {
      setActionError((e as Error).message);
    } finally {
      reloadQ();
      setBusy(false);
    }
  };
  if (!config) return <Loading />;

  const advance = async (card: KCard, to: string) => {
    hide();
    setBusy(true);
    setActionError(null);
    try {
      await advanceOrder(card, to);
      reloadQ();
    } catch (e) {
      setActionError((e as Error).message);
    } finally { setBusy(false); }
  };
  const reveal = async (id: string) => {
    setActionError(null);
    try {
      await open(id);
    } catch (e) {
      setActionError((e as Error).message);
    }
  };
  const cards = queue.data?.date === day ? queue.data.cards : [];
  const live = cards.filter((c) => c.status !== "cancelled");
  const cancelled = cards.filter((c) => c.status === "cancelled");
  const cooking = (c: KCard) => ["placed", "accepted", "preparing"].includes(c.status);
  const remaining = new Map<string, number>();
  for (const c of live.filter(cooking)) {
    for (const l of c.lines ?? []) {
      if (!c.history?.some(e => e.line === l.id && e.action === "finish"))
        remaining.set(l.name, (remaining.get(l.name) ?? 0) + l.qty);
    }
  }
  const visible = live.filter(c => {
    const match = [c.customer_name, c.order_id, c.dietary, c.area, ...(c.lines?.map(l => l.name) ?? [])].join(" ").toLowerCase().includes(query.trim().toLowerCase().replace(/^#/, ""));
    if (!match) return false;
    if (filter === "mine") return cooking(c) && c.lines?.some(l => {
      const last = c.history?.find(e => e.line === l.id);
      return last?.action === "claim" && last.actor === user?.id;
    });
    return filter === "all" || (filter === "open" ? c.status !== "delivered" : c.status === filter);
  });
  const pending = (method: string) => live.filter(c => c.status !== "delivered" && c.payment_method === method).reduce((s, c) => s + c.collect_cents, 0);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">Kitchen</h1>
        {user?.is_admin && <Link className="rounded-xl border border-line bg-white px-4 py-3 text-sm font-semibold text-brand shadow-xs hover:bg-brand-soft" href="/admin/manual">Add order manually</Link>}
        <div className="flex items-center gap-2">
          <Button size="sm" variant="ghost" aria-label="Previous day" onClick={() => setDate(addDays(day, -1))}>←</Button>
          <input type="date" value={day} onChange={(e) => e.target.value && setDate(e.target.value)} className="rounded-md border border-line bg-white px-3 py-1.5" aria-label="Day" />
          <Button size="sm" variant="ghost" aria-label="Next day" onClick={() => setDate(addDays(day, 1))}>→</Button>
          <Button size="sm" variant="soft" onClick={() => setDate(config.today)}>Today</Button>
        </div>
      </div>
      <p className="-mt-3 text-muted">{longDay(day)} · {connected ? "Live updates" : "Auto-refresh every 15 seconds"}</p>
      <div className="grid gap-2 sm:grid-cols-[1fr_auto]">
        <input type="search" aria-label="Search orders" placeholder="Customer, order number, dish or allergy" className="min-h-11 min-w-0 flex-1 rounded-xl border border-line bg-white px-3 py-2" value={query} onChange={e => setQuery(e.target.value)} />
        <select aria-label="Filter kitchen" className="min-h-11 rounded-xl border border-line bg-white px-3" value={filter} onChange={e => setFilter(e.target.value)}>
          <option value="open">Open orders</option><option value="mine">My cooking</option><option value="all">All active and delivered</option>
          {Object.keys(statusLabel).filter(k => k !== "cancelled").map(k => <option key={k} value={k}>{statusLabel[k]}</option>)}
        </select>
      </div>
      <ErrorNote message={queue.error ?? actionError} />

      <div className="grid gap-4 md:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[18rem_minmax(0,1fr)]">
        <Card className="h-fit bg-brand-soft/50">
          <h2 className="text-lg font-semibold">Still to prepare</h2>
          {remaining.size ? (
            <ul className="mt-2 space-y-1">{[...remaining].map(([name, qty]) => <li key={name} className="flex justify-between"><span>{name}</span><strong className="tabular-nums">{qty}</strong></li>)}</ul>
          ) : <p className="mt-2 text-sm text-muted">Nothing to cook for this day.</p>}
          <p className="mt-4 border-t border-brand/20 pt-3 text-sm text-muted">{live.length} deliveries{user?.is_admin && <> · {money(pending("cod"))} cash · {money(pending("payid"))} PayID to collect</>}</p>
        </Card>

        <div className="space-y-3">
          {!queue.data && <Loading />}
          {queue.data && live.length === 0 && <Card className="text-muted">No orders for this day.</Card>}
          {live.length > 0 && visible.length === 0 && <Card>No matching orders. Try another filter.</Card>}
          {visible.map((c) => {
            const access = user?.is_admin || (c.status === "preparing" && c.lines?.some(line => {
              const last = c.history?.find(e => e.line === line.id);
              return last?.action === "claim" && last.actor === user?.id;
            }));
            return (
            <Card key={c.id}>
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <p className="text-xs font-semibold text-brand">#{c.order_id.slice(0, 8).toUpperCase()} · {new Date(c.deliver_at).toLocaleTimeString("en-AU", { timeZone: config.timezone, hour: "numeric", minute: "2-digit" })} · {c.area}</p>
                  <h3 className="text-lg font-semibold">{c.customer_name || "Customer"}</h3>
                  <p className="text-sm text-muted">{user?.is_admin && revealed[c.id] ? <a className="underline" href={`tel:${revealed[c.id].phone}`}>{revealed[c.id].phone}</a> : c.phone_masked} · {c.distance_km.toFixed(1)} km</p>
                </div>
                <Chip tone={statusTone(c.status)}>{statusLabel[c.status]}</Chip>
              </div>
              {c.dietary&&<p className="mt-2 break-words rounded-md bg-amber-100 p-3 font-semibold text-amber-950">Allergies &amp; dietary requirements · {c.dietary}</p>}
              <ul className="my-3 divide-y divide-line border-y border-line">{c.lines?.map(l => {
                const last = c.history?.find(e => e.line === l.id);
                const assigned = last?.action === "claim";
                const canPick = ["accepted", "preparing"].includes(c.status);
                return <li key={l.id} className="flex flex-wrap items-center justify-between gap-2 py-3">
                  <span><strong>{l.qty}×</strong> {l.name}</span>
                  {last?.action === "finish" ? <Chip tone="good">Done · {last.chef || last.actor.slice(0, 8)}</Chip>
                    : assigned ? <div className="flex flex-wrap items-center gap-2">
                      <Chip tone="warn">{last.chef || last.actor.slice(0, 8)}</Chip>
                      {last.actor === user?.id && canPick && <>
                        <Button disabled={busy} size="sm" variant="ghost" onClick={() => work(c, l.id, "release")}>Release</Button>
                        <Button disabled={busy} size="sm" onClick={() => work(c, l.id, "finish")}>Finish</Button>
                      </>}
                    </div> : canPick && <Button disabled={busy} size="sm" variant="soft" onClick={() => work(c, l.id, "claim")}>Claim item</Button>}
                </li>;
              })}</ul>
              <details className="mb-3 text-sm text-muted">
                <summary className="cursor-pointer font-semibold">Order history · {c.history?.length ?? 0} actions</summary>
                <p className="break-all font-mono text-xs">{c.order_id}</p>
                {c.history?.map((e, i) => <p key={i} className="mt-1">
                  {new Date(e.at).toLocaleString("en-AU", { timeZone: config.timezone })} · {e.chef || "Staff"} ({e.actor.slice(0, 8)}) · {statusLabel[e.action] ?? e.action} {c.lines?.find(l => l.id === e.line)?.name}
                </p>)}
              </details>
              {access && revealed[c.id] ? (
                <div className="mt-2 text-sm">
                  <p className="font-semibold">{revealed[c.id].address}</p>
                  <button type="button" className="text-sm underline" onClick={hide}>Hide address</button>
                  {revealed[c.id].instructions && <p className="mt-1 rounded-lg bg-cream px-2.5 py-1.5 text-muted">Note: {revealed[c.id].instructions}</p>}
                </div>
              ) : (
                <p className="mt-2 flex flex-wrap items-center gap-2 text-sm"><span>{c.area}</span>{c.has_notes && <Chip>Has delivery notes</Chip>}
                  {access ? <button type="button" onClick={() => reveal(c.id)} className="font-semibold underline">{user?.is_admin ? "Show contact & address" : "Show delivery address"}</button> : cooking(c) && "Claim an item to see the address."}</p>
              )}
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
                <span className="text-sm">{user?.is_admin && <Collection card={c} />}</span>
                {next[c.status] && (c.status === "placed" || user?.is_admin && ["ready", "out_for_delivery"].includes(c.status)) && <Button disabled={busy} size="sm" onClick={() => advance(c, next[c.status])}>{verb[next[c.status]]}</Button>}
              </div>
            </Card>
          ); })}
          {cancelled.length > 0 && (
            <details className="rounded-lg border border-line px-4 py-3 text-sm text-muted">
              <summary className="cursor-pointer">{cancelled.length} cancelled</summary>
              <ul className="mt-2 space-y-1">{cancelled.map((c) => <li key={c.id}>{c.customer_name || "Customer"}{c.cancel_fee_cents > 0 ? ` — fee ${money(c.cancel_fee_cents)}` : " — no fee"}</li>)}</ul>
            </details>
          )}
        </div>
      </div>
    </div>
  );
}
