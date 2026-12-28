"use client";
import type { Decide } from "./Decision";
import { useState } from "react";
import { useSession } from "./session";
import { money } from "@/lib/format";
import type { Card, Order, OrderDay } from "@/lib/types";
import { Button, ErrorNote, Modal } from "./ui";
import { api, requestHeaders } from "@/lib/api";

export function usePayment() {
  const { config } = useSession();
  const [cash, setCash] = useState(false);
  const available = !!config?.payid_enabled;
  const method = available && !cash ? "payid" : "cod";
  const picker = (
    <fieldset className="my-3 rounded-md border border-line p-3 text-sm">
      <legend className="px-1 font-semibold">Payment method</legend>
      <div className="flex flex-wrap gap-4">
        {available && (
          <label className="flex items-center gap-2">
            <input type="radio" name="payment" checked={!cash} onChange={() => setCash(false)} />
            PayID
          </label>
        )}
        <label className="flex items-center gap-2">
          <input type="radio" name="payment" checked={method === "cod"} onChange={() => setCash(true)} />
          Cash
        </label>
      </div>
      <p className="mt-2 text-muted">
        {method === "payid"
          ? "After placing your order, pay by PayID for each delivery using its reference in My orders. You can share a screenshot there."
          : "Pay the driver in cash for each delivery."}
      </p>
    </fieldset>
  );
  return { method, picker };
}

export function PayIDDetails({ order, day }: { order: Order; day: OrderDay }) {
  if (order.payment_method !== "payid" || day.status === "cancelled") return null;
  if (day.status === "delivered")
    return (
      <p className="mt-2 text-sm font-medium text-brand">
        PayID received · {money(day.collect_cents)} · {day.payment_reference}
      </p>
    );
  if (!day.collect_cents) return <p>No payment required</p>;
  return (
    <div className="mt-3 space-y-1 rounded-md bg-brand-soft p-3 text-sm">
      <strong>PayID · {money(day.collect_cents)} to transfer</strong>
      {order.payid?.endsWith(".test") && (
        <p className="font-semibold text-chili">Test recipient only. Do not send money.</p>
      )}
      <p className="break-all">
        PayID · <strong className="select-all">{order.payid}</strong>
      </p>
      <p>Account name · {order.payid_name}</p>
      <p>
        Bank reference · <strong className="select-all font-mono">{day.payment_reference}</strong>
      </p>
      <p className="text-muted">
        Check the account name in your banking app. If it differs, stop and contact the kitchen.
      </p>
      <ReceiptUpload day={day} />
    </div>
  );
}

function ReceiptUpload({ day }: { day: OrderDay }) {
  const [sent, setSent] = useState(false);
  const [file, setFile] = useState<File>();
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  if (sent || day.has_payid_proof) return <p role="status" className="pt-2 font-medium">Receipt shared · Awaiting bank verification. Please don’t pay twice.</p>;
  const upload = async () => {
    if (!file) return;
    if (file.size > 4 * 1024 * 1024) return setError("Choose a screenshot up to 4 MB.");
    setBusy(true);
    setError(null);
    try {
      const form = new FormData();
      form.append("file", file);
      await api(`/order-days/${day.id}/payid-proof`, { form });
      setSent(true);
      setFile(undefined);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  };
  return (
    <details className="pt-2">
      <summary className="cursor-pointer font-semibold text-brand">Share a PayID receipt (optional)</summary>
      <p className="my-2">Include the amount and reference. Crop out balances and personal details. Only the owners can view the screenshot. PNG or JPEG up to 4 MB.</p>
      <input className="block w-full text-sm file:mr-2 file:rounded-lg file:bg-white file:p-2" type="file" aria-label="PayID screenshot"
        accept="image/jpeg,image/png" disabled={busy} onChange={e => { setFile(e.target.files?.[0]); setError(null); }} />
      <ErrorNote message={error} />
      <Button className="mt-2" size="sm" disabled={!file || busy} onClick={upload}>{busy ? "Sharing…" : "Share receipt"}</Button>
    </details>
  );
}

export function ReceiptViewer({ card }: { card: Card }) {
  const [url, setUrl] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const view = async () => {
    setBusy(true);
    setError(null);
    try {
      const response = await fetch(`/api/v1/admin/queue/${card.id}/payid-proof`, { headers: requestHeaders(), cache: "no-store" });
      if (!response.ok) throw new Error("Could not open receipt");
      setUrl(URL.createObjectURL(await response.blob()));
    } catch {
      setError("Could not open receipt. Try again.");
    } finally {
      setBusy(false);
    }
  };
  return (
    <>
      <Button size="sm" variant="soft" disabled={busy} onClick={view}>View PayID receipt</Button>
      <ErrorNote message={error} />
      {url && <Modal open title="PayID receipt" onClose={() => { URL.revokeObjectURL(url); setUrl(""); }}>
        <p className="mb-3">Check your bank for {card.payment_reference}. A screenshot alone doesn’t confirm payment.</p>
        {/* eslint-disable-next-line @next/next/no-img-element */}
        <img className="max-h-[65dvh] w-full object-contain" src={url} alt="Customer PayID receipt" />
      </Modal>}
    </>
  );
}

export function Collection({ card }: { card: Card }) {
  if (card.payment_method === "stripe") return <>Paid online</>;
  if (!card.collect_cents) return <>Nothing due</>;
  return (
    <>
      {card.status === "delivered" ? "Received" : card.payment_method === "payid" ? "Verify" : "Collect"} <strong>{money(card.collect_cents)}</strong>{" "}
      {card.payment_method === "payid" ? (
        <>
          PayID · <span className="font-mono">{card.payment_reference}</span>
        </>
      ) : (
        "cash"
      )}
    </>
  );
}

export async function advanceOrder(card: Card, status: string, decide: Decide) {
  const receipt = card.payment_method === "payid" && status === "delivered";
  if (
    receipt &&
    card.collect_cents > 0 &&
    !await decide({
      title: "Confirm PayID receipt", action: "Confirm receipt",
      message: `Check the bank account for ${money(card.collect_cents)} with reference ${card.payment_reference}. Confirm receipt and mark delivered?`,
    })
  )
    return;
  await api(`/admin/queue/${card.id}/status`, { body: { status, payid_received: receipt } });
}
