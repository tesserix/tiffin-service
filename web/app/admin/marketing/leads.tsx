"use client";
import { useState } from "react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { mealInterests, type Interest } from "@/lib/mealInterests";
import { Button, Card, ErrorNote, Loading } from "@/components/ui";
import { root } from "./workspace";

type Lead = { name: string; source: string; km: number; segment: string; reason: string };
type Subscriber = { email: string; interest: Interest; since: string };
const angles: Record<Interest, string> = {
  solo: "Help someone planning a meal for one choose a dish for a busy day.",
  two: "Help working couples plan dinner after work. Avoid implying a two-person deal.",
  student: "Help students plan a meal between classes. Avoid unverified discounts.",
  group: "Invite local teams or event organisers to explore the current menu.",
};

function Subscribers() {
  const { data, error, reload } = useLoad(() => api<{ subscribers: Subscriber[] }>(root + "/subscribers"), "");
  return <div className="space-y-2 py-3 text-sm">
    <p>Email updates only. Refresh before use and honour withdrawals. No messages are sent here.</p>
    <Button size="sm" variant="ghost" onClick={reload}>Refresh sign-ups</Button>
    {error ? <ErrorNote message={error} /> : !data ? <Loading /> : !data.subscribers.length ? <p>No active sign-ups yet.</p> :
      <div className="max-h-60 overflow-auto">{data.subscribers.map(s => <p key={s.email} className="border-t border-line py-2 [overflow-wrap:anywhere]">
        {s.email} · {mealInterests[s.interest]} · {new Date(s.since).toLocaleDateString()}</p>)}</div>}
  </div>;
}

export function Leads({ start }: { start: (brief: string) => void }) {
  const [open, setOpen] = useState(false);
  const [rows, setRows] = useState<Lead[] | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  async function find() {
    setError("");
    setBusy(true);
    try { setRows((await api<{ leads: Lead[] }>(root + "/leads")).leads); }
    catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  return <Card className="space-y-3 text-sm">
    <h2 className="text-base font-semibold">Reach new customers</h2>
    <p className="text-muted">Start a campaign for a meal occasion. Share the <a className="underline" href="https://mothersden.fe3dr.com/meal-updates" target="_blank" rel="noreferrer">email sign-up page</a> with interested customers.</p>
    <div className="flex flex-wrap gap-2">{(Object.keys(angles) as Interest[]).map(key =>
      <Button key={key} size="sm" variant="soft" onClick={() => start(angles[key] + " Invite readers to view the Mother’s Den menu.")}>{mealInterests[key]}</Button>)}</div>
    <details onToggle={e => setOpen(e.currentTarget.open)}>
      <summary className="cursor-pointer font-semibold">Email sign-ups</summary>
      {open && <Subscribers />}
    </details>
    <div className="border-t border-line pt-3">
      <p className="mb-2 text-muted">Find nearby workplaces, campuses, community centres and venues in western Melbourne. Check the listing and get permission before sharing.</p>
      <Button size="sm" variant="ghost" disabled={busy} onClick={find}>{busy ? "Searching…" : "Find local leads"}</Button>
    </div>
    <ErrorNote message={error} />
    {rows && <><p className="text-xs text-muted">Straight-line distance from kitchen. Listings from <a href="https://www.openstreetmap.org/copyright" className="underline">© OpenStreetMap contributors</a>. Interest unconfirmed.</p>
      {!rows.length && <p>No nearby listings found. Try an audience campaign above.</p>}
      <div className="max-h-96 overflow-auto">{rows.map(l => <div className="flex flex-wrap items-center justify-between gap-2 border-t border-line py-3" key={l.source}>
        <div className="min-w-0 [overflow-wrap:anywhere]"><a href={l.source} target="_blank" rel="noreferrer" className="font-semibold underline">{l.name}</a>
          <p>{l.segment} · {l.km} km</p><p className="text-muted">{l.reason}</p></div>
        <Button variant="soft" size="sm" onClick={() => start(l.reason + ". Write for this audience without naming an organisation or implying a partnership. Invite readers to see the menu.")}>Create brief</Button>
      </div>)}</div></>}
  </Card>;
}
