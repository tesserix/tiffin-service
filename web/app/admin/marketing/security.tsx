"use client";

import { useEffect, useState } from "react";
import { ChevronDown, ShieldCheck } from "lucide-react";
import { useDecision } from "@/components/Decision";
import { Button, Card, Chip, ErrorNote, Loading } from "@/components/ui";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { root } from "./workspace";

type Security = {
  paused: boolean; assistants_off: boolean; publishing_off: boolean; review_only: boolean;
  worker: boolean; publishing: boolean; daily: number; blocked: number; today: number; month: number;
  sessions: { name: string; client: string; expires: string; used: number }[];
  recent: { name: string; source: string; result: string; created: string }[];
};
const endpoint = root + "/security";
const money = (cents: number) => "A$" + (cents / 100).toFixed(2);
const date = (iso: string) => new Date(iso).toLocaleString(undefined, { dateStyle: "short", timeStyle: "short" });

export function SecurityPanel({ refresh }: { refresh: () => void }) {
  const [open, setOpen] = useState(false);
  const [busy, setBusy] = useState(false);
  const [problem, setProblem] = useState("");
  const decide = useDecision();
  const { data, error, reload } = useLoad(() => api<Security>(endpoint), "");
  useEffect(() => {
    const timer = setInterval(() => { if (!document.hidden) reload(); }, 60000);
    return () => clearInterval(timer);
  }, [reload]);

  async function change(action: string, label: string, detail: string) {
    if (busy || !await decide({ title: label + "?", message: detail + " This affects all owners. Work already in progress may finish.",
      action: "Confirm change", danger: true })) return;
    setBusy(true);
    setProblem("");
    try {
      await api(endpoint, { body: { action } });
      refresh();
      reload();
    } catch (e) { setProblem((e as Error).message); } finally { setBusy(false); }
  }
  const control = (action: string, label: string, detail: string, urgent = false) =>
    <Button size="sm" variant={urgent ? "danger" : "ghost"} disabled={busy} onClick={() => change(action, label, detail)}>{label}</Button>;

  return <Card className="space-y-3 text-sm [overflow-wrap:anywhere]">
    <div className="flex flex-wrap items-center gap-2">
      <button className="mr-auto flex min-h-10 items-center gap-2 font-semibold" onClick={() => { if (!open) reload(); setOpen(!open); }}
        aria-expanded={open} aria-controls="security-details">
        <ShieldCheck size={19} className="text-brand" />AI security<ChevronDown size={16} className={open ? "rotate-180" : ""} />
      </button>
      {data && !error && <>
        {data.paused && <Chip tone="bad">Paused</Chip>}
        {data.assistants_off && <Chip tone="warn">Assistants blocked</Chip>}
        {data.review_only && <Chip tone="warn">Review only</Chip>}
        <Chip>{data.worker && !data.paused && !data.review_only ? "Drafting available" : "Drafting off"}</Chip>
        <Chip>{data.publishing && !data.paused && !data.publishing_off && !data.review_only ? "Publishing available" : "Publishing off"}</Chip>
        <Chip tone={data.blocked ? "warn" : "neutral"}>{data.blocked} blocked today</Chip>
      </>}
      {error && <Button size="sm" variant="ghost" onClick={reload}>Retry security check</Button>}
    </div>
    <ErrorNote message={problem || error} />
    <div id="security-details" hidden={!open}>
      {!data ? !error && <Loading /> : <div className="space-y-4 border-t border-line pt-4">
        {error && <p role="alert">Showing the last known settings. Refresh before changing controls.</p>}
        <div className="grid gap-3 sm:grid-cols-3">
          <div><strong>{data.daily} / 100 requests</strong><p>Today in Melbourne</p></div>
          <div><strong>{money(data.today)} / A$5</strong><p>Reserved today</p></div>
          <div><strong>{money(data.month)} / A$10</strong><p>Reserved this month</p></div>
        </div>
        <p className="text-xs text-muted">Reservations count the maximum configured draft cost, including failed attempts. Actual charges may differ. Each owner can submit 5 requests per minute and 30 per day across all assistants and Admin.</p>
        <div className="flex flex-wrap gap-2">
          {data.paused ? control("resume", "Resume AI agent", "Restore previously available marketing operations.") :
            control("pause", "Pause AI agent", "Stop new assistant briefs, drafting and automated delivery.", true)}
          {data.assistants_off ? control("allow_assistants", "Allow assistants", "Unexpired connections can submit briefs again.") :
            control("block_assistants", "Block assistants", "Suspend ChatGPT and Claude submissions and new grants.")}
          {data.review_only ? control("allow_drafting", "Exit review only", "Configured drafting and publishing can resume.") :
            control("review_only", "Review only", "Keep manual review available and suspend automatic drafting and delivery.")}
          {data.publishing_off ? control("restore_publishing", "Remove publishing stop", "Previously approved, scheduled posts may go out if publishing is configured.") :
            control("stop_publishing", "Stop publishing", "Prevent new automated delivery claims. Scheduled posts stay queued.")}
          {control("revoke_all", "Revoke all sessions", "All ChatGPT and Claude grants will be removed. Every owner must reconnect.", true)}
        </div>
        <h3 className="font-semibold">Active assistant sessions</h3>
        {!data.sessions.length && <p>No active sessions.</p>}
        {data.sessions.map((s, i) => <p key={i}>{s.name || "Owner"} · {s.client} · {s.used}/20 briefs · expires {date(s.expires)}</p>)}
        <details>
          <summary className="cursor-pointer font-semibold">Recent security activity</summary>
          <p className="my-2 text-xs text-muted">Three content blocks within 15 minutes temporarily suspend that owner’s requests. If you suspect unauthorized access, block assistants and revoke all sessions.</p>
          {!data.recent.length && <p>No recorded events.</p>}
          {data.recent.map((e, i) => <p className="border-t border-line py-2" key={i}>{date(e.created)} · {e.name || "Owner"} · {e.source} · {e.result.replaceAll("_", " ")}</p>)}
        </details>
      </div>}
    </div>
  </Card>;
}
