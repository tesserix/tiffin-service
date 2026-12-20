"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { AvailabilityDay } from "@/lib/types";
import { Card, Chip, ErrorNote, Loading, inputCls } from "@/components/ui";

const reasonText: Record<string, string> = { paused: "Paused", closed_day: "Closed", cutoff: "Cut-off passed", sold_out: "Full" };

function Day({ d, onSaved, onError }: { d: AvailabilityDay; onSaved: () => void; onError: (m: string) => void }) {
  const [cap, setCap] = useState(d.max_meals?.toString() ?? "");
  const [note, setNote] = useState(d.note);
  const [noting, setNoting] = useState(d.note !== "");
  const save = async (patch: { closed?: boolean; cap?: string; note?: string }) => {
    const next = { closed: patch.closed ?? d.closed, cap: patch.cap ?? cap, note: patch.note ?? note };
    try {
      await api(`/admin/availability/${d.date}`, { method: "PUT", body: { closed: next.closed, note: next.note, max_meals: next.cap === "" ? null : Number(next.cap) } });
      onSaved();
    } catch (e) {
      onError((e as Error).message);
    }
  };
  const pct = d.max_meals ? Math.min(100, Math.round((d.booked / d.max_meals) * 100)) : 0;
  return (
    <li className="grid items-center gap-x-4 gap-y-2 px-4 py-3 sm:grid-cols-[8rem_7rem_1fr_5rem_5rem_4rem]">
      <span className="font-medium">{dayLabel(d.date)}</span>
      <span>{d.open ? <Chip tone="good">Open</Chip> : <Chip tone="warn">{reasonText[d.reason ?? ""] ?? "Closed"}</Chip>}</span>
      <div className="min-w-0">
        <div className="flex justify-between text-sm"><span className="tabular-nums">{d.booked} booked</span>{d.max_meals !== undefined && <span className="text-muted tabular-nums">of {d.max_meals}</span>}</div>
        {d.max_meals !== undefined && <div className="mt-1 h-1 rounded-full bg-cream" role="presentation"><div className="h-1 rounded-full bg-brand" style={{ width: `${pct}%` }} /></div>}
      </div>
      <input className={`${inputCls} py-1.5`} inputMode="numeric" placeholder="Limit" aria-label={`Meal limit for ${d.date}`} value={cap}
        onChange={(e) => setCap(e.target.value.replace(/\D/g, ""))} onBlur={() => cap !== (d.max_meals?.toString() ?? "") && save({ cap })} />
      <label className="flex items-center gap-2 text-sm sm:justify-end"><input type="checkbox" className="h-4 w-4 accent-[#1f4d3a]" checked={d.closed} onChange={(e) => save({ closed: e.target.checked })} />Closed</label>
      <button type="button" onClick={() => setNoting(true)} className="text-left text-sm text-muted hover:text-ink sm:text-right">{d.note ? "Edit note" : "Add note"}</button>
      {noting && <input autoFocus={d.note === ""} className={`${inputCls} py-1.5 sm:col-span-6`} placeholder="Note shown to customers" aria-label={`Note for ${d.date}`} maxLength={200} value={note}
        onChange={(e) => setNote(e.target.value)} onBlur={() => note !== d.note && save({ note })} />}
    </li>
  );
}

export default function Capacity() {
  const [err, setErr] = useState<string | null>(null);
  const { data, error, reload } = useLoad(() => api<{ days: AvailabilityDay[] }>("/admin/availability"), "capacity");
  if (!data) return <Loading />;
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold">Capacity</h1>
        <p className="text-sm text-muted">The next 30 days, starting today. Set a meal limit or close a day; changes save as you go. Blank uses the default from Settings. Existing orders are kept.</p>
      </div>
      <ErrorNote message={err ?? error} />
      <Card className="p-0">
        <ul className="divide-y divide-line">{data.days.map((d) => <Day key={`${d.date}-${d.max_meals}-${d.closed}-${d.note}`} d={d} onSaved={() => { setErr(null); reload(); }} onError={setErr} />)}</ul>
      </Card>
    </div>
  );
}
