"use client";
import { distanceLabel, useDeliveryDetails } from "@/components/DeliveryDetails";
import { usePayment } from "@/components/Payment";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { availableItem, portionFor } from "@/lib/dishes";
import { notesRemaining } from "@/lib/kitchen";
import { api, placeOrder } from "@/lib/api";
import { cartKey, cartLines, clearCart, setQty, setRewardQty, useCart, useRewardCart } from "@/lib/cart";
import { longDay, money, policyText, pointsLabel, priceFor, sizeName } from "@/lib/format";
import { useStorefrontMenu } from "@/lib/useStorefrontMenu";
import type { Quote, Reward } from "@/lib/types";
import { Button, Card, ErrorNote, Field, Loading, Stepper, inputCls } from "@/components/ui";
import { useSession } from "@/components/session";

export default function Checkout() {
  const { user, address, config, ready } = useSession();
  const { details, profileReady } = useDeliveryDetails();
  const cart = useCart();
  const rewardCart = useRewardCart();
  const [rewards, setRewards] = useState<Reward[]>([]);
  const router = useRouter();
  const { days, error: menuError } = useStorefrontMenu();
  const [priced, setPriced] = useState<{ key: string; quote: Quote } | null>(null);
  const [error, setError] = useState<string | null>(null);
  const byDate = new Map(days?.map((d) => [d.date, d] as const));
  const unavailable = lines.some(({ date, lines: meals }) =>
    meals.some((l) => !availableItem(byDate.get(date), l.item_id, l.size)));
  const [dietary, setDietary] = useState("");
  const [spice, setSpice] = useState("");
  const [requests, setRequests] = useState("");
  const remaining = notesRemaining(dietary.trim(), spice, requests.trim());
  const [busy, setBusy] = useState(false);
  useEffect(() => { api<{ rewards: Reward[] }>("/rewards").then((r) => setRewards(r.rewards)).catch(() => undefined); }, []);
  const lines = useMemo(() => cartLines(cart, rewardCart), [cart, rewardCart]);
  const { method, picker } = usePayment();
  const body = useMemo(() => ({ payment_method: method, days: lines }), [lines, method]);
  const menuPrices = lines.map(({ date, lines: meals }) => meals.map((l) => {
    const item = availableItem(byDate.get(date), l.item_id, l.size);
    return item && priceFor(item, l.size);
  }));
  const quoteKey = JSON.stringify([body, address, menuPrices]);
  const quote = !unavailable && priced?.key === quoteKey ? priced.quote : null;
  useEffect(() => {
    if (!profileReady || unavailable || lines.length === 0) return;
    const controller = new AbortController();
    api<Quote>("/orders/quote", { body, signal: controller.signal })
      .then((q) => { if (controller.signal.aborted) return; setPriced({ key: quoteKey, quote: q }); setError(null); })
      .catch((e: Error) => { if (!controller.signal.aborted) { setPriced(null); setError(e.message); } });
    return () => controller.abort();
  }, [body, profileReady, unavailable, lines.length, quoteKey]);

  const place = async () => {
    setBusy(true);
    setError(null);
    try {
      if (!user || !profileReady || !quote || remaining < 0) { setBusy(false); return; }
      const id = await placeOrder("/orders", user.id, { ...body, dietary: dietary.trim(), spice_level: spice, kitchen_notes: requests.trim(), expected_delivery_cents: quote.days[0].delivery_fee_cents });
      clearCart();
      router.push("/orders?placed=" + encodeURIComponent(id));
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };

  if (!days && menuError) return <ErrorNote message={menuError} />;
  if (!ready || !days) return <Loading />;
  if (lines.length === 0)
    return (
      <main className="mx-auto max-w-2xl px-4 py-16 text-center">
        <h1 className="text-2xl font-semibold">Your cart is empty</h1>
        <p className="mt-2 text-muted">Choose a delivery day and add your favourite dishes.</p>
        <Link href="/" className="mt-6 inline-flex rounded-xl bg-brand px-4 py-3 font-semibold text-white">Browse the menu</Link>
      </main>
    );



  return (
    <main className="mx-auto grid max-w-7xl gap-8 px-4 py-6 sm:px-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="space-y-5">
        <div className="flex flex-wrap items-center justify-between gap-2">
          <h1 className="font-display text-3xl">Checkout</h1>
          <Link href="/" className="py-2 text-sm font-semibold text-brand underline underline-offset-4">Back to menu</Link>
        </div>
        {unavailable && <p role="alert" className="rounded-xl bg-butter p-4">The menu has changed. Remove unavailable options to continue.</p>}
        {lines.map(({ date, lines: ls }) => (
          <Card key={date}>
            <h2 className="mb-2 text-lg font-semibold">{longDay(date)}</h2>
            <ul className="divide-y divide-line">
              {ls.map((l) => {
                const it = availableItem(byDate.get(date), l.item_id, l.size);
                const key = cartKey(l.item_id, l.size);
                const item = byDate.get(date)?.items.find((i) => i.id === l.item_id);
                const label = (item?.name ?? "Unavailable item") + (l.size ? ` (${sizeName(l.size)})` : "");
                return (
                  <li key={key} className="flex flex-wrap items-center justify-between gap-3 py-3">
                    <div className="min-w-0 flex-1 basis-36">
                      <p className="font-medium">{label}</p>
                      {it && portionFor(it, l.size) && <p className="text-sm text-brand">{portionFor(it, l.size)} per serving</p>}
                      {it ? <p className="text-sm text-muted">{l.qty} × {money(priceFor(it, l.size))} · {money(l.qty * priceFor(it, l.size))}</p> :
                        <p className="text-sm text-chili">This option is no longer available.</p>}
                    </div>
                    {it ? <Stepper qty={l.qty} label={label} onChange={(n) => setQty(date, key, n)} /> :
                      <Button variant="ghost" aria-label="Remove unavailable item" onClick={() => setQty(date, key, 0)}>Remove ({l.qty})</Button>}
                  </li>
                );
              })}
            </ul>
            {config?.loyalty.enabled && user && rewards.length > 0 && (
              <div className="mt-3 border-t border-line pt-3">
                <p className="mb-1 text-sm font-medium">Use points for an extra</p>
                <ul className="divide-y divide-line">
                  {rewards.map((r) => (
                    <li key={r.id} className="flex items-center justify-between gap-3 py-2">
                      <span className="text-sm">{r.name}<span className="ml-2 text-muted">{pointsLabel(r.points_cost)}</span></span>
                      <Stepper qty={rewardCart[date]?.[r.id] ?? 0} label={r.name} onChange={(n) => setRewardQty(date, r.id, n)} />
                    </li>
                  ))}
                </ul>
              </div>
            )}
          </Card>
        ))}
      </div>

      <aside className="space-y-4">
        {!user ? (
          <Card><h2 className="text-lg font-semibold">Sign in to place your order</h2><p className="mb-4 mt-1 text-sm text-muted">Browsing is open to everyone, but ordering needs an account with your phone and delivery address, so we can deliver and keep you updated.</p><Link href="/login?next=/checkout"><Button className="w-full">Sign in to continue</Button></Link></Card>
        ) : (
          <>
            {details}
            <Card className="space-y-3">
              <h2 className="text-lg font-semibold">Kitchen notes</h2>
              <p className="text-sm text-muted">Optional · Applies to all meals in this order.</p>
              <Field label="Allergies or dietary requirements" hint="For severe allergies, confirm with the kitchen before ordering.">
                <textarea className={inputCls} maxLength={500} value={dietary} onChange={e => setDietary(e.target.value)} />
              </Field>
              <Field label="Spice level">
                <select className={inputCls} value={spice} onChange={e => setSpice(e.target.value)}>
                  <option value="">Kitchen default</option>
                  <option value="mild">Mild</option>
                  <option value="medium">Medium</option>
                  <option value="hot">Hot</option>
                </select>
              </Field>
              <Field label="Special requests">
                <textarea className={inputCls} placeholder="e.g. No onion in the chicken curry" maxLength={500} value={requests} onChange={e => setRequests(e.target.value)} />
              </Field>
              <p className="text-sm text-muted" role="status">{remaining < 0 ? `Shorten kitchen notes by ${-remaining} characters to place your order.` : `${remaining} characters remaining`}</p>
            </Card>
            {!profileReady && <p role="status" className="text-sm font-medium text-brand">Save your phone number and delivery address to continue.</p>}
            {quote && profileReady && (
              <Card>
                <h2 className="mb-2 text-lg font-semibold">Summary</h2>
                <dl className="space-y-1.5 text-[15px]">
                  {quote.days.map((d) => (
                    <div key={d.date} className="flex justify-between"><dt className="text-muted">{longDay(d.date)}</dt><dd>{money(d.items_cents)}</dd></div>
                  ))}
                  <div className="flex justify-between"><dt className="text-muted">Delivery ({distanceLabel(quote.distance_km)} by road × {quote.days.length})</dt><dd>{money(quote.days.reduce((s, d) => s + d.delivery_fee_cents, 0))}</dd></div>
                  {quote.owed_cents > 0 && <div className="flex justify-between"><dt className="text-muted">Earlier cancellation fees</dt><dd>{money(quote.owed_cents)}</dd></div>}
                  <div className="flex justify-between border-t border-line pt-2 text-lg font-semibold"><dt>Total</dt><dd>{money(quote.total_cents)}</dd></div>
                </dl>
                {config?.loyalty.enabled && (
                  <dl className="mt-3 space-y-1 rounded-md bg-cream px-3 py-2 text-sm">
                    {quote.points_spend > 0 && <div className="flex justify-between"><dt className="text-muted">Points used</dt><dd>{pointsLabel(quote.points_spend)} of {pointsLabel(quote.points_balance)}</dd></div>}
                    <div className="flex justify-between"><dt className="text-muted">Points you will earn</dt><dd>{pointsLabel(quote.points_earn)}</dd></div>
                  </dl>
                )}
                {picker}
                <Button className="mt-4 w-full" disabled={busy || remaining < 0} onClick={place}>{busy ? "Placing order…" : `Place order · ${money(quote.total_cents)}`}</Button>
              </Card>
            )}
            <ErrorNote message={error || menuError} />
            {config && <p className="px-1 text-xs leading-relaxed text-muted">{policyText(config)}</p>}
          </>
        )}
      </aside>
    </main>
  );
}
