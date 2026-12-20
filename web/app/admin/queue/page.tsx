"use client";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { Collection, advanceOrder } from "@/components/Payment";
import { api } from "@/lib/api";
import { addDays, longDay, money, statusLabel } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Card as KCard, DayContact } from "@/lib/types";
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
  const { config } = useSession();
  const [date, setDate] = useState<string | null>(null);
  const day = date ?? initial ?? config?.today ?? "";
  const [actionError, setActionError] = useState<string | null>(null);
  const [revealed, setRevealed] = useState<Record<string, DayContact>>({});
  const queue = useLoad(() => api<{ cards: KCard[] }>(`/admin/queue?date=${day}`), day);
  const prep = useLoad(() => api<{ items: { name: string; qty: number }[] }>(`/admin/prep?date=${day}`), day);
  const { reload: reloadQ } = queue;
  const { reload: reloadP } = prep;
  useEffect(() => {
    if (!day) return;
    const t = setInterval(() => { reloadQ(); reloadP(); }, 15000);
    return () => clearInterval(t);
  }, [day, reloadQ, reloadP]);
  if (!config) return <Loading />;

  const advance = async (card: KCard, to: string) => {
    setActionError(null);
    try {
      await advanceOrder(card, to);
      reloadQ();
    } catch (e) {
      setActionError((e as Error).message);
    }
  };
  const reveal = async (id: string) => {
    setActionError(null);
    try {
      const c = await api<DayContact>(`/admin/queue/${id}/contact`, { body: {} });
      setRevealed((r) => ({ ...r, [id]: c }));
    } catch (e) {
      setActionError((e as Error).message);
    }
  };
  const live = (queue.data?.cards ?? []).filter((c) => c.status !== "cancelled");
  const cancelled = (queue.data?.cards ?? []).filter((c) => c.status === "cancelled");
  const pending = (method: string) => live.filter(c => c.status !== "delivered" && c.payment_method === method).reduce((s, c) => s + c.collect_cents, 0);

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">Kitchen</h1>
        <Link className="font-semibold underline" href="/admin/manual">Add order manually</Link>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="ghost" aria-label="Previous day" onClick={() => setDate(addDays(day, -1))}>←</Button>
          <input type="date" value={day} onChange={(e) => e.target.value && setDate(e.target.value)} className="rounded-md border border-line bg-white px-3 py-1.5" aria-label="Day" />
          <Button size="sm" variant="ghost" aria-label="Next day" onClick={() => setDate(addDays(day, 1))}>→</Button>
          <Button size="sm" variant="soft" onClick={() => setDate(config.today)}>Today</Button>
        </div>
      </div>
      <p className="-mt-3 text-muted">{longDay(day)}</p>
      <ErrorNote message={queue.error ?? actionError} />

      <div className="grid gap-4 md:grid-cols-[18rem_1fr]">
        <Card className="h-fit bg-brand-soft/50">
          <h2 className="text-lg font-semibold">To cook</h2>
          {prep.data?.items.length ? (
            <ul className="mt-2 space-y-1">{prep.data.items.map((p) => <li key={p.name} className="flex justify-between"><span>{p.name}</span><strong className="tabular-nums">{p.qty}</strong></li>)}</ul>
          ) : <p className="mt-2 text-sm text-muted">Nothing to cook for this day.</p>}
          <p className="mt-4 border-t border-brand/20 pt-3 text-sm text-muted">{live.length} deliveries · {money(pending("cod"))} cash · {money(pending("payid"))} PayID to collect</p>
        </Card>

        <div className="space-y-3">
          {!queue.data && <Loading />}
          {queue.data && live.length === 0 && <Card className="text-muted">No orders for this day.</Card>}
          {live.map((c) => (
            <Card key={c.id}>
              <div className="flex flex-wrap items-start justify-between gap-2">
                <div>
                  <h3 className="text-lg font-semibold">{c.customer_name || "Customer"}</h3>
                  <p className="text-sm text-muted">{revealed[c.id] ? <a className="underline" href={`tel:${revealed[c.id].phone}`}>{revealed[c.id].phone}</a> : c.phone_masked} · {c.distance_km.toFixed(1)} km</p>
                </div>
                <Chip tone={statusTone(c.status)}>{statusLabel[c.status]}</Chip>
              </div>
              {c.dietary&&<p className="mt-2 break-words rounded-md bg-amber-100 p-3 font-semibold text-amber-950">Allergies &amp; dietary requirements · {c.dietary}</p>}
              <ul className="mt-2 text-[15px]">{c.lines?.map((l) => <li key={l.name}><strong className="tabular-nums">{l.qty}×</strong> {l.name}</li>)}</ul>
              {revealed[c.id] ? (
                <div className="mt-2 text-sm">
                  <p>{revealed[c.id].address}</p>
                  {revealed[c.id].instructions && <p className="mt-1 rounded-lg bg-cream px-2.5 py-1.5 text-muted">Note: {revealed[c.id].instructions}</p>}
                </div>
              ) : (
                <p className="mt-2 flex flex-wrap items-center gap-2 text-sm"><span>{c.area}</span>{c.has_notes && <Chip>Has delivery notes</Chip>}
                  <button type="button" onClick={() => reveal(c.id)} className="font-semibold underline">Show contact &amp; address</button></p>
              )}
              <div className="mt-3 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-3">
                <span className="text-sm"><Collection card={c} /></span>
                {next[c.status] && <Button size="sm" onClick={() => advance(c, next[c.status])}>{verb[next[c.status]]}</Button>}
              </div>
            </Card>
          ))}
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
