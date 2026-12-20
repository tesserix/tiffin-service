"use client";
import { useEffect, useState } from "react";
import { api } from "@/lib/api";
import { addDays, longDay, money, statusLabel, timeAt } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { DayContact, DeliveryRun, Stop } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, Chip, ErrorNote, Loading, statusTone } from "@/components/ui";

const next: Record<string, string> = { placed: "accepted", accepted: "preparing", preparing: "ready", ready: "out_for_delivery", out_for_delivery: "delivered" };
const verb: Record<string, string> = { accepted: "Accept", preparing: "Start cooking", ready: "Mark ready", out_for_delivery: "Out for delivery", delivered: "Mark delivered" };

export default function Deliveries() {
  const { config } = useSession();
  const [date, setDate] = useState<string | null>(null);
  const day = date ?? config?.today ?? "";
  const [msg, setMsg] = useState<string | null>(null);
  const [revealed, setRevealed] = useState<Record<string, DayContact>>({});
  const run = useLoad(() => api<DeliveryRun>(`/admin/deliveries?date=${day}`), day);
  const { reload } = run;
  useEffect(() => {
    if (!day) return;
    const t = setInterval(reload, 20000);
    return () => clearInterval(t);
  }, [day, reload]);
  if (!config) return <Loading />;

  const act = async (fn: () => Promise<unknown>) => {
    setMsg(null);
    try {
      await fn();
      reload();
    } catch (e) {
      setMsg((e as Error).message);
    }
  };
  const reveal = (id: string) => act(async () => {
    const c = await api<DayContact>(`/admin/queue/${id}/contact`, { body: {} });
    setRevealed((r) => ({ ...r, [id]: c }));
  });
  const r = run.data;
  const ready = r?.stops.filter((s) => s.status === "ready").length ?? 0;
  const tz = config.timezone;

  const row = (s: Stop, done: boolean) => (
    <tr key={s.id} className="border-t border-line align-top">
      <td className="w-10 py-3 pr-2 text-center font-semibold tabular-nums">{done ? "" : s.seq}</td>
      <td className="py-3 pr-4">
        <p className="font-medium">{s.customer_name || "Customer"} <span className="font-normal text-muted">· {revealed[s.id] ? <a className="underline" href={`tel:${revealed[s.id].phone}`}>{revealed[s.id].phone}</a> : s.phone_masked}</span></p>
        {revealed[s.id] ? (
          <p className="text-sm">{revealed[s.id].address}{revealed[s.id].instructions && <span className="text-muted"> · Note: {revealed[s.id].instructions}</span>}</p>
        ) : (
          <p className="text-sm text-muted">{s.area}{s.has_notes && " · has delivery notes"} · <button type="button" className="font-medium text-ink underline" onClick={() => reveal(s.id)}>Show address</button></p>
        )}
        <p className="mt-0.5 text-sm text-muted">{s.lines?.map((l) => `${l.qty}× ${l.name}`).join(", ")}</p>
      </td>
      <td className="hidden py-3 pr-4 text-sm tabular-nums md:table-cell">
        {done ? "" : s.located ? <>{s.leg_km.toFixed(1)} km<span className="block text-muted">{s.cum_km.toFixed(1)} km total</span></> : <span className="text-muted">No location</span>}
      </td>
      <td className="hidden py-3 pr-4 text-sm tabular-nums sm:table-cell">{done ? "" : <>{timeAt(s.eta_at, tz)}{s.late && <span className="block text-chili">After window</span>}</>}</td>
      <td className="py-3 pr-4 text-sm">{s.collect_cents > 0 ? `${money(s.collect_cents)} cash` : "Paid"}</td>
      <td className="py-3 text-right"><span className="inline-flex flex-col items-end gap-1.5">
        <Chip tone={statusTone(s.status)}>{statusLabel[s.status]}</Chip>
        {!done && next[s.status] && <Button size="sm" variant={s.status === "out_for_delivery" ? "primary" : "ghost"} onClick={() => act(() => api(`/admin/queue/${s.id}/status`, { body: { status: next[s.status] } }))}>{verb[next[s.status]]}</Button>}
      </span></td>
    </tr>
  );

  return (
    <div className="space-y-5">
      <div className="flex flex-wrap items-center justify-between gap-3">
        <div><h1 className="text-xl font-semibold">Deliveries</h1><p className="text-sm text-muted">{longDay(day)}</p></div>
        <div className="flex items-center gap-2">
          <Button size="sm" variant="ghost" aria-label="Previous day" onClick={() => setDate(addDays(day, -1))}>←</Button>
          <input type="date" value={day} onChange={(e) => e.target.value && setDate(e.target.value)} className="rounded-md border border-line bg-white px-3 py-1.5 text-sm" aria-label="Day" />
          <Button size="sm" variant="ghost" aria-label="Next day" onClick={() => setDate(addDays(day, 1))}>→</Button>
          <Button size="sm" variant="soft" onClick={() => setDate(config.today)}>Today</Button>
        </div>
      </div>
      <ErrorNote message={run.error ?? msg} />
      {!r ? <Loading /> : (
        <>
          <div className="grid grid-cols-2 gap-3 md:grid-cols-4">
            {[["To deliver", String(r.stops.length)], ["Delivered", String(r.done.length)], ["Route distance", `${r.total_km.toFixed(1)} km`], ["Cash to collect", money(r.remaining_cash_cents)]].map(([k, v]) => (
              <Card key={k}><p className="text-xs font-medium uppercase tracking-wide text-muted">{k}</p><p className="mt-1 text-xl font-semibold tabular-nums">{v}</p></Card>
            ))}
          </div>
          <Card className="p-0">
            <div className="flex flex-wrap items-center justify-between gap-2 border-b border-line px-4 py-3">
              <p className="text-sm text-muted">Planned from the kitchen, nearest first, to keep total driving to a minimum. Arrival times assume 30 km/h plus 4 minutes a stop.</p>
              <Button size="sm" disabled={ready === 0} onClick={() => act(() => api("/admin/deliveries/start", { body: { date: day } }))}>Start run{ready > 0 ? ` (${ready} ready)` : ""}</Button>
            </div>
            {r.stops.length === 0 ? <p className="px-4 py-6 text-sm text-muted">Nothing left to deliver for this day.</p> : (
              <table className="w-full px-4 text-left">
                <thead className="text-xs uppercase tracking-wide text-muted"><tr><th className="px-2 py-2 text-center font-medium">#</th><th className="py-2 font-medium">Customer</th><th className="hidden py-2 font-medium md:table-cell">Distance</th><th className="hidden py-2 font-medium sm:table-cell">Arrive</th><th className="py-2 font-medium">Payment</th><th className="py-2 pr-4 text-right font-medium">Status</th></tr></thead>
                <tbody>{r.stops.map((s) => row(s, false))}</tbody>
              </table>
            )}
          </Card>
          {r.done.length > 0 && (
            <Card className="p-0">
              <h2 className="border-b border-line px-4 py-3 text-sm font-semibold">Delivered ({r.done.length}) · {money(r.collected_cents)} collected</h2>
              <table className="w-full text-left"><tbody>{r.done.map((s) => row(s, true))}</tbody></table>
            </Card>
          )}
        </>
      )}
    </div>
  );
}
