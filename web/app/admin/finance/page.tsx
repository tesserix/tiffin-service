"use client";
import { useState } from "react";
import { api, downloadFile } from "@/lib/api";
import { dayLabel, money, pointsLabel } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Finance } from "@/lib/types";
import { Card, ErrorNote, Loading } from "@/components/ui";

const ranges = [{ label: "Last 7 days", days: 7 }, { label: "Last 30 days", days: 30 }, { label: "Last 90 days", days: 90 }];

function Row({ label, value, hint }: { label: string; value: string; hint?: string }) {
  return (
    <div className="flex items-baseline justify-between gap-4 py-2">
      <div><dt className="text-sm">{label}</dt>{hint && <dd className="text-xs text-muted">{hint}</dd>}</div>
      <dd className="font-medium tabular-nums">{value}</dd>
    </div>
  );
}

export default function FinancePage() {
  const [days, setDays] = useState(30);
  const { data, error } = useLoad(() => api<Finance>(`/admin/finance?days=${days}`), `finance-${days}`);
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><h1 className="text-xl font-semibold">Finance</h1><p className="text-sm text-muted">Sales count delivered days only. Cancelled days appear as fees.</p></div>
        <div className="inline-flex rounded-md border border-line bg-paper p-0.5" role="group" aria-label="Date range">
          {ranges.map((r) => <button key={r.days} type="button" aria-pressed={days === r.days} onClick={() => setDays(r.days)} className={`rounded px-3 py-1 text-sm ${days === r.days ? "bg-ink text-white" : "text-muted hover:text-ink"}`}>{r.label}</button>)}
        </div>
      </div>
      <ErrorNote message={error} />
      <OrderReports days={days} />
      {!data ? <Loading /> : (
        <>
          <div className="grid gap-4 sm:grid-cols-2 xl:grid-cols-4">
            <Card className="p-4"><p className="text-sm text-muted">PayID still to collect</p><p className="mt-1 text-2xl font-semibold tabular-nums">{money(data.payid_to_collect_cents)}</p><p className="text-xs text-muted">Verify bank receipts at delivery</p></Card>
            <Card className="p-4"><p className="text-sm text-muted">Sales</p><p className="mt-1 text-2xl font-semibold tabular-nums">{money(data.sales_cents)}</p><p className="text-xs text-muted">{data.delivered_days} delivered meal days</p></Card>
            <Card className="p-4"><p className="text-sm text-muted">Cash still to collect</p><p className="mt-1 text-2xl font-semibold tabular-nums">{money(data.cash_to_collect_cents)}</p><p className="text-xs text-muted">Cash on delivery, orders not yet delivered</p></Card>
            <Card className="p-4"><p className="text-sm text-muted">Points owed to customers</p><p className="mt-1 text-2xl font-semibold tabular-nums">{money(data.points_liability_cents)}</p><p className="text-xs text-muted">{pointsLabel(data.points_outstanding)} outstanding</p></Card>
          </div>
          <div className="grid gap-4 lg:grid-cols-2">
            <Card className="p-4"><h2 className="font-semibold">Sales breakdown</h2>
              <dl className="mt-2 divide-y divide-line">
                <Row label="Food" value={money(data.food_cents)} />
                <Row label="Delivery fees" value={money(data.delivery_fee_cents)} />
                <Row label="Total sales" value={money(data.sales_cents)} />
                <Row label="Cancellation fees charged" value={money(data.cancel_fees_cents)} hint="Cancelled days in this range" />
                <Row label="Fees customers still owe" value={money(data.fees_owed_cents)} hint="All time, collected on their next order" />
              </dl>
            </Card>
            <Card className="p-4"><h2 className="font-semibold">Points</h2>
              <dl className="mt-2 divide-y divide-line">
                <Row label="Issued" value={pointsLabel(data.points_issued)} hint="Delivered orders and referral bonuses" />
                <Row label="Redeemed" value={pointsLabel(data.points_redeemed)} />
                <Row label="Refunded" value={pointsLabel(data.points_refunded)} hint="Returned when an order was cancelled" />
                <Row label="Adjusted by you" value={pointsLabel(data.points_adjusted)} />
                <Row label="Outstanding (all time)" value={pointsLabel(data.points_outstanding)} />
              </dl>
            </Card>
          </div>
          <Card className="p-0">
            <h2 className="px-4 pt-4 font-semibold">Sales by day</h2>
            {data.per_day.length === 0 ? <p className="px-4 py-4 text-sm text-muted">No delivered orders in this range.</p> : (
              <table className="mt-2 w-full text-left text-sm"><thead className="text-xs uppercase tracking-wide text-muted"><tr><th className="px-4 py-2 font-medium">Day</th><th className="px-4 py-2 font-medium">Delivered</th><th className="px-4 py-2 text-right font-medium">Sales</th></tr></thead>
                <tbody>{data.per_day.map((d) => <tr key={d.date} className="border-t border-line"><td className="px-4 py-2">{dayLabel(d.date)}</td><td className="px-4 py-2 tabular-nums">{d.delivered}</td><td className="px-4 py-2 text-right tabular-nums">{money(d.sales_cents)}</td></tr>)}</tbody></table>
            )}
          </Card>
        </>
      )}
    </div>
  );
}

type ReportRow = { id: string; placed: string; method: string; amount: number; archived: boolean; invoiced: boolean };

function OrderReports({ days }: { days: number }) {
  const path = `/admin/orders?days=${days}`;
  const { data, error } = useLoad(() => api<{ orders: ReportRow[] }>(path), path);
  const [failure, setFailure] = useState<string | null>(null);
  const save = (url: string, name: string) => {
    setFailure(null);
    void downloadFile(url, name).catch(e => setFailure(e.message));
  };
  return (
    <Card>
      <div className="flex flex-wrap items-center gap-3">
        <h2 className="mr-auto font-semibold">Order records</h2>
        {["orders", "audit"].map(kind => (
          <button key={kind} className="rounded-xl bg-brand-soft px-3 py-2 text-sm font-medium text-brand"
            onClick={() => save(path + "&export=" + kind, kind + ".csv")}>
            {kind === "audit" ? "Audit log" : "Orders"} CSV
          </button>
        ))}
      </div>
      <p className="mt-2 text-sm text-muted">Orders placed in the last {days} days. Invoice totals include delivered meals and carried fees. The audit log covers activity during this period.</p>
      <ErrorNote message={failure || error} />
      <div className="mt-3 max-h-80 divide-y divide-line overflow-auto">
        {data?.orders.map(o => (
          <div key={o.id} className="flex flex-wrap items-center gap-3 py-3 text-sm">
            <span className="mr-auto">{new Date(o.placed).toLocaleDateString("en-AU")} · #{o.id.slice(0, 8)} · {o.method.toUpperCase()}</span>
            <span className="text-muted">{o.archived ? "Archived" : "Archive pending"}</span>
            {o.invoiced ? <button className="font-medium text-brand underline" onClick={() => save(`/admin/orders/${o.id}/invoice`, `invoice-${o.id}.pdf`)}>Invoice PDF · {money(o.amount)}</button> : <span>No invoice</span>}
          </div>
        ))}
        {data?.orders.length === 0 && <p className="py-2 text-sm text-muted">No orders placed in this period.</p>}
      </div>
    </Card>
  );
}
