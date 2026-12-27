"use client";
import { usePayment } from "@/components/Payment";
import { Suspense, useState } from "react";
import { useSearchParams, useRouter } from "next/navigation";
import { api, placeOrder } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { money, longDay, sizeName, priceFor } from "@/lib/format";
import type { CustomerRow, MenuDay } from "@/lib/types";
import { Button, Card, ErrorNote, Loading, Field, inputCls } from "@/components/ui";

export default function Manual() {
  return (
    <Suspense>
      <Form />
    </Suspense>
  );
}
function Form() {
  const { method, picker } = usePayment();
  const router = useRouter();
  const params = useSearchParams();
  const [customer, setCustomer] = useState(params.get("customer") ?? "");
  const [date, setDate] = useState("");
  const [qty, setQty] = useState<Record<string, number>>({});
  const [dietary, setDietary] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const menu = useLoad(() => api<{ days: MenuDay[] }>("/menu"), "menu");
  const customers = useLoad(() => api<{ customers: CustomerRow[] }>("/admin/customers"), "customers");
  if (menu.error || customers.error) return <ErrorNote message={menu.error || customers.error} />;
  if (!menu.data || !customers.data) return <Loading />;
  const day = menu.data.days.find((d) => d.date === date);
  const items =
    day?.items.flatMap((i) =>
      (i.sizes.length ? i.sizes.map((z) => z.size) : [""]).map((size) => ({
        item_id: i.id,
        size,
        key: i.id + size,
        label: i.name + (size ? " · " + sizeName(size) : ""),
        price: priceFor(i, size),
      })),
    ) ?? [];
  const lines = items
    .filter((i) => qty[i.key] > 0)
    .map((i) => ({ item_id: i.item_id, size: i.size, qty: qty[i.key] }));
  async function place() {
    setBusy(true);
    setError(null);
    try {
      await placeOrder("/admin/customers/" + customer + "/orders", customer, {
        payment_method: method, dietary, days: [{ date, lines }],
      });
      router.push("/admin/queue?date=" + date);
    } catch (e) {
      setError((e as Error).message);
      setBusy(false);
    }
  }
  return (
    <form
      className="max-w-xl space-y-4"
      onSubmit={(e) => {
        e.preventDefault();
        void place();
      }}
    >
      <h1 className="text-2xl font-semibold">Add order manually</h1>
      <p>
        For agreed orders only. This overrides the cut-off and meal cap. Delivery and any outstanding fees
        still apply.
      </p>
      <Card className="space-y-4">
        <Field label="Customer" hint="Customers need a mobile number and saved delivery address.">
          <select
            required
            className={inputCls}
            value={customer}
            onChange={(e) => {
              setCustomer(e.target.value);
              setDietary("");
              setQty({});
            }}
          >
            <option value="">Choose a customer</option>
            {customers.data.customers.map((c) => (
              <option key={c.id} value={c.id}>
                {c.name} · {c.phone_masked} · {c.email_masked}
              </option>
            ))}
          </select>
        </Field>
        <Field label="Delivery day">
          <select
            required
            className={inputCls}
            value={date}
            onChange={(e) => {
              setDate(e.target.value);
              setQty({});
            }}
          >
            <option value="">Choose a day</option>
            {menu.data.days.map((d) => (
              <option key={d.date} value={d.date} disabled={d.reason === "paused" || d.reason === "closed_day"}>
                {longDay(d.date)} {d.open ? "" : " · " + d.reason?.replaceAll("_", " ")}
              </option>
            ))}
          </select>
        </Field>
        {items.map((i) => (
          <label key={i.key} className="flex items-center justify-between gap-3">
            {i.label} · {money(i.price)}
            <input
              type="number"
              min={0}
              max={20}
              className="w-20 rounded-md border border-line p-2"
              value={qty[i.key] ?? ""}
              placeholder="0"
              onChange={(e) => setQty({ ...qty, [i.key]: Number(e.target.value) })}
            />
          </label>
        ))}
        <Field label="Allergies or dietary requirements">
          <textarea
            maxLength={500}
            className={inputCls}
            value={dietary}
            onChange={(e) => setDietary(e.target.value)}
          />
        </Field>
        {picker}
        <ErrorNote message={error} />
        <Button disabled={busy || !lines.length || !customer} type="submit">
          Place {method === "payid" ? "PayID" : "cash"} order · {money(items.reduce((n, i) => n + i.price * (qty[i.key] || 0), 0))} plus fees
        </Button>
      </Card>
    </form>
  );
}
