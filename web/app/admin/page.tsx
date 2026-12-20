"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { addDays, dayLabel, money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { Overview } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, ErrorNote, Loading, Stars } from "@/components/ui";

const Kpi = ({ label, value, sub }: { label: string; value: string; sub?: string }) => (
  <Card className="p-4"><p className="text-sm text-muted">{label}</p><p className="mt-1 font-extrabold tracking-tight text-3xl font-semibold">{value}</p>{sub && <p className="mt-0.5 text-xs text-muted">{sub}</p>}</Card>
);

export default function Dashboard() {
  const { config } = useSession();
  const [range, setRange] = useState(30);
  const to = config?.today ?? "";
  const { data, error } = useLoad(() => api<Overview>(`/admin/analytics?from=${addDays(to, -(range - 1))}&to=${to}`), `${to}:${range}`);
  if (!config) return <Loading />;
  const max = Math.max(1, ...(data?.per_day ?? []).map((d) => d.orders));
  return (
    <div className="space-y-6">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <h1 className="text-3xl font-semibold">Dashboard</h1>
        <div className="flex gap-2" role="group" aria-label="Range">
          {[7, 30, 90].map((r) => <Button key={r} size="sm" variant={range === r ? "primary" : "ghost"} onClick={() => setRange(r)}>Last {r} days</Button>)}
        </div>
      </div>
      <ErrorNote message={error} />
      {!data ? <Loading /> : (
        <>
          <div className="grid grid-cols-2 gap-3 lg:grid-cols-5">
            <Kpi label="Meal days delivered or booked" value={String(data.orders)} />
            <Kpi label="Revenue" value={money(data.revenue_cents)} />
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
            <h2 className="mb-3 text-lg font-semibold">What sells, and what comes back</h2>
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
