"use client";
import { useRef, useState, type FormEvent } from "react";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { allocate, centsOf, repayments, type Balance, type Settlement, type Shares, type SplitDraft, type Transfer } from "@/lib/splits";
import { Select, type Option } from "./Select";
import { SplitEditor } from "./SplitEditor";
import { Button, Card, ErrorNote, Field, Modal, inputCls } from "./ui";

export type SharedEntry = {
  id: string; label: string; cents: number; payer_id: string | null;
  shares: Shares | null; revision: number | null; reason?: string;
};

type Props = {
  period: string;
  entries: SharedEntry[];
  balances: Balance[];
  settlements: Settlement[];
  names: Map<string, string>;
  onSaved: () => void;
  zone: string;
};

export function ExpenseBalances({ period, entries, balances, settlements, names, onSaved, zone }: Props) {
  const [transfer, setTransfer] = useState<Transfer | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const retry = useRef({ key: "", id: "" });
  const totals = new Map<string, { paid: number; share: number }>();
  function person(id: string) {
    const row = totals.get(id) ?? { paid: 0, share: 0 };
    totals.set(id, row);
    return row;
  }
  let unknown = 0;
  for (const e of entries) {
    if (e.reason || !e.cents) continue;
    if (!e.payer_id) { unknown += e.cents; continue; }
    person(e.payer_id).paid += e.cents;
    for (const [id, cents] of Object.entries(e.shares ?? {})) person(id).share += cents;
  }
  const ranked = Array.from(totals).sort((a, b) => b[1].paid - a[1].paid);
  const transfers = repayments(balances);
  const name = (id: string) => names.get(id) ?? "Member " + id.slice(-6);

  async function record(event: FormEvent<HTMLFormElement>) {
    event.preventDefault();
    if (!transfer || busy) return;
    const cents = centsOf(String(new FormData(event.currentTarget).get("amount")));
    if (!cents || cents > transfer.cents) return setError("Check the amount repaid.");
    const body = { ...transfer, cents, kind: "settle" };
    const key = JSON.stringify(body);
    if (retry.current.key !== key) retry.current = { key, id: crypto.randomUUID() };
    setBusy(true);
    setError("");
    try {
      await api("/admin/inventory", { body: { ...body, id: retry.current.id } });
      retry.current = { key: "", id: "" };
      setTransfer(null);
      setNotice("Recorded a repayment of " + money(cents) + ".");
      onSaved();
    } catch (e) {
      setError((e as Error).message);
    } finally { setBusy(false); }
  }

  return <div className="grid gap-4 lg:grid-cols-2">
    <Card>
      <h2 className="font-semibold">Spending by person · {period}</h2>
      <p className="mt-1 text-xs text-muted">Highest paid first. Unsplit costs stay with the payer.</p>
      {ranked.length > 0 && <table className="mt-3 w-full text-right text-sm tabular-nums">
        <thead><tr><th className="text-left">Person</th><th>Paid</th><th>Share</th></tr></thead>
        <tbody>{ranked.map(([id, row]) => <tr className="border-t border-line" key={id}>
          <th scope="row" className="max-w-32 break-words py-3 pr-2 text-left font-medium">{name(id)}</th>
          <td className="px-1 font-semibold">{money(row.paid)}</td><td>{money(row.share)}</td>
        </tr>)}</tbody>
      </table>}
      {unknown > 0 && <p className="mt-3 text-sm text-muted">{money(unknown)} has no payer. Choose “Split” in history to assign it.</p>}
      {!unknown && !ranked.length && <p className="mt-3 text-sm text-muted">No spending this period.</p>}
    </Card>
    <Card>
      <h2 className="font-semibold">Settle up · All dates</h2>
      <p className="mt-1 text-xs text-muted">Suggested repayments include past expenses and payments.</p>
      {transfers.length === 0 && <p className="mt-3 text-sm text-leaf">No outstanding balances.</p>}
      {transfers.map(t => <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line py-3 text-sm" key={t.from + t.to}>
        <p className="min-w-0 flex-1 basis-44 break-words">{name(t.from)} owes {name(t.to)} <strong>{money(t.cents)}</strong></p>
        <Button variant="soft" size="sm" onClick={() => { setError(""); setNotice(""); setTransfer(t); }}>Record payment</Button>
      </div>)}
      {notice && <p role="status" className="mt-2 text-sm text-brand">{notice}</p>}
      {balances.length > 0 && <details className="mt-3 text-sm">
        <summary className="cursor-pointer font-medium">Balances by person</summary>
        {balances.map(b => <div key={b.id} className="flex flex-wrap justify-between gap-2 py-2">
          <span className="min-w-0 break-words">{name(b.id)}</span>
          <strong>{b.balance ? (b.balance > 0 ? "Gets back " : "Owes ") + money(Math.abs(b.balance)) : "Settled"}</strong>
        </div>)}
      </details>}
      {settlements.length > 0 && <details className="mt-3 text-sm">
        <summary className="cursor-pointer font-medium">Recent repayments</summary>
        {settlements.map(s => <p key={s.id} className="break-words py-2">
          {new Date(s.created_at).toLocaleDateString("en-AU", { timeZone: zone })} · {name(s.sender)} paid {name(s.recipient)} {money(s.cents)}
        </p>)}
      </details>}
      {transfer && <Modal open title="Record a repayment" onClose={() => { if (!busy) setTransfer(null); }}>
        <form className="space-y-4" onSubmit={record}>
          <p className="text-sm">{name(transfer.from)} paid {name(transfer.to)}. Only record money already sent. This won’t transfer funds or affect profit.</p>
          <Field label="Amount repaid (AUD)"><input className={inputCls} name="amount" type="number" inputMode="decimal"
            min="0.01" max={transfer.cents / 100} step="0.01" required defaultValue={(transfer.cents / 100).toFixed(2)} /></Field>
          <ErrorNote message={error} />
          <Button disabled={busy}>{busy ? "Recording…" : "Confirm repayment"}</Button>
        </form>
      </Modal>}
    </Card>
  </div>;
}

