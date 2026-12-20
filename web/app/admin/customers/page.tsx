"use client";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { CustomerRow } from "@/lib/types";
import { Card, Chip, ErrorNote, Loading } from "@/components/ui";

export default function Customers() {
  const { data, error } = useLoad(() => api<{ customers: CustomerRow[] }>("/admin/customers"), "customers");
  if (!data) return <Loading />;
  return (
    <div className="space-y-5">
      <div><h1 className="text-3xl font-semibold">Customers</h1><p className="mt-1 text-muted">Who orders, how often, what they have cancelled, and what they owe.</p></div>
      <ErrorNote message={error} />
      <Card className="overflow-x-auto p-0">
        <table className="w-full min-w-[44rem] text-left text-[15px]">
          <thead className="border-b border-line bg-cream/60 text-sm text-muted"><tr>{["Customer", "Meal days", "Cancelled", "Spent", "Owes", "Last order"].map((h) => <th key={h} className="px-4 py-2.5 font-medium">{h}</th>)}</tr></thead>
          <tbody className="divide-y divide-line">
            {data.customers.map((c) => (
              <tr key={c.id}>
                <td className="px-4 py-3"><span className="font-medium">{c.name || "—"}</span><span className="block text-sm text-muted">{c.email}{c.phone && ` · ${c.phone}`}</span></td>
                <td className="px-4">{c.orders}{c.orders >= 5 && <span className="ml-2"><Chip tone="good">Regular</Chip></span>}</td>
                <td className="px-4">{c.cancelled > 0 ? <Chip tone={c.cancelled >= 3 ? "bad" : "warn"}>{c.cancelled}</Chip> : "0"}</td>
                <td className="px-4 tabular-nums">{money(c.spent_cents)}</td>
                <td className="px-4 tabular-nums">{c.owed_cents ? <span className="text-chili">{money(c.owed_cents)}</span> : "—"}</td>
                <td className="px-4 text-muted">{c.last_order ? new Date(c.last_order).toLocaleDateString("en-AU", { day: "numeric", month: "short" }) : "Never"}</td>
              </tr>
            ))}
          </tbody>
        </table>
        {data.customers.length === 0 && <p className="p-6 text-muted">No customers yet.</p>}
      </Card>
    </div>
  );
}
