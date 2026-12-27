"use client";
import { AddressLookup } from "./AddressLookup";
import { money } from "@/lib/format";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { useSession } from "./session";
import { Button, Card, ErrorNote, Field, inputCls } from "./ui";

export const distanceLabel = (km: number) => (Math.ceil(km * 100) / 100).toFixed(2) + " km";

export function useDeliveryDetails() {
  const { user, address, refresh } = useSession();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [saved, setSaved] = useState(false);
  const [form, setForm] = useState({ name: "", phone: "", line1: "", suburb: "", postcode: "", instructions: "" });
  const [seeded, setSeeded] = useState(false);

  if (user && !seeded) {
    setSeeded(true);
    setForm({ name: user.name, phone: user.phone ?? "", line1: address?.line1 ?? "", suburb: address?.suburb ?? "", postcode: address?.postcode ?? "", instructions: address?.instructions ?? "" });
  }

  const validPhone = /^(0|\+61)[23478][0-9]{8}$/.test(form.phone.replace(/[ ()-]/g, ""));
  const validAddress = !!form.line1.trim() && !!form.suburb.trim() && /^[0-9]{4}$/.test(form.postcode.trim());
  const profileReady = !!user && !!address && !address.needs_check && validPhone && validAddress &&
    user.phone === form.phone.trim() && user.name === form.name.trim() && address.line1 === form.line1.trim() &&
    address.suburb === form.suburb.trim() && address.postcode === form.postcode.trim() && address.instructions === form.instructions.trim();

  const { line1, suburb, postcode } = form;
  const key = JSON.stringify([line1, suburb, postcode]);
  const [estimate, setEstimate] = useState<{ key: string; message: string } | null>(null);
  useEffect(() => {
    if (!user || !validAddress || profileReady) return;
    const controller = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const result = await api<{ distance_km: number; delivery_fee_cents: number }>("/me/address/estimate", {
          body: { line1, suburb, postcode }, signal: controller.signal,
        });
        if (controller.signal.aborted) return;
        const fee = result.delivery_fee_cents === 0 ? "Free delivery" : money(result.delivery_fee_cents) + " per delivery";
        setEstimate({ key, message: distanceLabel(result.distance_km) + " by road · " + fee });
      } catch (e) {
        if (!controller.signal.aborted) setEstimate({ key, message: (e as Error).message });
      }
    }, 650);
    return () => { clearTimeout(timer); controller.abort(); };
  }, [key, line1, suburb, postcode, validAddress, user, profileReady]);

  const saveProfile = async () => {
    if (!validPhone || !validAddress) {
      setError("Enter an Australian phone number, street, suburb and four-digit postcode.");
      return;
    }
    setSaved(false);
    setBusy(true);
    setError(null);
    try {
      await api("/me", { method: "PUT", body: { name: form.name, phone: form.phone } });
      await api("/me/address", { method: "PUT", body: { line1: form.line1, suburb: form.suburb, postcode: form.postcode, instructions: form.instructions } });
      await refresh();
      setSaved(true);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };

  const details = (
    <Card className="space-y-3">
      <h2 className="text-lg font-semibold">Delivery details</h2>
      <Field label="Name"><input className={inputCls} value={form.name} onChange={(e) => setForm({ ...form, name: e.target.value })} /></Field>
      <Field label="Phone number (required)" hint="Include the area code or +61."><input required type="tel" autoComplete="tel" className={inputCls} inputMode="tel" value={form.phone} onChange={(e) => setForm({ ...form, phone: e.target.value })} /></Field>
      {address?.needs_check && <p className="text-sm text-brand">Please verify your street and save it again for accurate delivery pricing.</p>}
      <AddressLookup value={form.line1}
        onChange={(line1) => { setForm({ ...form, line1 }); setError(null); setSaved(false); }}
        onPick={({ line1, suburb, postcode }) => setForm({ ...form, line1, suburb, postcode })} />
      <div className="grid grid-cols-2 gap-3">
        <Field label="Suburb (required)"><input required autoComplete="address-level2" className={inputCls} value={form.suburb} onChange={(e) => setForm({ ...form, suburb: e.target.value })} /></Field>
        <Field label="Postcode (required)"><input required autoComplete="postal-code" className={inputCls} inputMode="numeric" value={form.postcode} onChange={(e) => setForm({ ...form, postcode: e.target.value })} /></Field>
      </div>
      {validAddress && !profileReady && <p role="status" className="rounded-xl bg-brand-soft p-3 text-sm text-brand">
        {estimate?.key === key ? estimate.message : "Checking driving distance…"}
      </p>}
      {profileReady && address && config && <p className="rounded-xl bg-brand-soft p-3 text-sm text-brand">
        {distanceLabel(address.distance_km)} by road · {money(config.delivery_bands.find((b) => !b.max_km || address.distance_km <= b.max_km)?.cents ?? 0)} per delivery
      </p>}
      <Field label="Delivery notes" hint="Gate code, leave at door…"><input className={inputCls} value={form.instructions} onChange={(e) => setForm({ ...form, instructions: e.target.value })} /></Field>
      <ErrorNote message={error} />
      {saved && profileReady && <p role="status" className="text-sm font-medium text-brand">Delivery details saved.</p>}
      <Button className="w-full" disabled={busy} onClick={saveProfile}>{busy ? "Saving…" : profileReady ? "Update details" : "Save details"}</Button>
    </Card>
  );
  return { details, profileReady };
}
