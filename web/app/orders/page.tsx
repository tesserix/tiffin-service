"use client";
import { PayIDDetails } from "@/components/Payment";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useCallback, useEffect, useRef, useState } from "react";
import { api, cognito, downloadFile } from "@/lib/api";
import { longDay, money, policyText, statusLabel } from "@/lib/format";
import type { MenuDay, Order, OrderDay } from "@/lib/types";
import { Select } from "@/components/Select";
import { Button, Card, Chip, ErrorNote, Loading, Modal, Stars, Stepper, inputCls, statusTone } from "@/components/ui";
import { useOrderUpdates } from "@/lib/useOrderUpdates";
import { useSession } from "@/components/session";

function EditDay({ day, menu, onDone, onClose }: { day: OrderDay; menu: MenuDay | undefined; onDone: () => void; onClose: () => void }) {
  const [qty, setQty] = useState<Record<string, number>>(() => Object.fromEntries(day.lines.map((l) => [l.item_id, l.qty])));
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const save = async () => {
    setBusy(true);
    try {
      const lines = Object.entries(qty).filter(([, q]) => q > 0).map(([item_id, q]) => ({ item_id, qty: q }));
      await api(`/order-days/${day.id}`, { method: "PUT", body: { lines } });
      onDone();
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };
  return (
    <Modal open onClose={onClose} title={`Change ${longDay(day.date)}`}>
      <ul className="divide-y divide-line">
        {(menu?.items ?? []).map((it) => (
          <li key={it.id} className="flex items-center justify-between py-2.5">
            <span>{it.name}<span className="block text-sm text-muted">{money(it.price_cents)}</span></span>
            <Stepper qty={qty[it.id] ?? 0} label={it.name} onChange={(n) => setQty({ ...qty, [it.id]: n })} />
          </li>
        ))}
      </ul>
      <div className="mt-3"><ErrorNote message={error} /></div>
      <div className="mt-4 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>Keep as is</Button>
        <Button disabled={busy || !Object.values(qty).some((q) => q > 0)} onClick={save}>Save changes</Button>
      </div>
    </Modal>
  );
}

function CancelDay({ day, onDone, onClose }: { day: OrderDay; onDone: () => void; onClose: () => void }) {
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const go = async () => {
    setBusy(true);
    try {
      await api(`/order-days/${day.id}/cancel`, { body: {} });
      onDone();
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };
  const fee = day.cancel_fee_now_cents;
  return (
    <Modal open onClose={onClose} title={`Cancel ${longDay(day.date)}?`}>
      <p className="text-[15px]">
        {fee === 0 ? "This is free to cancel." : <>Cancelling now costs <strong>{money(fee)}</strong> ({Math.round((fee / day.total_cents) * 100)}% of {money(day.total_cents)}), because the food is already being arranged.</>}
      </p>
      <div className="mt-3"><ErrorNote message={error} /></div>
      <div className="mt-4 flex justify-end gap-2">
        <Button variant="ghost" onClick={onClose}>Keep this day</Button>
        <Button variant="danger" disabled={busy} onClick={go}>{fee === 0 ? "Cancel day" : `Cancel and pay ${money(fee)}`}</Button>
      </div>
    </Modal>
  );
}

function ReviewDay({ day, initialItem, onDone, onClose }: { day: OrderDay; initialItem: string; onDone: () => void; onClose: () => void }) {
  const todo = day.lines.filter((l) => !l.reviewed);
  const [itemId, setItemId] = useState(initialItem);
  const [rating, setRating] = useState(0);
  const [chef, setChef] = useState(0);
  const [shared, setShared] = useState(false);
  const [posting, setPosting] = useState(false);
  const [comment, setComment] = useState("");
  const [error, setError] = useState<string | null>(null);
  const send = async () => {
    if (!rating || posting) return;
    setPosting(true);
    try {
      await api(`/order-days/${day.id}/review`, { body: { item_id: itemId, rating, chef_rating: chef, public: shared, comment } });
      onDone();
    } catch (e) {
      setPosting(false);
      setError((e as Error).message);
    }
  };
  return (
    <Modal open onClose={onClose} title="Review your meal">
      <Select label="Meal" value={itemId} onChange={setItemId} options={todo.map((l) => ({ value: l.item_id, label: l.name }))} />
      <div className="my-3 flex items-center justify-between"><strong>Food</strong><Stars value={rating} onChange={setRating} /></div>
      <div className="my-3 flex items-center justify-between"><span>Chef &amp; preparation (optional)</span><Stars value={chef} onChange={setChef} /></div>
      <textarea className={inputCls} rows={3} maxLength={1000} aria-label="Review" placeholder="How was the food and preparation? (optional)" value={comment} onChange={(e) => setComment(e.target.value)} />
      <div className="mt-3"><ErrorNote message={error} /></div>
      <label className="mt-3 flex gap-2 font-medium"><input type="checkbox" checked={shared} onChange={e => setShared(e.target.checked)} />Share on the public reviews page</label>
      <p className="mt-1 text-sm text-muted">{shared ? "Your name is replaced with a guest alias. Anyone can read this review. Leave out names, addresses, phone numbers and order references." : "Only the owners will see your feedback."}</p>
      <div className="mt-4 flex justify-end gap-2"><Button variant="ghost" onClick={onClose}>Not now</Button><Button disabled={!rating || posting} onClick={send}>{shared ? "Post publicly" : "Send privately"}</Button></div>
    </Modal>
  );
}

const stages = ["placed", "accepted", "preparing", "ready", "out_for_delivery", "delivered"];

function Tracking({ day, zone }: { day: OrderDay; zone: string }) {
  const step = stages.indexOf(day.status);
  if (step < 0) return null;
  const clock = (at: string) => new Date(at).toLocaleTimeString("en-AU", { timeZone: zone, hour: "numeric", minute: "2-digit" });
  return <div className="my-3 rounded-xl bg-cream p-3">
    <p className="text-sm font-medium">Delivery window · {clock(day.deliver_at)}{day.deliver_until && " – " + clock(day.deliver_until)} · {zone}</p>
    <ol className="mt-3 grid grid-cols-3 gap-2 sm:grid-cols-6" aria-label="Order progress">
      {stages.map((stage, i) => <li key={stage} aria-current={step === i ? "step" : undefined}
        className={`border-t-4 pt-1 text-xs ${i <= step ? "border-brand font-semibold text-brand-dark" : "border-line text-muted"}`}>
        {i < step && "✓ "}{statusLabel[stage]}
      </li>)}
    </ol>
  </div>;
}

function Orders() {
  const { user, config, ready } = useSession();
  const params = useSearchParams();
  const [orders, setOrders] = useState<Order[] | null>(null);
  const [menu, setMenu] = useState<MenuDay[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [dialog, setDialog] = useState<{ kind: "edit" | "cancel"; day: OrderDay } | { kind: "review"; day: OrderDay; itemId: string } | null>(null);

  const latest = useRef(0);
  const load = useCallback(async (refreshOnly = false) => {
    const request = ++latest.current;
    try {
      const [o, m] = await Promise.all([api<{ orders: Order[] }>("/orders"), refreshOnly ? null : api<{ days: MenuDay[] }>("/menu")]);
      if (request !== latest.current) return;
      setError(null);
      setOrders(o.orders);
      if (m) setMenu(m.days);
    } catch (e) {
      if (request !== latest.current) return;
      setError((e as Error).message);
    }
  }, []);
  useEffect(() => {
    // eslint-disable-next-line react-hooks/set-state-in-effect
    if (user) void load();
    return () => { latest.current++; };
  }, [user, load]);
  const live = useOrderUpdates("customer", !!user, () => { void load(!!orders); });

  if (!ready) return <Loading />;
  if (!user)
    return <main className="mx-auto max-w-md px-4 py-16 text-center"><h1 className="text-2xl font-semibold">Your orders</h1><p className="mt-2 text-muted">Sign in to see your orders.</p><Link href="/login"><Button className="mt-6">Sign in</Button></Link></main>;

  const placed = orders?.find(order => order.id === params.get("placed") && order.days.every(day => day.status === "placed"));
  const done = () => { setDialog(null); void load(); };
  return (
    <main className="mx-auto max-w-4xl px-4 py-6 sm:px-6">
      <h1 className="font-display text-3xl">My orders</h1>
      <p className="text-sm text-muted">{live ? "Live updates" : "Auto-refresh every 15 seconds"} · Each delivery is tracked separately</p>
      {placed && (
        <section role="status" className="mt-4 space-y-2 rounded-2xl border border-line bg-brand-soft p-5 text-brand">
          <div className="flex flex-wrap items-center justify-between gap-2">
            <h2 className="text-lg font-semibold">Order received</h2>
            <strong className="tabular-nums">{money(placed.days.reduce((sum, day) => sum + day.total_cents, placed.owed_applied_cents))}</strong>
          </div>
          <p className="text-sm">Thank you. The kitchen will confirm each delivery separately.</p>
          {cognito && <p className="break-words text-sm">We’ll email your order summary and delivery updates to <strong>{user.email}</strong>.</p>}
          {placed.owed_applied_cents > 0 && <p className="text-sm">Includes {money(placed.owed_applied_cents)} in previous cancellation fees.</p>}
        </section>
      )}
      {user.owed_cents > 0 && <p className="mt-4 rounded-md border border-[#ffd2c9] bg-brand-soft px-4 py-3 text-brand-dark">You have {money(user.owed_cents)} in earlier cancellation fees. It is added to your next order.</p>}
      <div className="mt-4"><ErrorNote message={error} /></div>
      {!orders && !error && <Loading />}
      {orders?.length === 0 && <Card className="mt-6">No orders yet. <Link className="text-brand-dark underline" href="/">Browse the menu</Link>.</Card>}
      <div className="mt-6 space-y-5">
        {orders?.map((o) => (
          <section key={o.id} aria-label={`Order placed ${new Date(o.created_at).toLocaleDateString("en-AU")}`}>
            <div className="mb-2 flex flex-wrap items-center justify-between gap-2">
            <p className="text-sm text-muted">Order #{o.id.slice(0, 8).toUpperCase()} · Placed {new Date(o.created_at).toLocaleDateString("en-AU", { day: "numeric", month: "short", year: "numeric" })} · {o.payment_method === "payid" ? "PayID on delivery" : o.payment_method === "cod" ? "Cash on delivery" : "Card"}</p>
            {o.days.some(d => d.status === "delivered") && o.days.every(d => ["delivered", "cancelled"].includes(d.status)) && (
              <Button variant="soft" size="sm" onClick={() => downloadFile(`/orders/${o.id}/invoice`, `invoice-${o.id}.pdf`).catch(e => setError(e.message))}>
                Download invoice (PDF)
              </Button>
            )}
            </div>
            <details className="mb-2 text-xs text-muted"><summary className="cursor-pointer">Full order reference</summary><code className="break-all">{o.id}</code></details>
            <div className="space-y-3">
              {o.dietary&&<p className="mb-2 whitespace-pre-wrap break-words text-sm">Allergies &amp; kitchen notes · {o.dietary}</p>}
              {o.days.map((d) => (
                <Card key={d.id} className={d.status === "cancelled" ? "opacity-70" : ""}>
                  <div className="flex flex-wrap items-center justify-between gap-2">
                    <h2 className="text-lg font-semibold">{longDay(d.date)}</h2>
                    <span role="status"><Chip tone={statusTone(d.status)}>{statusLabel[d.status] ?? d.status}</Chip></span>
                  </div>
                  {d.address && <p className="mt-2 break-words text-sm"><strong>Delivery address</strong> · {d.address}</p>}
                  <Tracking day={d} zone={config?.timezone ?? "Australia/Melbourne"} />
                  <ul className="mt-2 text-[15px]">
                    {d.lines.map((l) => (
                      <li key={l.item_id} className="flex justify-between gap-2 py-0.5">
                        <div>
                          {l.qty} × {l.name}
                          {d.status === "delivered" && !l.reviewed && (
                            <button type="button" className="block py-2 font-medium text-brand underline"
                              aria-label={`Review ${l.name}`} onClick={() => setDialog({ kind: "review", day: d, itemId: l.item_id })}>
                              Review food &amp; chef
                            </button>
                          )}
                        </div>
                        <span className="text-muted">{money(l.qty * l.unit_price_cents)}</span>
                      </li>
                    ))}
                    {d.rewards.map((r) => <li key={r.reward_id} className="flex justify-between py-0.5"><span>{r.qty} × {r.name}</span><span className="text-muted">{(r.points_cost * r.qty).toLocaleString("en-AU")} pts</span></li>)}
                    <li className="flex justify-between py-0.5 text-muted"><span>Delivery</span><span>{money(d.delivery_fee_cents)}</span></li>
                  </ul>
                  <div className="mt-2 flex flex-wrap items-center justify-between gap-2 border-t border-line pt-2">
                    <span className="font-semibold">{money(d.total_cents)}{d.cancel_fee_cents > 0 && <span className="ml-2 text-sm font-normal text-chili">cancellation fee {money(d.cancel_fee_cents)}</span>}</span>
                    <span className="flex gap-2">
                      {d.can_modify && <Button size="sm" variant="ghost" onClick={() => setDialog({ kind: "edit", day: d })}>Change</Button>}
                      {d.can_cancel && <Button size="sm" variant="ghost" onClick={() => setDialog({ kind: "cancel", day: d })}>Cancel</Button>}
                    </span>
                  </div>
                  <PayIDDetails order={o} day={d} />
                  {d.can_cancel && !d.can_modify && d.status !== "cancelled" && <p className="mt-2 text-xs text-muted">Changes are locked inside {config ? Math.round(config.free_lead_minutes / 60) : 24} hours. You can still cancel{d.cancel_fee_now_cents > 0 ? ` for ${money(d.cancel_fee_now_cents)}` : ""}.</p>}
                </Card>
              ))}
            </div>
          </section>
        ))}
      </div>
      {config && <p className="mt-8 text-xs leading-relaxed text-muted">{policyText(config)}</p>}
      {dialog?.kind === "edit" && <EditDay day={dialog.day} menu={menu.find((m) => m.date === dialog.day.date)} onDone={done} onClose={() => setDialog(null)} />}
      {dialog?.kind === "cancel" && <CancelDay day={dialog.day} onDone={done} onClose={() => setDialog(null)} />}
      {dialog?.kind === "review" && <ReviewDay day={dialog.day} initialItem={dialog.itemId} onDone={done} onClose={() => setDialog(null)} />}
    </main>
  );
}

export default function OrdersPage() {
  return <Suspense fallback={<Loading />}><Orders /></Suspense>;
}
