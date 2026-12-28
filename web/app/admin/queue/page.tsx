"use client";
import { CancelDelivery } from "@/components/CancelDelivery";
import { ReceiptViewer } from "@/components/Payment";
import { useDecision } from "@/components/Decision";
import { Select } from "@/components/Select";
import { DayNavigator } from "@/components/DatePicker";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useState } from "react";
import { Collection, advanceOrder } from "@/components/Payment";
import { useOrderUpdates } from "@/lib/useOrderUpdates";
import { api } from "@/lib/api";
import { longDay, money, statusLabel } from "@/lib/format";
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
  const decide = useDecision();
  const [query, setQuery] = useState("");
  const [offset, setOffset] = useState(0);
  const [filter, setFilter] = useState("all");
  const [cancelDay, setCancelDay] = useState<KCard | null>(null);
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
      await advanceOrder(card, to, decide);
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
  const search = query.trim().toLowerCase().replace(/^#/, "");
  const group = (c: KCard) => c.status === "placed" ? 0 : c.status === "delivered" ? 2 : 1;
  const headings = ["Awaiting acceptance", "In progress", "Completed"];
  const visible = live.filter(c => {
    const match = [c.customer_name, c.order_id, c.dietary, c.area, ...(c.lines?.map(l => l.name) ?? [])].join(" ").toLowerCase().includes(search);
    if (!match) return false;
    if (filter === "mine") return cooking(c) && c.lines?.some(l => {
      const last = c.history?.find(e => e.line === l.id);
      return last?.action === "claim" && last.actor === user?.id;
    });
    return filter === "all" || (filter === "open" ? c.status !== "delivered" : c.status === filter);
  }).sort((a, b) => group(a) - group(b));
  const pageSize = 25;
  const start = Math.min(offset, Math.max(0, Math.ceil(visible.length / pageSize) - 1) * pageSize);
  const page = visible.slice(start, start + pageSize);
  const pending = (method: string) => live.filter(c => c.status !== "delivered" && c.payment_method === method).reduce((s, c) => s + c.collect_cents, 0);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">Kitchen</h1>
        {user?.is_admin && <Link className="rounded-xl border border-line bg-white px-4 py-3 text-sm font-semibold text-brand shadow-xs hover:bg-brand-soft" href="/admin/manual">Add order manually</Link>}
        <DayNavigator day={day} today={config.today} onChange={value => { setDate(value); setFilter("all"); setQuery(""); setOffset(0); hide(); }} />
      </div>
      <p className="-mt-3 text-muted">{longDay(day)} · {connected ? "Live updates" : "Auto-refresh every 15 seconds"}</p>
      <div className="grid gap-2 sm:grid-cols-[1fr_auto]">
        <input type="search" aria-label="Search orders" placeholder="Customer, order number, dish or kitchen note" className="min-h-11 min-w-0 flex-1 rounded-xl border border-line bg-white px-3 py-2" value={query} onChange={e => { setQuery(e.target.value); setOffset(0); hide(); }} />
        <Select label="Filter kitchen" className="sm:w-64" value={filter} onChange={value => { setFilter(value); setOffset(0); hide(); }} options={[
          { value: "all", label: "All orders" },
          { value: "open", label: "Open orders" },
          { value: "mine", label: "My cooking" },
          ...Object.entries(statusLabel).filter(([value]) => value !== "cancelled").map(([value, label]) => ({ value, label })),
        ]} />
      </div>
      <ErrorNote message={queue.error ?? actionError} />

      <div className="grid gap-4 md:grid-cols-[15rem_minmax(0,1fr)] xl:grid-cols-[18rem_minmax(0,1fr)]">
        <Card className="h-fit bg-brand-soft/50">
          <h2 className="text-lg font-semibold">Still to prepare</h2>
          {remaining.size ? (
            <ul className="mt-2 space-y-1">{[...remaining].map(([name, qty]) => <li key={name} className="flex justify-between"><span>{name}</span><strong className="tabular-nums">{qty}</strong></li>)}</ul>
          ) : <p className="mt-2 text-sm text-muted">Nothing to cook for this day.</p>}
          <p className="mt-4 border-t border-brand/20 pt-3 text-sm text-muted">{live.length} deliveries{user?.is_admin && <> · {money(pending("cod"))} cash · {money(pending("payid"))} PayID to verify</>}</p>
        </Card>

        <div className="space-y-3">
          {!queue.data && <Loading />}
          {queue.data && cards.length === 0 && <Card className="text-muted">No orders for this day.</Card>}
          {live.length > 0 && visible.length === 0 && <Card>No matching orders. Try another filter.</Card>}
          {visible.length > pageSize && (
            <nav aria-label="Kitchen orders" className="flex flex-wrap items-center justify-between gap-2 rounded-2xl border border-line bg-white p-2">
              <Button variant="ghost" aria-label="Previous orders" disabled={!start} onClick={() => { hide(); setOffset(start - pageSize); }}>Previous</Button>
              <span className="text-sm tabular-nums" aria-live="polite">{start + 1}–{start + page.length} of {visible.length.toLocaleString("en-AU")}</span>
              <Button variant="ghost" aria-label="Next orders" disabled={start + pageSize >= visible.length} onClick={() => { hide(); setOffset(start + pageSize); }}>Next</Button>
            </nav>
          )}
          {page.map((c, index) => {
            const access = user?.is_admin || (c.status === "preparing" && c.lines?.some(line => {
              const last = c.history?.find(e => e.line === line.id);
              return last?.action === "claim" && last.actor === user?.id;
            }));
            return (
            <div key={c.id}>
            {(index === 0 || group(page[index - 1]) !== group(c)) && <h2 className="mb-2 text-sm font-semibold text-brand">{headings[group(c)]}</h2>}
            <Card>
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <p className="text-xs font-semibold text-brand">#{c.order_id.slice(0, 8).toUpperCase()} · {new Date(c.deliver_at).toLocaleTimeString("en-AU", { timeZone: config.timezone, hour: "numeric", minute: "2-digit" })} · {c.area}</p>
                  <h3 className="text-lg font-semibold">{c.customer_name || "Customer"}</h3>
                  <p className="text-sm text-muted">{user?.is_admin && revealed[c.id] ? <a className="underline" href={`tel:${revealed[c.id].phone}`}>{revealed[c.id].phone}</a> : c.phone_masked} · {c.distance_km.toFixed(1)} km</p>
                </div>
                <Chip tone={statusTone(c.status)}>{statusLabel[c.status]}</Chip>
              </div>
              {c.dietary&&<p className="mt-2 whitespace-pre-wrap break-words rounded-md bg-amber-100 p-3 font-semibold text-amber-950">{c.dietary}</p>}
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
                {user?.is_admin && c.has_payid_proof && <ReceiptViewer card={c} />}
                {user?.is_admin && ["placed", "accepted", "preparing", "ready"].includes(c.status) &&
                  <Button disabled={busy} variant="ghost" size="sm" className="text-chili" onClick={() => { hide(); setCancelDay(c); }}>Cancel delivery</Button>}
                {next[c.status] && (c.status === "placed" || user?.is_admin && ["ready", "out_for_delivery"].includes(c.status)) && <Button disabled={busy} size="sm" onClick={() => advance(c, next[c.status])}>{verb[next[c.status]]}</Button>}
              </div>
            </Card>
            </div>
          ); })}
          {cancelDay && <CancelDelivery admin day={cancelDay} onClose={() => setCancelDay(null)} onDone={() => { setCancelDay(null); reloadQ(); }} />}
          {cancelled.length > 0 && (
            <details open className="rounded-lg border border-line px-4 py-3 text-sm text-muted">
              <summary className="cursor-pointer">{cancelled.length} cancelled</summary>
              <ul className="mt-2 space-y-1">{cancelled.map((c) => <li key={c.id} className="wrap-anywhere">#{c.order_id.slice(0, 8).toUpperCase()} · {c.customer_name || "Customer"}{c.cancel_fee_cents > 0 ? ` — fee ${money(c.cancel_fee_cents)}` : " — no fee"}{c.cancel_reason && <p>Cancelled by {c.cancelled_by === "admin" ? "the kitchen" : "the customer"} · {c.cancel_reason}</p>}{user?.is_admin && c.has_payid_proof && <ReceiptViewer card={c} />}</li>)}</ul>
            </details>
          )}
        </div>
      </div>
    </div>
  );
}
