"use client";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { useState } from "react";
import type { CustomerContact, CustomerRow } from "@/lib/types";
import { Button, Card, Chip, ErrorNote, Loading, Modal } from "@/components/ui";

export default function Customers() {
  const { data, error } = useLoad(() => api<{ customers: CustomerRow[] }>("/admin/customers"), "customers");
  const [shown, setShown] = useState<CustomerContact | null>(null);
  const [err, setErr] = useState<string | null>(null);
  const show = async (id: string) => {
    try {
      setShown(await api<CustomerContact>(`/admin/customers/${id}/contact`, { body: {} }));
    } catch (e) {
      setErr((e as Error).message);
    }
  };
  if (!data) return <Loading />;
  return (
    <div className="space-y-5">
      <div><h1 className="text-3xl font-semibold">Customers</h1><p className="mt-1 text-muted">Who orders, how often, what they have cancelled, and what they owe.</p></div>
      <ErrorNote message={error ?? err} />
      <Card className="overflow-x-auto p-0">
        <table className="w-full min-w-[44rem] text-left text-[15px]">
          <thead className="border-b border-line bg-cream/60 text-sm text-muted"><tr>{["Customer", "Meal days", "Cancelled", "Spent", "Owes", "Last order", ""].map((h) => <th key={h} className="px-4 py-2.5 font-medium">{h}</th>)}</tr></thead>
          <tbody className="divide-y divide-line">
            {data.customers.map((c) => (
              <tr key={c.id}>
                <td className="px-4 py-3"><span className="font-medium">{c.name || "—"}</span><span className="block text-sm text-muted">{c.email_masked}{c.phone_masked && ` · ${c.phone_masked}`}</span></td>
                <td className="px-4">{c.orders}{c.orders >= 5 && <span className="ml-2"><Chip tone="good">Regular</Chip></span>}</td>
                <td className="px-4">{c.cancelled > 0 ? <Chip tone={c.cancelled >= 3 ? "bad" : "warn"}>{c.cancelled}</Chip> : "0"}</td>
                <td className="px-4 tabular-nums">{money(c.spent_cents)}</td>
                <td className="px-4 tabular-nums">{c.owed_cents ? <span className="text-chili">{money(c.owed_cents)}</span> : "—"}</td>
                <td className="px-4 text-muted">{c.last_order ? new Date(c.last_order).toLocaleDateString("en-AU", { day: "numeric", month: "short" }) : "Never"}</td>
                <td className="px-4"><Button size="sm" variant="ghost" onClick={() => show(c.id)}>Show contact</Button></td>
              </tr>
            ))}
          </tbody>
        </table>
        {data.customers.length === 0 && <p className="p-6 text-muted">No customers yet.</p>}
      </Card>
      <Modal open={!!shown} onClose={() => setShown(null)} title={shown?.name || "Customer"}>
        {shown && (
          <div className="space-y-1 text-[15px]">
            <p>{shown.email}</p><p>{shown.phone || "No phone"}</p><p>{shown.address || "No address"}</p>
            <p className="pt-2 text-xs text-muted">Each time you open this, it is recorded in the access log.</p>
            <div className="pt-3 text-right"><Button onClick={() => setShown(null)}>Close</Button></div>
          </div>
        )}
      </Modal>
    </div>
  );
}