type EditorProps = { entry: SharedEntry; options: Option[]; onClose: () => void; onSaved: () => void };

export function EditSplit({ entry, options, onClose, onSaved }: EditorProps) {
  const [payer, setPayer] = useState(entry.payer_id ?? "");
  const [draft, setDraft] = useState<SplitDraft>(() => {
    const parts = Object.entries(entry.shares ?? {});
    return {
      people: parts.map(([id]) => id),
      amounts: Object.fromEntries(parts.map(([id, cents]) => [id, (cents / 100).toFixed(2)])),
      mode: parts.length > 1 ? "amount" : "equal",
    };
  });
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const shares = allocate(entry.cents, draft.people, draft.mode, draft.amounts);

  async function save() {
    if (!shares || !payer || busy) return;
    setBusy(true);
    setError("");
    try {
      await api("/admin/inventory", { body: { id: entry.id, kind: "split", revision: entry.revision ?? 0, payer_id: payer, shares } });
      onSaved();
    } catch (e) {
      setError((e as Error).message);
    } finally { setBusy(false); }
  }

  return <Modal open title="Split expense" onClose={() => { if (!busy) onClose(); }}>
    <fieldset disabled={busy} className="min-w-0 space-y-4">
      <p className="break-words font-medium">{entry.label} · {money(entry.cents)}</p>
      {entry.payer_id ? <p className="text-sm">Paid by {options.find(o => o.value === payer)?.label}</p> :
        <Field label="Paid by"><Select label="Paid by" value={payer} options={options} onChange={id => {
          setPayer(id);
          if (!draft.people.length) setDraft({ ...draft, people: [id] });
        }} /></Field>}
      <SplitEditor total={entry.cents} draft={draft} onChange={setDraft} options={options} />
      <ErrorNote message={error} />
      <Button disabled={busy || !payer || !shares} onClick={save}>{busy ? "Saving…" : "Save split"}</Button>
    </fieldset>
  </Modal>;
}
