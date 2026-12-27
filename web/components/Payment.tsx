"use client";
import type { Decide } from "./Decision";
import { useState } from "react";
import { useSession } from "./session";
import { money } from "@/lib/format";
import type { Card, Order, OrderDay } from "@/lib/types";
import { api } from "@/lib/api";

export function usePayment() {
  const { config } = useSession();
  const [cash, setCash] = useState(false);
  const available = !!config?.payid_enabled;
  const method = available && !cash ? "payid" : "cod";
  const picker = (
    <fieldset className="my-3 rounded-md border border-line p-3 text-sm">
      <legend className="px-1 font-semibold">Payment on delivery</legend>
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
          ? "Transfer at delivery using your banking app. Find the PayID and a separate reference for each day in My orders."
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
      <strong>PayID · {money(day.collect_cents)} due at delivery</strong>
      {order.payid?.endsWith(".test") && (
        <p className="font-semibold text-chili">Test recipient only. Do not send money.</p>
      )}
      <p className="break-all">
        PayID · <strong className="select-all">{order.payid}</strong>
      </p>
      <p>Account name · {order.payid_name}</p>
      <p>
        Reference · <strong className="select-all font-mono">{day.payment_reference}</strong>
      </p>
      <p className="text-muted">
        Check the account name in your banking app. If it differs, stop and contact the kitchen.
      </p>
    </div>
  );
}

export function Collection({ card }: { card: Card }) {
  if (card.payment_method === "stripe") return <>Paid online</>;
  if (!card.collect_cents) return <>Nothing due</>;
  return (
    <>
      {card.status === "delivered" ? "Received" : "Collect"} <strong>{money(card.collect_cents)}</strong>{" "}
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
