"use client";
import { EditSplit, ExpenseBalances, type SharedEntry } from "@/components/ExpenseBalances";
import type { Balance, Settlement } from "@/lib/splits";
import { useDecision } from "@/components/Decision";
import { Select } from "@/components/Select";
import { DatePicker } from "@/components/DatePicker";
import { useState } from "react";
import { ExpenseForm, activities, quantity, type Expense, type Stock } from "@/components/ExpenseForm";
import { useSession } from "@/components/session";
import { Button, Card, ErrorNote, Loading } from "@/components/ui";
import { api } from "@/lib/api";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { useOrderUpdates } from "@/lib/useOrderUpdates";

type Entry = Expense & SharedEntry & { author: string; payer: string | null; voided_by?: string; created_at: string; voided_at?: string };
type Payer = { id: string; name: string; role: string; ref: string };
type Request = Expense & { payer: string; role: string; ref: string };
type Report = {
  sales: number; deliveries: number; fees: number; costs: number; purchases: number; profit: number;
  stock: Stock[]; entries: Entry[]; balances: Balance[]; settlements: Settlement[];
};

export default function Inventory() {
  const { config, user } = useSession();
  return config && user ? <Ledger key={user.id} userID={user.id} today={config.today} zone={config.timezone} /> : <Loading />;
}

