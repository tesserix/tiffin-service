"use client";
import { useState } from "react";
import Link from "next/link";
import { api } from "@/lib/api";
import type { Balance } from "@/lib/splits";
import { money } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import { DatePicker } from "./DatePicker";
import { type Expense, ExpenseForm, quantity } from "./ExpenseForm";
import { useSession } from "./session";
import { Button, Card, Chip, ErrorNote, Loading } from "./ui";

export default function MyExpenses() {
  const { ready, user, config } = useSession();
  if (!ready) return <Loading />;
  if (!user) return <Link className="block p-8 text-center underline" href="/login?next=/expenses">Sign in to submit an expense</Link>;
  return config ? <PersonalExpenses key={user.id} today={config.today} name={user.name || "you"} /> : <Loading />;
}

function PersonalExpenses({ today, name }: { today: string; name: string }) {
  const [day, setDay] = useState(today);
  const history = useLoad(() => api<{ balance: Omit<Balance, "id"> | null; expenses: (Expense & { status: string })[] }>("/me/expenses"), "");
  const summary = history.data?.balance;
  return <div className="mx-auto max-w-xl space-y-5 px-3 py-6">
    <div>
      <h1 className="text-2xl font-semibold">My expenses</h1>
      <p className="mt-1 text-sm text-muted">Submit kitchen purchases paid for by {name}. The owner reviews each expense before it counts toward costs or stock.</p>
    </div>
    {summary && <Card>
      <h2 className="text-sm text-muted">Your balance · All dates</h2>
      <strong className="text-xl">{summary.balance ? (summary.balance > 0 ? "You get back " : "You owe ") + money(Math.abs(summary.balance)) : "Settled up"}</strong>
      <p className="mt-2 text-sm">You paid {money(summary.paid)} · Your share {money(summary.share)}</p>
      <p className="text-xs text-muted">Includes repayments recorded by the owner.</p>
    </Card>}
    <Card>
      <div className="mb-4 flex flex-wrap items-center justify-between gap-2">
        <h2 className="font-semibold">Purchase date</h2>
        <DatePicker label="Purchase date" min="2000-01-01" max={today} value={day} onChange={setDay} />
      </div>
      <ExpenseForm day={day} onSaved={history.reload} />
    </Card>
    <Card>
      <div className="flex items-center justify-between gap-2"><h2 className="font-semibold">Recent submissions</h2>
        <Button variant="ghost" size="sm" onClick={history.reload}>Refresh</Button></div>
      <ErrorNote message={history.error} />
      {!history.data && !history.error && <Loading />}
      {history.data?.expenses.length === 0 && <p className="mt-3 text-sm text-muted">Your submissions will appear here.</p>}
      {history.data?.expenses.map(e => <div key={e.id} className="flex flex-wrap items-center justify-between gap-2 border-b border-line py-3 text-sm">
        <div className="min-w-0 break-words"><strong>{e.label} · {money(e.cents)}</strong>
          <p className="text-muted">{e.day}{e.unit && " · " + quantity(e)}{e.note && " · " + e.note}</p></div>
        <Chip tone={e.status === "approved" ? "good" : e.status === "pending" ? "warn" : "neutral"}>{e.status}</Chip>
      </div>)}
    </Card>
  </div>;
}
