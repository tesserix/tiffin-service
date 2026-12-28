"use client";
import { AddressLookup } from "@/components/AddressLookup";
import { TimePicker } from "@/components/DatePicker";
import { useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { WEEKDAYS } from "@/lib/format";
import type { DayRule, LoyaltyTier, Settings } from "@/lib/types";
import { Select } from "@/components/Select";
import { Button, Card, Chip, ErrorNote, Field, Loading, inputCls } from "@/components/ui";

const known = [
  { name: "google_client_secret", label: "Google sign-in client secret" },
];

type StripeStatus = {
  configured: boolean;
  connected: boolean;
  id?: string;
  charges_enabled?: boolean;
  payouts_enabled?: boolean;
  problem?: string;
};

function StripeCard() {
  const { data, error, reload } = useLoad(() => api<StripeStatus>("/admin/stripe"), "stripe");
  const [key, setKey] = useState("");
  const [busy, setBusy] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  const connect = async () => {
    setBusy(true);
    setFailure(null);
    try {
      await api<StripeStatus>("/admin/stripe", { method: "PUT", body: { key } });
      reload();
    } catch (e) {
      setFailure((e as Error).message);
    } finally {
      setKey("");
      setBusy(false);
    }
  };
  return (
    <Card className="space-y-3">
      <h2 className="text-xl font-semibold">Mother’s Den Stripe account</h2>
      <ErrorNote message={failure ?? error ?? data?.problem ?? null} />
      {error && <Button variant="soft" onClick={reload}>Retry verification</Button>}
      {!data && !error && <p role="status">Checking account…</p>}
      {data && !data.configured && <p>Stripe linking is available on the configured production portal.</p>}
      {data?.configured && !error && (
        <>
          <div className="flex flex-wrap items-center gap-3">
            <Chip tone={data.connected ? "good" : undefined}>{data.connected ? "Verified" : "Not connected"}</Chip>
            <a className="underline" target="_blank" rel="noopener noreferrer" href={`https://dashboard.stripe.com/${data.id}/dashboard`}>Open Stripe dashboard</a>
          </div>
          {data.connected && <p role="status">Charges {data.charges_enabled ? "enabled" : "disabled"} in Stripe · Payouts {data.payouts_enabled ? "enabled" : "disabled"}</p>}
          <p className="text-sm text-muted">Account verification leaves customer checkout on cash and PayID where available.</p>
          {!data.connected && (
            <>
              <Field label="Restricted live key with read access to account details">
                <input type="password" autoComplete="off" className={inputCls} value={key} onChange={(e) => setKey(e.target.value)} placeholder="rk_live_…" />
              </Field>
              <Button disabled={!key.trim() || busy} onClick={connect}>{busy ? "Verifying…" : "Verify and connect"}</Button>
            </>
          )}
          {data.connected && <Button variant="soft" onClick={reload}>Check again</Button>}
        </>
      )}
    </Card>
  );
}

function SecretsCard() {
  const { data, error, reload } = useLoad(() => api<{ secrets: { name: string; updated_at: string }[] }>("/admin/secrets"), "secrets");
  const [values, setValues] = useState<Record<string, string>>({});
  const [msg, setMsg] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const save = async (name: string) => {
    setErr(null);
    setMsg(null);
    try {
      await api(`/admin/secrets/${name}`, { method: "PUT", body: { value: values[name] } });
      setValues({ ...values, [name]: "" });
      setMsg("Saved. The value is encrypted and cannot be read back.");
      reload();
    } catch (e) {
      setErr((e as Error).message);
    }
  };
  return (
    <Card>
      <h2 className="text-xl font-semibold">Secrets</h2>
      <p className="mb-4 text-sm text-muted">Stored encrypted in this shop&apos;s own database. You can replace a value but never read it back.</p>
      <ErrorNote message={err ?? error} />
      {msg && <p role="status" className="mb-3 text-sm text-leaf">{msg}</p>}
      <div className="space-y-4">
        {known.map((k) => {
          const set = data?.secrets.find((s) => s.name === k.name);
          return (
            <div key={k.name} className="flex flex-wrap items-end gap-3">
              <div className="min-w-56 flex-1">
                <Field label={k.label}><input type="password" autoComplete="off" className={inputCls} placeholder={set ? "••••••••  (replace)" : "Not set"} value={values[k.name] ?? ""} onChange={(e) => setValues({ ...values, [k.name]: e.target.value })} /></Field>
              </div>
              {set ? <Chip tone="good">Set {new Date(set.updated_at).toLocaleDateString("en-AU")}</Chip> : <Chip>Not set</Chip>}
              <Button size="sm" disabled={!values[k.name]} onClick={() => save(k.name)}>Save</Button>
            </div>
          );
        })}
      </div>
    </Card>
  );
}

export default function SettingsPage() {
  const [street, setStreet] = useState("");
  const [locating, setLocating] = useState(false);
  const { data, error } = useLoad(() => api<Settings>("/admin/settings"), "settings");
  const [form, setForm] = useState<Settings | null>(null);
  const [msg, setMsg] = useState<string | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const cfg = form ?? data;
  if (!cfg) return <Loading />;
  const set = (patch: Partial<Settings>) => setForm({ ...cfg, ...patch });
  const save = async () => {
    setErr(null);
    setMsg(null);
    try {
      await api("/admin/settings", { method: "PUT", body: cfg });
      setMsg("Saved. New prices and rules apply to new orders and quotes straight away.");
    } catch (e) {
      setErr((e as Error).message);
    }
  };
  const num = (v: string) => (v === "" ? 0 : Number(v));
  return (
    <div className="space-y-5">
      <h1 className="text-2xl font-semibold">Settings</h1>
      <ErrorNote message={err ?? error} />
      {msg && <p role="status" className="rounded-md border border-[#bfe9d2] bg-leaf-soft px-4 py-2.5 text-leaf">{msg}</p>}
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Order preferences</h2>
        <label className="flex items-center gap-2 text-sm font-medium">
          <input type="checkbox" className="size-4 accent-brand" checked={!!cfg.allow_kitchen_notes}
            onChange={e => set({ allow_kitchen_notes: e.target.checked })} />
          Ask about dietary requirements and special requests
        </label>
        <p className="text-sm text-muted">Leave off to ask only about spice level. Existing kitchen notes stay with their orders.</p>
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Homepage community counts</h2>
        <p className="text-sm text-muted">Visitors see the number of registered customers. The order total appears automatically from the 11th order. A weekly checkout counts once.</p>
        <label className="flex items-center gap-2 text-sm font-medium">
          <input type="checkbox" className="size-4 accent-brand" checked={!!cfg.hide_order_count}
            onChange={e => set({ hide_order_count: e.target.checked })} />
          Keep the order total hidden even after 10 orders
        </label>
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">PayID payments</h2>
        <p className="text-sm text-muted">Customers see these details after ordering. PayID is the default when configured. Clear both fields to offer cash only. Changes apply to new orders.</p>
        <div className="grid gap-3 md:grid-cols-2">
          <Field label="PayID" hint="Email, Australian mobile or 11-digit ABN"><input className={inputCls} value={cfg.payid} maxLength={254} onChange={e => set({ payid: e.target.value.trim() })} /></Field>
          <Field label="Registered account name" hint="Exactly as shown by the bank"><input className={inputCls} value={cfg.payid_name} maxLength={100} onChange={e => set({ payid_name: e.target.value })} /></Field>
        </div>
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Delivery minimum &amp; catering</h2>
        <p className="text-sm text-muted">The minimum applies to food per delivery. Distances use the driving route from the kitchen.</p>
        {cfg.delivery_radius && <div className="grid gap-3 sm:grid-cols-3">
          <Field label="Beyond (km)"><input className={inputCls} inputMode="decimal" value={cfg.delivery_radius.threshold_km} onChange={e => set({ delivery_radius: { ...cfg.delivery_radius, threshold_km: num(e.target.value) } })} /></Field>
          <Field label="Food minimum (AUD)"><input className={inputCls} inputMode="decimal" value={cfg.delivery_radius.minimum_cents / 100} onChange={e => set({ delivery_radius: { ...cfg.delivery_radius, minimum_cents: Math.round(num(e.target.value) * 100) } })} /></Field>
          <Field label="Party radius (km)"><input className={inputCls} inputMode="decimal" value={cfg.delivery_radius.party_km} onChange={e => set({ delivery_radius: { ...cfg.delivery_radius, party_km: num(e.target.value) } })} /></Field>
        </div>}
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Delivery fee by distance</h2>
        {cfg.delivery_bands.map((b, i) => (
          <div key={i} className="grid grid-cols-2 gap-3 sm:max-w-md">
            <Field label={i === cfg.delivery_bands.length - 1 ? "Beyond the last band (km)" : `Up to (km)`}>
              {i === cfg.delivery_bands.length - 1 ? <input className={`${inputCls} bg-cream`} disabled value="Everything further" /> :
                <input className={inputCls} inputMode="decimal" value={b.max_km} onChange={(e) => set({ delivery_bands: cfg.delivery_bands.map((x, j) => (j === i ? { ...x, max_km: num(e.target.value) } : x)) })} />}
            </Field>
            <Field label="Fee (AUD)"><input className={inputCls} inputMode="decimal" value={b.cents / 100} onChange={(e) => set({ delivery_bands: cfg.delivery_bands.map((x, j) => (j === i ? { ...x, cents: Math.round(num(e.target.value) * 100) } : x)) })} /></Field>
          </div>
        ))}
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Cancellation fees</h2>
        <p className="text-sm text-muted">Free more than this long before delivery; changes lock at the same point.</p>
        <Field label="Free until (minutes before delivery)"><input className={`${inputCls} sm:max-w-48`} inputMode="numeric" value={cfg.free_lead_minutes} onChange={(e) => set({ free_lead_minutes: num(e.target.value), modify_lead_minutes: num(e.target.value) })} /></Field>
        {cfg.cancellation_tiers.map((t, i) => (
          <div key={i} className="grid grid-cols-2 gap-3 sm:max-w-md">
            <Field label="Applies until (minutes before)"><input className={inputCls} inputMode="numeric" value={t.lead_minutes} onChange={(e) => set({ cancellation_tiers: cfg.cancellation_tiers.map((x, j) => (j === i ? { ...x, lead_minutes: num(e.target.value) } : x)) })} /></Field>
            <Field label="Fee (% of day total)"><input className={inputCls} inputMode="numeric" value={t.percent} onChange={(e) => set({ cancellation_tiers: cfg.cancellation_tiers.map((x, j) => (j === i ? { ...x, percent: num(e.target.value) } : x)) })} /></Field>
          </div>
        ))}
        <p className="text-sm text-muted">After the last band, orders can no longer be cancelled.</p>
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Opening days and ordering cut-off</h2>
        <p className="text-sm text-muted">For each weekday set when you deliver and the last moment a new order is accepted. A cut-off of &ldquo;1 day before at 20:00&rdquo; closes ordering for Tuesday at 8 pm on Monday. Cooking from scratch is easier to plan with an early cut-off.</p>
        <div className="overflow-x-auto">
          <table className="w-full min-w-[44rem] text-left text-sm">
            <thead className="text-xs uppercase tracking-wide text-muted"><tr><th className="pb-2 font-medium">Day</th><th className="pb-2 font-medium">Open</th><th className="pb-2 font-medium">Delivery from</th><th className="pb-2 font-medium">Delivery until</th><th className="pb-2 font-medium">Orders close</th><th className="pb-2 font-medium">at</th></tr></thead>
            <tbody>{cfg.schedule.map((r, i) => {
              const upd = (patch: Partial<DayRule>) => set({ schedule: cfg.schedule.map((x, j) => (j === i ? { ...x, ...patch } : x)) });
              return (
                <tr key={i} className="border-t border-line">
                  <td className="py-2 pr-3 font-medium">{WEEKDAYS[i]}</td>
                  <td className="py-2 pr-3"><input type="checkbox" aria-label={`${WEEKDAYS[i]} open`} checked={r.open} onChange={(e) => upd({ open: e.target.checked })} /></td>
                  <td className="py-2 pr-3"><TimePicker label={`${WEEKDAYS[i]} delivery from`} value={r.delivery_start} onChange={v => upd({ delivery_start: v })} /></td>
                  <td className="py-2 pr-3"><TimePicker label={`${WEEKDAYS[i]} delivery until`} value={r.delivery_end} onChange={v => upd({ delivery_end: v })} /></td>
                  <td className="py-2 pr-3">
                    <Select className="w-44" label={`${WEEKDAYS[i]} cut-off day`} value={String(r.cutoff_days_before)} onChange={(v) => upd({ cutoff_days_before: Number(v) })}
                      options={[{ value: "0", label: "Same day" }, ...[1, 2, 3, 4, 5, 6].map((n) => ({ value: String(n), label: `${n} day${n > 1 ? "s" : ""} before` }))]} />
                  </td>
                  <td className="py-2"><TimePicker label={`${WEEKDAYS[i]} cut-off time`} value={r.cutoff_time} onChange={v => upd({ cutoff_time: v })} /></td>
                </tr>
              );
            })}</tbody>
          </table>
        </div>
        <div className="grid gap-3 border-t border-line pt-4 sm:grid-cols-3">
          <Field label="Default meal cap per day" hint="0 means no limit. Override a single day on the Capacity page."><input className={inputCls} inputMode="numeric" value={cfg.max_meals_per_day} onChange={(e) => set({ max_meals_per_day: num(e.target.value) })} /></Field>
          <Field label="Time zone"><input className={inputCls} value={cfg.timezone} onChange={(e) => set({ timezone: e.target.value })} /></Field>
          <label className="flex items-start gap-2 pt-6 text-sm"><input type="checkbox" className="mt-1" checked={cfg.pause_orders} onChange={(e) => set({ pause_orders: e.target.checked })} /><span><span className="font-medium">Pause all new orders</span><span className="block text-muted">Existing orders are kept. Use for holidays or if you are unwell.</span></span></label>
        </div>
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Kitchen location</h2>
        <p className="text-sm text-muted">Delivery fees and the delivery route are measured from here.</p>
        <AddressLookup label="Find kitchen address" value={street} onChange={setStreet} onPick={async (item) => {
          setStreet(item.line1 + ", " + item.suburb + " " + item.postcode);
          setLocating(true);
          setErr(null);
          try {
            const kitchen = await api<Settings["kitchen"]>("/admin/settings/locate", { body: item });
            setForm((prev) => ({ ...(prev ?? cfg), kitchen }));
            setMsg("Location found. Save settings to use this dispatch point.");
          } catch (e) { setErr((e as Error).message); }
          finally { setLocating(false); }
        }} />
        {locating && <p role="status">Finding kitchen…</p>}
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label="Latitude"><input className={inputCls} inputMode="decimal" value={cfg.kitchen.Lat} onChange={(e) => set({ kitchen: { ...cfg.kitchen, Lat: num(e.target.value) } })} /></Field>
          <Field label="Longitude"><input className={inputCls} inputMode="decimal" value={cfg.kitchen.Lng} onChange={(e) => set({ kitchen: { ...cfg.kitchen, Lng: num(e.target.value) } })} /></Field>
        </div>
      </Card>
      <Card className="space-y-4">
        <h2 className="text-lg font-semibold">Loyalty points</h2>
        <label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={cfg.loyalty.enabled} onChange={(e) => set({ loyalty: { ...cfg.loyalty, enabled: e.target.checked } })} />Customers earn and spend points</label>
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label="Points earned per $1 of food"><input className={inputCls} inputMode="numeric" value={cfg.loyalty.points_per_dollar} onChange={(e) => set({ loyalty: { ...cfg.loyalty, points_per_dollar: num(e.target.value) } })} /></Field>
          <Field label="Value of one point (cents)" hint="Used to show customers what their points are worth."><input className={inputCls} inputMode="numeric" value={cfg.loyalty.point_value_cents} onChange={(e) => set({ loyalty: { ...cfg.loyalty, point_value_cents: num(e.target.value) } })} /></Field>
        </div>
        <p className="text-sm text-muted">At {cfg.loyalty.points_per_dollar} points per $1 and {cfg.loyalty.point_value_cents}¢ per point, a base-tier customer gets back about {((cfg.loyalty.points_per_dollar * cfg.loyalty.point_value_cents) / 100 * (cfg.loyalty.tiers[0]?.multiplier_pct ?? 100) / 100 * 100).toFixed(1)}% of what they spend as points.</p>
        <table className="w-full max-w-xl text-left text-sm">
          <thead className="text-xs uppercase tracking-wide text-muted"><tr><th className="pb-2 font-medium">Tier</th><th className="pb-2 font-medium">Lifetime points from</th><th className="pb-2 font-medium">Earn rate (%)</th></tr></thead>
          <tbody>{cfg.loyalty.tiers.map((t, i) => {
            const upd = (patch: Partial<LoyaltyTier>) => set({ loyalty: { ...cfg.loyalty, tiers: cfg.loyalty.tiers.map((x, j) => (j === i ? { ...x, ...patch } : x)) } });
            return (
              <tr key={i} className="border-t border-line">
                <td className="py-2 pr-3"><input className={`${inputCls} py-1.5`} aria-label="Tier name" value={t.name} onChange={(e) => upd({ name: e.target.value })} /></td>
                <td className="py-2 pr-3"><input className={`${inputCls} py-1.5`} inputMode="numeric" aria-label="Tier minimum" disabled={i === 0} value={t.min_lifetime} onChange={(e) => upd({ min_lifetime: num(e.target.value) })} /></td>
                <td className="py-2"><input className={`${inputCls} py-1.5`} inputMode="numeric" aria-label="Tier multiplier" value={t.multiplier_pct} onChange={(e) => upd({ multiplier_pct: num(e.target.value) })} /></td>
              </tr>
            );
          })}</tbody>
        </table>
      </Card>
      <Button disabled={locating} onClick={save}>Save settings</Button>
      <StripeCard />
      <SecretsCard />
    </div>
  );
}