function Ledger({ userID, today, zone }: { userID: string; today: string; zone: string }) {
  const decide = useDecision();
  const [date, setDate] = useState(today);
  const [span, setSpan] = useState(10);
  const [editing, setEditing] = useState<Entry | null>(null);
  const [filter, setFilter] = useState("");
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const period = date.slice(0, span);
  const ledger = useLoad(async () => ({ period, report: await api<Report>("/admin/inventory?period=" + period) }), period);
  const inbox = useLoad(() => api<{ payers: Payer[]; pending: Request[] }>("/admin/expenses"), "");
  function refresh() {
    ledger.reload();
    inbox.reload();
  }
  const live = useOrderUpdates("staff", true, refresh);
  const report = ledger.data?.period === period ? ledger.data.report : null;
  const payers = (inbox.data?.payers ?? []).map(p => ({
    value: p.id, label: p.name + (p.ref ? " · " + p.ref : "") + (p.id === userID ? " (you)" : ""), hint: p.role,
  }));
  const payerNames = new Map(payers.map(p => [p.value, p.label + " · " + p.hint]));
  const entries = report?.entries.filter(e => !filter || e.payer_id === filter);
  const filteredSpend = entries?.reduce((sum, e) => sum + (e.reason ? 0 : e.cents), 0);
  const stamp = (value: string) => new Date(value).toLocaleString("en-AU", { timeZone: zone });

  async function save(body: object, message: string) {
    if (busy) return;
    setBusy(true);
    setError("");
    setNotice("");
    try {
      await api("/admin/inventory", { body });
      setNotice(message);
      refresh();
    } catch (e) {
      setError((e as Error).message);
    } finally { setBusy(false); }
  }

  async function review(e: Request, approve: boolean) {
    const action = approve ? "Approve" : "Decline";
    const confirmed = await decide({
      title: action + " expense?",
      message: e.payer + " paid " + money(e.cents) + " for " + e.label + " on " + e.day + ". " +
        (approve ? "This will update costs" + (e.unit ? " and stock." : ".") : "This will leave costs and stock unchanged."),
      action, danger: !approve,
    });
    if (confirmed) void save({ id: e.id, kind: approve ? "approve" : "decline" },
      approve ? "Expense posted for " + e.day : "Expense declined");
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
    <ErrorNote message={ledger.error} />
    {!report && !ledger.error && <Loading />}
    {report && <>
      <div className="grid gap-3 sm:grid-cols-3">
        <Card><p className="text-sm text-muted">Delivered sales</p><strong className="text-xl">{money(report.sales)}</strong><p className="text-xs">{report.deliveries} deliveries including {money(report.fees)} in fees</p></Card>
        <Card><p className="text-sm text-muted">Expenses</p><strong className="text-xl">{money(report.costs)}</strong><p className="text-xs">{money(report.purchases)} stock · {money(report.costs - report.purchases)} other</p></Card>
        <Card className={report.profit < 0 ? "bg-amber-50" : "bg-leaf-soft"}><p className="text-sm">Operating {report.profit < 0 ? "loss" : "profit"}</p><strong className="text-xl">{money(report.profit)}</strong></Card>
      </div>
      <p className="text-sm text-muted">Estimated profit uses delivered sales less recorded expenses. Stock use and waste only change quantities.</p>
    </>}
    <div className="grid gap-4 lg:grid-cols-[3fr_2fr]">
      <Card>
        <h2 className="mb-3 font-semibold">New entry · {date}</h2>
        {inbox.error && <p role="alert" className="mb-3 text-sm text-chili">Couldn’t refresh payers. <button className="underline" onClick={inbox.reload}>Retry</button></p>}
        <ExpenseForm day={date} onSaved={ledger.reload} owner={{ id: userID, payers, stock: report?.stock ?? [] }} />
      </Card>
      <Card>
        <h2 className="font-semibold">Stock at period end</h2>
        {report?.stock.length === 0 && <p className="mt-2 text-sm text-muted">Record a purchase to start tracking stock.</p>}
        {report?.stock.map(s => <div key={s.label} className="flex justify-between gap-2 border-b border-line py-3 text-sm"><span className="break-all">{s.label}</span><strong className="whitespace-nowrap">{quantity(s)}</strong></div>)}
      </Card>
    </div>
    {report && <ExpenseBalances entries={report.entries} balances={report.balances} settlements={report.settlements}
      period={period} zone={zone} names={payerNames} onSaved={ledger.reload} />}
    {editing && <EditSplit entry={editing} options={payers} onClose={() => setEditing(null)}
      onSaved={() => { setEditing(null); ledger.reload(); setNotice("Split saved"); }} />}
    <ErrorNote message={error} />
    {notice && <p role="status" className="text-sm text-brand">{notice}</p>}
    <Card>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">Needs review · All dates</h2>
        <Button variant="ghost" size="sm" onClick={refresh}>Refresh</Button>
      </div>
      <ErrorNote message={inbox.error} />
      {!inbox.data && !inbox.error && <Loading />}
      {inbox.data?.pending.length === 0 && <p className="mt-2 text-sm text-muted">No expenses waiting for review.</p>}
      {inbox.data?.pending.map(e => <div key={e.id} className="flex flex-wrap items-center justify-between gap-3 border-b border-line py-3 text-sm">
        <div className="min-w-0 break-words">
          <strong>{e.label} {e.unit && quantity(e)} · {money(e.cents)}</strong>
          <p>Paid by {e.payer} · {e.role}{e.ref && " · " + e.ref}</p>
          <p className="text-muted">{e.day}{e.note && " · " + e.note}</p>
        </div>
        <div className="flex gap-2">
          <Button disabled={busy} size="sm" variant="ghost" onClick={() => review(e, false)}>Decline</Button>
          <Button disabled={busy} size="sm" onClick={() => review(e, true)}>Approve</Button>
        </div>
      </div>)}
    </Card>
    <Card>
      <div className="flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">Entry history · {period}</h2>
        <Select className="sm:max-w-xs" label="Filter by payer" value={filter} onChange={setFilter}
          options={[{ value: "", label: "All payers" }, ...payers]} />
      </div>
      {filter && filteredSpend !== undefined && <p className="mt-2 text-sm">Paid this period <strong>{money(filteredSpend)}</strong></p>}
      {entries?.length === 0 && <p className="mt-2 text-sm text-muted">No matching entries for this period.</p>}
      {entries?.map(e => <div key={e.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-line py-3 text-sm">
        <div className="min-w-0 break-words">
          <p className={e.reason ? "line-through" : "font-semibold"}>{e.day} · {activities[e.kind]} · {e.label} {e.unit && quantity(e)} {e.cents > 0 && money(e.cents)}</p>
          {e.cents > 0 && <p>{e.payer_id ? "Paid by " + (payerNames.get(e.payer_id) || e.payer || "Unnamed") : "Payer not recorded"}</p>}
          {!!e.revision && e.shares && <p className="mt-1 text-sm text-leaf">
            {Object.entries(e.shares).map(([id, cents]) => (payerNames.get(id) ?? "Member " + id.slice(-6)) + " " + money(cents)).join(" · ")}
          </p>}
          <p className="text-muted">Recorded by {e.author} · {stamp(e.created_at)}{e.note && " · " + e.note}</p>
          {e.reason && <p>Voided by {e.voided_by} · {e.voided_at && stamp(e.voided_at)} · {e.reason}</p>}
        </div>
        {!e.reason && e.cents > 0 && <Button size="sm" disabled={busy || !payers.length} variant="soft" onClick={() => setEditing(e)}>
          {e.revision ? "Edit split" : "Split"}
        </Button>}
        {!e.reason && <Button size="sm" disabled={busy} variant="ghost" onClick={async () => {
          const note = await decide({ title: "Void entry?", message: "Explain why you are voiding " + e.label + ". The original will remain in the audit history.", reason: true, danger: true, action: "Void entry" });
          if (note?.trim()) void save({ id: e.id, kind: "void", note }, "Entry voided and retained for audit");
        }}>Void</Button>}
      </div>)}
    </Card>
  </div>;
}
