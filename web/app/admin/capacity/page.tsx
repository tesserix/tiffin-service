"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { dayLabel } from "@/lib/format";
import { useLoad } from "@/lib/useLoad";
import type { AvailabilityDay } from "@/lib/types";
import { useSession } from "@/components/session";
import { Button, Card, Chip, ErrorNote, Loading, inputCls } from "@/components/ui";

const reasonText: Record<string, string> = { paused: "Paused", closed_day: "Closed", cutoff: "Cut-off passed", sold_out: "Full" };

function Row({ d, onSaved, onError }: { d: AvailabilityDay; onSaved: () => void; onError: (m: string) => void }) {
  const [cap, setCap] = useState(d.max_meals?.toString() ?? "");
  const [closed, setClosed] = useState(d.closed);
  const [note, setNote] = useState(d.note);
  const dirty = cap !== (d.max_meals?.toString() ?? "") || closed !== d.closed || note !== d.note;
  const save = async () => {
    try {
      await api(`/admin/availability/${d.date}`, { method: "PUT", body: { closed, note, max_meals: cap === "" ? null : Number(cap) } });
      onSaved();
    } catch (e) {
      onError((e as Error).message);
    }
  };
  return (
    <tr className="border-t border-line">
      <td className="py-2 pr-3 font-medium">{dayLabel(d.date)}</td>
      <td className="py-2 pr-3">{d.open ? <Chip tone="good">Open</Chip> : <Chip tone="warn">{reasonText[d.reason ?? ""] ?? "Closed"}</Chip>}</td>
      <td className="py-2 pr-3 tabular-nums">{d.booked}{d.max_meals !== undefined ? ` / ${d.max_meals}` : ""}</td>
      <td className="py-2 pr-3"><input className={`${inputCls} w-24 py-1.5`} inputMode="numeric" placeholder="Default" aria-label={`Meal cap for ${d.date}`} value={cap} onChange={(e) => setCap(e.target.value.replace(/\D/g, ""))} /></td>
      <td className="py-2 pr-3"><label className="flex items-center gap-2 text-sm"><input type="checkbox" checked={closed} onChange={(e) => setClosed(e.target.checked)} />Closed</label></td>
      <td className="py-2 pr-3"><input className={`${inputCls} py-1.5`} placeholder="Shown to customers" aria-label={`Note for ${d.date}`} maxLength={200} value={note} onChange={(e) => setNote(e.target.value)} /></td>
      <td className="py-2 text-right"><Button size="sm" variant={dirty ? "primary" : "ghost"} disabled={!dirty} onClick={save}>Save</Button></td>
    </tr>
  );
}

export default function Capacity() {
  const { config } = useSession();
  const [err, setErr] = useState<string | null>(null);
  const { data, error, reload } = useLoad(() => api<{ days: AvailabilityDay[] }>("/admin/availability"), "capacity");
  if (!config || !data) return <Loading />;
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold">Capacity</h1>
        <p className="text-sm text-muted">Limit how many meals you take each day so you never over-commit. Leave a cap blank to use the default{config ? "" : ""} from Settings. Close a day to stop new orders; existing orders are kept.</p>
      </div>
      <ErrorNote message={err ?? error} />
      <Card className="overflow-x-auto p-4">
        <table className="w-full min-w-[56rem] text-left text-sm">
          <thead className="text-xs uppercase tracking-wide text-muted"><tr><th className="pb-2 font-medium">Day</th><th className="pb-2 font-medium">Status</th><th className="pb-2 font-medium">Booked</th><th className="pb-2 font-medium">Meal cap</th><th className="pb-2 font-medium">Closed</th><th className="pb-2 font-medium">Note</th><th /></tr></thead>
          <tbody>{data.days.map((d) => <Row key={`${d.date}-${d.max_meals}-${d.closed}-${d.note}`} d={d} onSaved={() => { setErr(null); reload(); }} onError={setErr} />)}</tbody>
        </table>
      </Card>
    </div>
  );
}
