"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { longDay, money } from "@/lib/format";
import type { Card, OrderDay } from "@/lib/types";
import { Button, ErrorNote, Modal, inputCls } from "./ui";

type Props = ({ admin: true; day: Card } | { admin?: false; day: OrderDay }) & {
  onDone: () => void;
  onClose: () => void;
};

export function CancelDelivery({ day, admin, onDone, onClose }: Props) {
  const [reason, setReason] = useState("");
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const fee = admin ? 0 : day.cancel_fee_now_cents;
  const submit = async () => {
    setBusy(true);
    try {
      await api(`${admin ? "/admin/queue" : "/order-days"}/${day.id}/cancel`, { body: { reason: reason.trim() } });
      onDone();
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  };
  return (
    <Modal open onClose={() => !busy && onClose()} title={`Cancel ${longDay(day.date)}?`}>
      {admin && <p className="mb-2 font-medium">#{day.order_id.slice(0, 8).toUpperCase()} · {day.customer_name}</p>}
      <p>Only this delivery will be cancelled. {fee ? `The cancellation fee is ${money(fee)}.` : "There is no cancellation fee."}</p>
      {day.has_payid_proof && <p className="mt-2 text-chili">A PayID receipt was shared. Any refund must be arranged separately with the kitchen.</p>}
      <label className="mt-4 block font-medium">Cancellation reason
        <textarea className={inputCls} rows={3} maxLength={400} required disabled={busy} value={reason} onChange={e => setReason(e.target.value)} />
      </label>
      <p className="text-sm text-muted">Visible to the {admin ? "customer" : "owner"}. Leave out personal and bank details.</p>
      <ErrorNote message={error} />
      <div className="mt-4 flex flex-wrap justify-end gap-2">
        <Button variant="ghost" disabled={busy} onClick={onClose}>Keep delivery</Button>
        <Button variant="danger" disabled={busy || !reason.trim()} onClick={submit}>{fee ? `Cancel and pay ${money(fee)}` : "Cancel delivery"}</Button>
      </div>
    </Modal>
  );
}
