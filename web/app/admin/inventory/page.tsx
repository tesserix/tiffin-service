"use client";
import { useDecision } from "@/components/Decision";
import { Select } from "@/components/Select";
import { DatePicker } from "@/components/DatePicker";
import { useRef, useState, type FormEvent } from "react";
import { useSession } from "@/components/session";
import { Button, Card, ErrorNote, Field, inputCls, Loading } from "@/components/ui";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { useOrderUpdates } from "@/lib/useOrderUpdates";

type Stock = { label: string; unit: string; milli: number };
type Entry = Stock & { id: string; day: string; author: string; kind: string; cents: number; note: string; reason?: string; voided_by?: string; created_at: string; voided_at?: string };
type Report = { sales: number; deliveries: number; fees: number; costs: number; purchases: number; profit: number; stock: Stock[]; entries: Entry[] };
const kinds: Record<string, string> = { purchase: "Buy stock", use: "Use stock", waste: "Waste", expense: "Other expense" };
const quantity = (s: Stock) => (s.milli / 1000).toLocaleString("en-AU") + " " + s.unit;

export default function Inventory() {
  const { config } = useSession();
  return config ? <Ledger today={config.today} zone={config.timezone} /> : <Loading />;
}

function Ledger({ today, zone }: { today: string; zone: string }) {
  const decide = useDecision();
  const [date, setDate] = useState(today);
  const [span, setSpan] = useState(10);
  const [unit, setUnit] = useState("kg");
  const [kind, setKind] = useState("purchase");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const retry = useRef({ key: "", id: "" });
  const period = date.slice(0, span);
  const ledger = useLoad(async () => ({ period, report: await api<Report>("/admin/inventory?period=" + period) }), period);
  const live = useOrderUpdates("staff", true, ledger.reload);
  const report = ledger.data?.period === period ? ledger.data.report : null;
  const stock = kind !== "expense";
  const paid = kind === "purchase" || !stock;
  const stamp = (value: string) => new Date(value).toLocaleString("en-AU", { timeZone: zone });

  async function save(body: object, form?: HTMLFormElement) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api("/admin/inventory", { body });
      retry.current = { key: "", id: "" };
      form?.reset();
      if (form) setUnit("kg");
      setNotice(form ? "Entry saved" : "Entry voided and retained for audit");
      ledger.reload();
    } catch (e) {
      setError((e as Error).message);
    } finally { setBusy(false); }
  }

  function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    const form = event.currentTarget;
    const values = new FormData(form);
    const entry = {
      day: date, kind, label: values.get("label"), note: values.get("note"),
      unit: stock ? unit : "", milli: stock ? Math.round(Number(values.get("quantity")) * 1000) : 0,
      cents: paid ? Math.round(Number(values.get("amount")) * 100) : 0,
    };
    const key = JSON.stringify(entry);
    if (retry.current.key !== key) retry.current = { key, id: crypto.randomUUID() };
    void save({ ...entry, id: retry.current.id }, form);
  }

  return <div className="space-y-5">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div><h1 className="text-2xl font-semibold">Inventory &amp; P&amp;L</h1><p className="text-sm text-muted">{zone} · {live ? "Live updates" : "Auto-refresh"}</p></div>
      <DatePicker label="Reporting and entry date" min="2000-01-01" max={today} value={date} onChange={setDate} />
    </div>
    <div className="flex flex-wrap items-center gap-2">
      {[[10, "Day"], [7, "Month"], [4, "Year"]].map(([n, title]) => <Button key={n} size="sm" aria-pressed={span === n} variant={span === n ? "primary" : "ghost"} onClick={() => setSpan(Number(n))}>{title}</Button>)}
      <strong className="ml-auto">{period}</strong>
    </div>
    <ErrorNote message={ledger.error || error} />
    {notice && <p role="status" className="text-sm text-brand">{notice}</p>}
    {!report && !ledger.error && <Loading />}
    {report && <>
      <div className="grid gap-3 sm:grid-cols-3">
        <Card><p className="text-sm text-muted">Delivered sales</p><strong className="text-xl">{money(report.sales)}</strong><p className="text-xs">{report.deliveries} deliveries including {money(report.fees)} in fees</p></Card>
        <Card><p className="text-sm text-muted">Expenses</p><strong className="text-xl">{money(report.costs)}</strong><p className="text-xs">{money(report.purchases)} stock · {money(report.costs - report.purchases)} other</p></Card>
        <Card className={report.profit < 0 ? "bg-amber-50" : "bg-leaf-soft"}><p className="text-sm">Operating {report.profit < 0 ? "loss" : "profit"}</p><strong className="text-xl">{money(report.profit)}</strong></Card>
      </div>
      <p className="text-sm text-muted">Estimate based on delivered orders and recorded expenses. Purchases count on the entry date. Usage and waste reduce stock only. Excludes cancellation fees, unpaid bookings and unrecorded costs.</p>
    </>}
    <div className="grid gap-4 lg:grid-cols-[3fr_2fr]">
      <Card>
        <h2 className="mb-3 font-semibold">New entry · {date}</h2>
        <form className="space-y-3" onSubmit={submit}>
          <Field label="Activity"><Select label="Activity" value={kind} onChange={setKind} options={Object.entries(kinds).map(([value, label]) => ({ value, label }))} /></Field>
          <Field label={stock ? "Ingredient or supply" : "Expense category"}><input name="label" className={inputCls} required list={stock ? "products" : undefined} maxLength={100} placeholder={stock ? "Basmati rice" : "Packaging, wages or fuel"} /></Field>
          <datalist id="products">{report?.stock.map(s => <option value={s.label} key={s.label}>{s.unit}</option>)}</datalist>
          {stock && <div className="grid grid-cols-2 gap-3">
            <Field label="Quantity"><input type="number" name="quantity" step="0.001" min="0.001" max="1000000" required className={inputCls} /></Field>
            <Field label="Unit"><Select label="Unit" value={unit} onChange={setUnit} options={["kg", "L", "each"].map(value => ({ value, label: value }))} /></Field>
          </div>}
          {paid && <Field label="Total paid (AUD)"><input name="amount" className={inputCls} required type="number" min="0.01" max="1000000" step="0.01" /></Field>}
          <Field label="Supplier, receipt number or notes"><input className={inputCls} name="note" maxLength={400} /></Field>
          <Button disabled={busy}>{busy ? "Saving…" : "Save entry"}</Button>
        </form>
      </Card>
      <Card>
        <h2 className="font-semibold">Stock at period end</h2>
        {report?.stock.length === 0 && <p className="mt-2 text-sm text-muted">Record a purchase to start tracking stock.</p>}
        {report?.stock.map(s => <div key={s.label} className="flex justify-between gap-2 border-b border-line py-3 text-sm"><span className="break-all">{s.label}</span><strong className="whitespace-nowrap">{quantity(s)}</strong></div>)}
      </Card>
    </div>
    <Card>
      <h2 className="font-semibold">Entry history · {period}</h2>
      {report?.entries.length === 0 && <p className="mt-2 text-sm text-muted">No entries for this period.</p>}
      {report?.entries.map(e => <div key={e.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-line py-3 text-sm">
        <div className="min-w-0 break-words">
          <p className={e.reason ? "line-through" : "font-semibold"}>{e.day} · {kinds[e.kind]} · {e.label} {e.unit && quantity(e)} {e.cents > 0 && money(e.cents)}</p>
          <p className="text-muted">{e.author} · {stamp(e.created_at)} · {e.note}</p>
          {e.reason && <p>Voided by {e.voided_by} · {e.voided_at && stamp(e.voided_at)} · {e.reason}</p>}
        </div>
        {!e.reason && <Button size="sm" disabled={busy} variant="ghost" onClick={async () => {
          const note = await decide({ title: "Void entry?", message: "Explain why you are voiding " + e.label + ". The original will remain in the audit history.", reason: true, danger: true, action: "Void entry" });
          if (note?.trim()) void save({ id: e.id, kind: "void", note });
        }}>Void</Button>}
      </div>)}
    </Card>
  </div>;
}
