"use client";
import { usePayment } from "@/components/Payment";
import Link from "next/link";
import { useRouter } from "next/navigation";
import { useEffect, useMemo, useState } from "react";
import { api, placeOrder } from "@/lib/api";
import { cartKey, cartLines, clearCart, setQty, setRewardQty, useCart, useRewardCart } from "@/lib/cart";
import { longDay, money, policyText, pointsLabel, priceFor, sizeName } from "@/lib/format";
import type { MenuDay, Quote, Reward } from "@/lib/types";
import { Button, Card, ErrorNote, Field, Loading, Stepper, inputCls } from "@/components/ui";
import { useSession } from "@/components/session";

export default function Checkout() {
  const { user, address, config, ready, refresh } = useSession();
  const cart = useCart();
  const rewardCart = useRewardCart();
  const [rewards, setRewards] = useState<Reward[]>([]);
  const router = useRouter();
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [quote, setQuote] = useState<Quote | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [dietary, setDietary] = useState("");
  const [busy, setBusy] = useState(false);
  const [form, setForm] = useState({ name: "", phone: "", line1: "", suburb: "", postcode: "", instructions: "" });
  const [seeded, setSeeded] = useState(false);

  useEffect(() => { api<{ days: MenuDay[] }>("/menu").then((r) => setDays(r.days)).catch((e: Error) => setError(e.message)); }, []);
  useEffect(() => { api<{ rewards: Reward[] }>("/rewards").then((r) => setRewards(r.rewards)).catch(() => undefined); }, []);
  if (user && !seeded) {
    setSeeded(true);
    setForm({ name: user.name, phone: user.phone, line1: address?.line1 ?? "", suburb: address?.suburb ?? "", postcode: address?.postcode ?? "", instructions: address?.instructions ?? "" });
  }

  const lines = useMemo(() => cartLines(cart, rewardCart), [cart, rewardCart]);
  const { method, picker } = usePayment();
  const body = useMemo(() => ({ payment_method: method, days: lines }), [lines, method]);
  const validPhone = /^(0|\+61)[23478][0-9]{8}$/.test(form.phone.replace(/[ ()-]/g, ""));
  const validAddress = !!form.line1.trim() && !!form.suburb.trim() && /^[0-9]{4}$/.test(form.postcode.trim());
  const profileReady = !!user && !!address && validPhone && validAddress &&
    user.phone === form.phone.trim() && user.name === form.name.trim() && address.line1 === form.line1.trim() &&
    address.suburb === form.suburb.trim() && address.postcode === form.postcode.trim() && address.instructions === form.instructions.trim();

  useEffect(() => {
    if (!profileReady || lines.length === 0) return;
    const controller = new AbortController();
    api<Quote>("/orders/quote", { body, signal: controller.signal })
      .then((q) => { setQuote(q); setError(null); })
      .catch((e: Error) => { if (!controller.signal.aborted) { setQuote(null); setError(e.message); } });
    return () => controller.abort();
  }, [body, profileReady, lines.length, address?.distance_km]);

  const saveProfile = async () => {
    if (!validPhone || !validAddress) {
      setError("Enter an Australian phone number, street, suburb and four-digit postcode.");
      return;
    }
    setBusy(true);
    setError(null);
    try {
      await api("/me", { method: "PUT", body: { name: form.name, phone: form.phone } });
      await api("/me/address", { method: "PUT", body: { line1: form.line1, suburb: form.suburb, postcode: form.postcode, instructions: form.instructions } });
      await refresh();
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const place = async () => {
    setBusy(true);
    setError(null);
    try {
      if (!user || !profileReady) return;
      const id = await placeOrder("/orders", user.id, { ...body, dietary });
      clearCart();
      router.push("/orders?placed=" + encodeURIComponent(id));
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };

  if (!ready || !days) return <Loading />;
  if (lines.length === 0)
    return (
      <main className="mx-auto max-w-2xl px-4 py-16 text-center">
        <h1 className="text-2xl font-semibold">Your cart is empty</h1>
        <p className="mt-2 text-muted">Choose a few days from the menu to get started.</p>
        <Link href="/"><Button className="mt-6">Browse the menu</Button></Link>
      </main>
    );

  const itemOf = (date: string, id: string) => days.find((d) => d.date === date)?.items.find((i) => i.id === id);

  return (
    <main className="mx-auto grid max-w-7xl gap-8 px-4 py-6 sm:px-6 lg:grid-cols-[minmax(0,1fr)_22rem]">
      <div className="space-y-5">
        <h1 className="font-display text-3xl">Checkout</h1>
        {lines.map(({ date, lines: ls }) => (
          <Card key={date}>
            <h2 className="mb-2 text-lg font-semibold">{longDay(date)}</h2>
            <ul className="divide-y divide-line">
              {ls.map((l) => {
                const it = itemOf(date, l.item_id);
                return (
                  <li key={cartKey(l.item_id, l.size)} className="flex items-center justify-between gap-3 py-2.5">
                    <span>{it ? `${it.name}${l.size ? ` (${sizeName(l.size)})` : ""}` : "Unavailable item"}<span className="block text-sm text-muted">{it ? money(priceFor(it, l.size)) : "No longer on the menu"}</span></span>
                    <Stepper qty={l.qty} label={it?.name ?? "item"} onChange={(n) => setQty(date, cartKey(l.item_id, l.size), n)} />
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
            <Card className="space-y-3">
              <h2 className="text-lg font-semibold">Delivery details</h2>
              <Field label="Name"><input className={inputCls} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></Field>
              <Field label="Phone number (required)" hint="Include the area code or +61."><input required type="tel" autoComplete="tel" className={inputCls} inputMode="tel" value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} /></Field>
              <Field label="Street address (required)"><input required autoComplete="street-address" className={inputCls} value={form.line1} onChange={(e) => setForm({ ...form, line1: e.target.value })} /></Field>
              <div className="grid grid-cols-2 gap-3">
                <Field label="Suburb (required)"><input required autoComplete="address-level2" className={inputCls} value={form.suburb} onChange={(e) => setForm({ ...form, suburb: e.target.value })} /></Field>
                <Field label="Postcode (required)"><input required autoComplete="postal-code" className={inputCls} inputMode="numeric" value={form.postcode} onChange={(e) => setForm({ ...form, postcode: e.target.value })} /></Field>
              </div>
              <Field label="Delivery notes" hint="Gate code, leave at door…"><input className={inputCls} value={form.instructions} onChange={(e) => setForm({ ...form, instructions: e.target.value })} /></Field>
              <Button variant="ghost" className="w-full" disabled={busy} onClick={saveProfile}>{profileReady ? "Update details" : "Save details"}</Button>
            </Card>

            <Card><Field label="Allergies or dietary requirements" hint="Applies to all meals in this order. For severe allergies, confirm with the kitchen before ordering."><textarea className={inputCls} maxLength={500} value={dietary} onChange={e=>setDietary(e.target.value)} /></Field></Card>
            {!profileReady && <p role="status" className="text-sm font-medium text-brand">Save your phone number and delivery address to continue.</p>}
            {quote && profileReady && (
              <Card>
                <h2 className="mb-2 text-lg font-semibold">Summary</h2>
                <dl className="space-y-1.5 text-[15px]">
                  {quote.days.map((d) => (
                    <div key={d.date} className="flex justify-between"><dt className="text-muted">{longDay(d.date)}</dt><dd>{money(d.items_cents)}</dd></div>
                  ))}
                  <div className="flex justify-between"><dt className="text-muted">Delivery ({quote.distance_km.toFixed(1)} km × {quote.days.length})</dt><dd>{money(quote.days.reduce((s, d) => s + d.delivery_fee_cents, 0))}</dd></div>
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
                <Button className="mt-4 w-full" disabled={busy} onClick={place}>{busy ? "Placing order…" : `Place order · ${money(quote.total_cents)}`}</Button>
              </Card>
            )}
            <ErrorNote message={error} />
            {config && <p className="px-1 text-xs leading-relaxed text-muted">{policyText(config)}</p>}
          </>
        )}
      </aside>
    </main>
  );
}
