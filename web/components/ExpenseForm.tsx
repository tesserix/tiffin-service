"use client";
import { useRef, useState, type FormEvent } from "react";
import { SplitEditor } from "./SplitEditor";
import { allocate, centsOf, type SplitDraft } from "@/lib/splits";
import { api } from "@/lib/api";
import { Select, type Option } from "./Select";
import { Button, ErrorNote, Field, inputCls } from "./ui";

export type Stock = { label: string; unit: string; milli: number };
export type Expense = Stock & { id: string; day: string; kind: keyof typeof activities; cents: number; note: string };
export const activities = { expense: "Expense", purchase: "Buy stock", use: "Use stock", waste: "Waste" };
export const quantity = (s: Stock) => (s.milli / 1000).toLocaleString("en-AU") + " " + s.unit;

type Props = {
  day: string;
  onSaved: () => void;
  owner?: { stock: Stock[]; payers: Option[]; id: string };
};

export function ExpenseForm({ day, onSaved, owner }: Props) {
  const [kind, setKind] = useState("expense");
  const [unit, setUnit] = useState("kg");
  const [payer, setPayer] = useState(owner?.id ?? "");
  const [amount, setAmount] = useState("");
  const [split, setSplit] = useState<SplitDraft | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const retry = useRef({ key: "", id: "" });
  const stock = kind !== "expense";
  const paid = kind === "purchase" || !stock;

  async function submit(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (busy) return;
    const form = event.currentTarget;
    const values = new FormData(form);
    const shares = paid && split ? allocate(centsOf(amount), split.people, split.mode, split.amounts) : undefined;
    if (shares === null) return setError("Assign the full amount before saving.");
    const entry = {
      shares,
      day, kind, label: String(values.get("label")).trim(), note: values.get("note"),
      unit: stock ? unit : "", milli: stock ? Math.round(Number(values.get("quantity")) * 1000) : 0,
      cents: paid ? centsOf(amount) : 0,
      payer_id: owner && paid ? payer : undefined,
    };
    setNotice("");
    if (!entry.label) return setError("Enter an item or expense.");
    const key = JSON.stringify(entry);
    if (retry.current.key !== key) retry.current = { key, id: crypto.randomUUID() };
    setBusy(true);
    setError("");
    try {
      await api(owner ? "/admin/inventory" : "/me/expenses", { body: { ...entry, id: retry.current.id } });
      retry.current = { key: "", id: "" };
      form.reset();
      setUnit("kg");
      setAmount("");
      setSplit(null);
      setPayer(owner?.id ?? "");
      setNotice(owner ? (paid ? "Expense saved" : "Stock updated") : "Submitted for owner review");
      onSaved();
    } catch (e) {
      setError((e as Error).message);
    } finally { setBusy(false); }
  }

  return <form onSubmit={submit}>
    <fieldset disabled={busy} className="min-w-0 space-y-3">
      <legend className="sr-only">Entry type</legend>
      <div className="flex flex-wrap gap-1 rounded-xl bg-cream p-1">
        {Object.entries(activities).slice(0, owner ? 4 : 2).map(([value, label]) =>
          <button type="button" key={value} aria-pressed={kind === value}
            className="min-h-11 flex-1 whitespace-nowrap rounded-lg px-3 text-sm font-medium text-muted hover:text-ink aria-pressed:bg-white aria-pressed:text-brand aria-pressed:shadow-sm"
            onClick={() => { setKind(value); setNotice(""); setError(""); }}>{label}</button>)}
      </div>
      <Field label={stock ? "Ingredient or supply" : "What did you buy?"}>
        <input name="label" className={inputCls} required list={stock && owner ? "products" : undefined}
          maxLength={100} placeholder={stock ? "Basmati rice" : "Packaging, fuel or another expense"}
          onChange={event => {
            const item = stock && owner?.stock.find(s => s.label.toLowerCase() === event.target.value.trim().toLowerCase());
            if (item) setUnit(item.unit);
          }} />
      </Field>
      {owner && <datalist id="products">{owner.stock.map(s => <option value={s.label} key={s.label}>{s.unit}</option>)}</datalist>}
      {stock && <div className="grid grid-cols-2 gap-3">
        <Field label="Quantity"><input type="number" name="quantity" step={unit === "each" ? 1 : 0.001} min={unit === "each" ? 1 : 0.001} max="1000000" required className={inputCls} /></Field>
        <Field label="Unit"><Select label="Unit" value={unit} onChange={setUnit} options={["kg", "L", "each"].map(value => ({ value, label: value }))} /></Field>
      </div>}
      {paid && <div className={owner ? "grid gap-3 sm:grid-cols-2" : ""}>
        <Field label="Total paid (AUD)"><input name="amount" value={amount} onChange={e => setAmount(e.target.value)} className={inputCls} required placeholder="0.00" inputMode="decimal" type="number" min="0.01" max="1000000" step="0.01" /></Field>
        {owner && <Field label="Paid by"><Select label="Paid by" value={payer} onChange={id => {
          if (split && split.people.length === 1 && split.people[0] === payer) {
            setSplit({ ...split, people: [id], amounts: { [id]: split.amounts[payer] ?? "" } });
          }
          setPayer(id);
        }} options={owner.payers} /></Field>}
      </div>}
      {owner && paid && <>
        <label className="flex min-h-10 items-center gap-2 text-sm font-medium">
          <input type="checkbox" className="size-5 accent-brand" checked={!!split}
            onChange={e => setSplit(e.target.checked ? { people: [payer], mode: "equal", amounts: {} } : null)} />
          Split this expense
        </label>
        {split && <SplitEditor total={centsOf(amount)} draft={split} options={owner.payers} onChange={setSplit} />}
      </>}
      <Field label="Note (optional)"><input className={inputCls} name="note" placeholder="Shop, receipt number or details" maxLength={400} /></Field>
      <ErrorNote message={error} />
      <Button type="submit" className="w-full sm:w-auto" disabled={busy || (paid && !!owner && !owner.payers.some(p => p.value === payer))}>
        {busy ? "Saving…" : !owner ? "Submit expense" : paid ? "Save expense" : "Update stock"}
      </Button>
      {notice && <p role="status" className="text-sm text-brand">{notice}</p>}
    </fieldset>
  </form>;
}
