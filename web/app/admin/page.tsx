"use client";
import { ArrowUpRight, ChefHat } from "lucide-react";
import Link from "next/link";
import { useOrderUpdates } from "@/lib/useOrderUpdates";
import type { AvailabilityDay, Card as KitchenCard } from "@/lib/types";
import { useState } from "react";
import { api } from "@/lib/api";
import { addDays, dayLabel, money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Overview } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, ErrorNote, Loading, Stars } from "@/components/ui";

const Kpi = ({ label, value, sub }: { label: string; value: string; sub?: string }) => (
  <Card className="flex flex-col p-3 sm:p-4"><p className="text-sm text-muted">{label}</p><p className="mt-auto pt-2 text-xl font-semibold tracking-tight tabular-nums sm:text-2xl">{value}</p>{sub && <p className="mt-0.5 text-xs text-muted">{sub}</p>}</Card>
);

export default function Dashboard() {
  const { config } = useSession();
  const [range, setRange] = useState(30);
  const to = config?.today ?? "";
  const { data, error, reload } = useLoad(() => api<Overview>(`/admin/analytics?from=${addDays(to, -(range - 1))}&to=${to}`), `${to}:${range}`);
  const queue = useLoad(() => api<{ cards: KitchenCard[] }>(`/admin/queue?date=${to}`), to);
  const ledger = useLoad(() => api<{ profit: number; costs: number; sales: number }>(`/admin/inventory?period=${to}`), to);
  const upcoming = useLoad(() => api<{ days: AvailabilityDay[] }>("/admin/availability?days=14"), to);
  const booked = upcoming.data?.days.filter(d => d.date > to && d.booked > 0) ?? [];
  const live = useOrderUpdates("staff", !!to, () => { reload(); queue.reload(); ledger.reload(); upcoming.reload(); });
  const cards = queue.data?.cards ?? [];
  const open = cards.filter(c => ["placed","accepted","preparing"].includes(c.status));
  const tasks = open.flatMap(c => (c.lines ?? []).map(l => ({ ...l, event: c.history?.find(e => e.line === l.id) })));
  const unclaimed = tasks.filter(l => !l.event || l.event.action === "release");
  if (!config) return <Loading />;
  const max = Math.max(1, ...(data?.per_day ?? []).map((d) => d.orders));
  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-2xl font-semibold">Dashboard</h1>
        <p className="text-sm font-medium text-muted">{dayLabel(to)}</p>
      </div>
      <ErrorNote message={error ?? queue.error ?? ledger.error ?? upcoming.error} />
      <Card className="bg-brand-soft/70 sm:p-5">
        <div className="flex flex-wrap items-center justify-between gap-3">
          <div className="flex flex-wrap items-center gap-2">
            <ChefHat size={21} className="text-brand" />
            <h2 className="text-lg">Today in the kitchen</h2>
            <span className="rounded-full bg-white px-3 py-1 text-xs font-medium text-brand">{live ? "Live" : "Auto-refresh"}</span>
          </div>
          <Link className="inline-flex min-h-11 items-center gap-2 rounded-xl bg-brand px-4 text-sm font-semibold text-white hover:bg-brand-dark" href="/admin/queue">
            Open kitchen <ArrowUpRight size={16} />
          </Link>
        </div>
        {queue.data && <div className="my-3 grid grid-cols-2 gap-2 lg:grid-cols-4">
          <Kpi label="Awaiting acceptance" value={String(open.filter(c => c.status === "placed").length)} />
          <Kpi label="Portions unclaimed" value={String(unclaimed.reduce((sum, l) => sum + l.qty, 0))} />
          <Kpi label="Portions cooking" value={String(tasks.filter(l => l.event?.action === "claim").reduce((sum, l) => sum + l.qty, 0))} />
          <Kpi label="Ready to dispatch" value={String(cards.filter(c => c.status === "ready").length)} />
        </div>}
        {tasks.filter(l => l.event?.action === "claim").map(l => <p className="text-sm" key={l.id}>{l.event?.chef || "Kitchen"} · {l.qty} × {l.name}</p>)}
        {booked.length > 0 && <div className="mt-4">
          <h3 className="text-sm font-semibold">Upcoming preparation</h3>
          <div className="mt-2 flex gap-2 overflow-x-auto pb-2">{booked.map(d => (
            <Link key={d.date} href={`/admin/queue?date=${d.date}`} className="shrink-0 rounded-lg border border-line px-4 py-2 hover:bg-cream">
              <span className="block text-sm text-muted">{dayLabel(d.date)}</span>
              <strong>{d.booked} booked →</strong>
            </Link>
          ))}</div>
        </div>}
        {ledger.data && <Link className="mt-3 block rounded-lg bg-cream p-3 text-sm font-semibold" href="/admin/inventory">Delivered sales {money(ledger.data.sales)} · Expenses {money(ledger.data.costs)} · Operating result {money(ledger.data.profit)} →</Link>}
      </Card>
      <div className="flex flex-wrap items-center justify-between gap-3 pt-2">
        <h2 className="text-xl">Last {range} days</h2>
        <div className="flex rounded-xl border border-line bg-white p-1 shadow-xs" role="group" aria-label="Range">
          {[7, 30, 90].map((r) => (
            <Button key={r} size="sm" aria-pressed={range === r} className={range === r ? "" : "border-transparent shadow-none"}
              variant={range === r ? "primary" : "ghost"} onClick={() => setRange(r)}>{r} days</Button>
          ))}
        </div>
      </div>
      {!data ? (error ? <Button variant="ghost" onClick={reload}>Retry report</Button> : <Loading />) : (
        <>
          <div className="grid grid-cols-2 gap-3 md:grid-cols-3 xl:grid-cols-5">
            <Kpi label="Meal days delivered or booked" value={String(data.orders)} />
            <Kpi label="Booked value" value={money(data.revenue_cents)} />
            <Kpi label="Customers" value={String(data.customers)} sub={`${data.new_customers} new · ${data.returning_customers} returning`} />
            <Kpi label="Cancellations" value={`${Math.round(data.cancellation_rate * 100)}%`} sub={`${data.cancelled_days} days · ${money(data.cancel_fee_cents)} in fees`} />
            <Kpi label="Average rating" value={data.avg_rating ? data.avg_rating.toFixed(1) : "–"} sub="across all reviews" />
          </div>
          <Card>
            <h2 className="mb-4 text-lg font-semibold">Orders per day</h2>
            {data.per_day.length === 0 ? <p className="text-muted">No orders in this period yet.</p> : (
              <div role="img" aria-label={`Orders per day: ${data.per_day.map((d) => `${dayLabel(d.date)} ${d.orders}`).join(", ")}`} className="flex h-44 items-end gap-1.5 overflow-x-auto pb-6">
                {data.per_day.map((d) => (
                  <div key={d.date} className="group relative flex h-full min-w-6 flex-1 flex-col items-center justify-end" title={`${dayLabel(d.date)}: ${d.orders} orders, ${money(d.revenue_cents)}`}>
                    <span className="mb-1 text-xs text-muted">{d.orders}</span>
                    <div className="w-full rounded-t-md bg-brand" style={{ height: `${(d.orders / max) * 100}%`, minHeight: 4 }} />
                    <span className="absolute -bottom-5 whitespace-nowrap text-[10px] text-muted">{dayLabel(d.date).split(" ").slice(1).join(" ")}</span>
                  </div>
                ))}
              </div>
            )}
          </Card>
          <Card className="overflow-x-auto">
            <h2 className="mb-3 text-lg font-semibold">Popular dishes and repeat orders</h2>
            <table className="w-full min-w-[34rem] text-left text-[15px]">
              <thead className="text-sm text-muted"><tr><th className="py-2 font-medium">Meal</th><th className="font-medium">Orders</th><th className="font-medium">Customers</th><th className="font-medium">Reordered</th><th className="font-medium">Rating</th></tr></thead>
              <tbody className="divide-y divide-line">
                {data.top_items.map((i) => (
                  <tr key={i.name}><td className="py-2.5 font-medium">{i.name}</td><td>{i.orders}</td><td>{i.customers}</td><td>{i.reorders}</td><td>{i.reviews ? <span className="inline-flex items-center gap-1"><Stars value={i.avg_rating} /><span className="text-xs text-muted">({i.reviews})</span></span> : <span className="text-muted">–</span>}</td></tr>
                ))}
              </tbody>
            </table>
            {data.top_items.length === 0 && <p className="text-muted">Nothing ordered in this period.</p>}
          </Card>
        </>
      )}
    </div>
  );
}
