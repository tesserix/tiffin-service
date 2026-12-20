"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import type { Settings } from "@/lib/types";
import { Button, Card, Chip, ErrorNote, Field, Loading, inputCls } from "@/components/ui";

const known = [
  { name: "stripe_secret_key", label: "Stripe secret key" },
  { name: "stripe_webhook_secret", label: "Stripe webhook signing secret" },
  { name: "google_client_secret", label: "Google sign-in client secret" },
];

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
    <div className="space-y-6">
      <h1 className="text-3xl font-semibold">Settings</h1>
      <ErrorNote message={err ?? error} />
      {msg && <p role="status" className="rounded-xl border border-[#bfe9d2] bg-leaf-soft px-4 py-2.5 text-leaf">{msg}</p>}
      <Card className="space-y-4">
        <h2 className="text-xl font-semibold">Delivery fee by distance</h2>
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
        <h2 className="text-xl font-semibold">Cancellation fees</h2>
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
        <h2 className="text-xl font-semibold">Kitchen</h2>
        <div className="grid gap-3 sm:grid-cols-3">
          <Field label="Delivery time (HH:MM)"><input className={inputCls} value={cfg.delivery_time} onChange={(e) => set({ delivery_time: e.target.value })} /></Field>
          <Field label="Orders close (minutes before)"><input className={inputCls} inputMode="numeric" value={cfg.order_cutoff_minutes} onChange={(e) => set({ order_cutoff_minutes: num(e.target.value) })} /></Field>
          <Field label="Time zone"><input className={inputCls} value={cfg.timezone} onChange={(e) => set({ timezone: e.target.value })} /></Field>
          <Field label="Kitchen latitude"><input className={inputCls} inputMode="decimal" value={cfg.kitchen.Lat} onChange={(e) => set({ kitchen: { ...cfg.kitchen, Lat: num(e.target.value) } })} /></Field>
          <Field label="Kitchen longitude"><input className={inputCls} inputMode="decimal" value={cfg.kitchen.Lng} onChange={(e) => set({ kitchen: { ...cfg.kitchen, Lng: num(e.target.value) } })} /></Field>
        </div>
      </Card>
      <Button onClick={save}>Save settings</Button>
      <SecretsCard />
    </div>
  );
}
