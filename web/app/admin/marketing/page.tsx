"use client";
import { useEffect, useState } from "react";
import { CalendarClock, Megaphone, Plus, RefreshCw } from "lucide-react";
import { api } from "@/lib/api";
import { useLoad } from "@/lib/useLoad";
import { useDecision } from "@/components/Decision";
import { Button, Card, Chip, ErrorNote, Field, inputCls, Loading, Modal } from "@/components/ui";
import { useSession } from "@/components/session";
import { Assistants, clients } from "./assistants";
import { ManageConnections } from "./connections";
import { ReviewGroup, ReviewMessage } from "./review-group";
import { SecurityPanel } from "./security";
import { ConsentResult } from "./authorize";
import { PostReview } from "./post-review";
import { Leads } from "./leads";
import { channels, Composer, Photo, root, type Campaign, type Status } from "./workspace";

type Board = { posts: Campaign[]; owners: number; connections: Record<string, string> };
const date = (value: string) => new Date(value).toLocaleString(undefined, { dateStyle: "medium", timeStyle: "short" });

function Connections({ status, reload }: { status: Status; reload: () => void }) {
  const { user } = useSession();
  const [request, setRequest] = useState<URLSearchParams | null>(null);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState("");
  useEffect(() => {
    function read() {
      const params = new URLSearchParams(location.hash.slice(1));
      const id = params.get("client_id");
      setRequest(id === "claude" || id === "chatgpt" ? params : null);
    }
    read();
    window.addEventListener("hashchange", read);
    return () => window.removeEventListener("hashchange", read);
  }, []);
  function cancel() {
    history.replaceState(history.state, "", location.pathname);
    setRequest(null);
    setError("");
  }
  async function connect() {
    if (!request || busy) return;
    setBusy(true);
    try {
      const { redirect } = await api<{ redirect: string }>(root + "/consent", { body: Object.fromEntries(request) });
      const next = new URL(redirect);
      if (next.protocol !== "https:" || next.origin + next.pathname !== request.get("redirect_uri") ||
          next.searchParams.get("state") !== request.get("state")) throw new Error("Invalid assistant callback");
      cancel();
      location.replace(next.href);
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); }
  }
  return <Card className="space-y-4 text-sm">
    <h2 className="font-semibold">Workspace connections</h2>
    {Object.entries({ "Google Drive": status.drive, "Drafting agent": status.agent, Facebook: status.facebook, WhatsApp: status.whatsapp })
      .map(([name, value]) => <div key={name} className="flex flex-wrap items-center justify-between gap-1">{name}
        <Chip tone={value ? "good" : "neutral"}>{value ? "Configured" : typeof value === "string" ? "Manual" : "Setup needed"}</Chip></div>)}
    <ReviewGroup saved={!!status.review_group} reload={reload} />
    <ManageConnections status={status} reload={reload} />
    {request && <Modal open title={"Connect " + clients[request.get("client_id") as keyof typeof clients] + "?"} onClose={cancel}>
      <p className="mb-2 break-all text-sm font-semibold">Owner · {user?.email || user?.name}</p>
      <p className="mb-4">Allow this assistant to submit marketing briefs, captions and private photos in your name for eight hours. It can trigger AI drafting. It cannot read campaigns, approve or publish. Only allow a connection you just started.</p>
      <ErrorNote message={error} />
      <div className="flex gap-2"><Button disabled={busy} onClick={connect}>Allow briefs</Button><Button variant="ghost" onClick={cancel}>Cancel</Button></div>
    </Modal>}
  </Card>;
}

const labels: Record<string, string> = { handoff: "Manual handoff", published: "Sent to provider", sending: "Sending", uncertain: "Check delivery" };
function Review({ post: p, owners, status, edit, reload }: {
  post: Campaign; owners: number; status: Status; edit: () => void; reload: () => void;
}) {
  const decide = useDecision();
  const [note, setNote] = useState("");
  const [error, setError] = useState("");
  const [busy, setBusy] = useState(false);
  const [copied, setCopied] = useState(false);
  const events = p.events.filter(e => e.revision === p.revision);
  const original = p.events.find(e => e.action === "save");
  const editor = events.find(e => e.action === "save");
  const source = p.source === "chatgpt" || p.source === "claude" ? clients[p.source] : "Workspace";
  const votes = events.filter(e => e.action === "approve");
  const changed = events.some(e => e.action === "changes");
  const stale = p.expired || p.team_changed || status[p.channel] !== p.destination;
  const open = p.state === "review";
  const privatePhoto = p.image?.startsWith("private:");
  const exportPending = privatePhoto && !p.exported && status.drive_export;
  async function exportPhoto() {
    setBusy(true);
    setError("");
    try {
      await api(root + "/export", { body: { id: p.id, revision: p.revision } });
    } catch { setError("Drive export unconfirmed. Check the folder and connection, then retry this revision."); }
    finally { setBusy(false); reload(); }
  }
  const target = channels[p.channel] + (p.destination ? " · " + p.destination : " · Manual sharing");
  const queued = open && p.ready && !stale && p.scheduled && events.some(e => e.action === "publish");
  const timing = queued ? "Queued for the next delivery run" : p.scheduled ? "Automatic release after approval at " + date(p.scheduled) : "Manual release";
  async function act(action: string, title?: string) {
    if (busy) return;
    if (title && !await decide({ title: title + "?", message: "Revision " + p.revision + " · " + target + ". " + timing + ". " +
      (action === "handoff" ? "This closes review. Share the text and any photo yourself." : p.copy), action: title, danger: action === "archive" })) return;
    setBusy(true);
    setError("");
    try {
      await api(root, { body: { id: p.id, revision: p.revision, action, comment: note } });
      if (action === "changes" || action === "comment") setNote("");
    } catch (e) { setError((e as Error).message); } finally { setBusy(false); reload(); }
  }
  return <Card className="space-y-4 [overflow-wrap:anywhere] sm:p-6">
    <div className="flex flex-wrap items-center justify-between gap-2">
      <strong className="text-sm">{target}</strong>
      <Chip tone={open && p.ready && !stale ? "good" : "neutral"}>{labels[p.state] ?? (changed || stale ? "Needs changes" : queued ? "Queued" : p.ready ? "Approved" : p.copy ? "In review" : "Brief")}</Chip>
    </div>
    <div><div className="flex flex-wrap gap-x-3 gap-y-1 text-xs text-muted">
        <span>Submitted by {original?.name || "an owner"} via {source}</span>
        {p.revision > 1 && editor && <span>Edited by {editor.name || "an owner"}</span>}
        <span>Revision {p.revision}</span>
      </div>
      <h2 className="mt-1 font-semibold">{p.brief}</h2></div>
    {p.copy && <div className="overflow-hidden rounded-2xl border border-line bg-cream">
      {p.image && <div className="bg-paper p-3"><Photo file={p.image} /></div>}
      <div className="space-y-2 p-4">
        <p className="text-xs font-semibold uppercase tracking-wide text-muted">{channels[p.channel]} preview · {Array.from(p.copy).length} characters</p>
        <p className="whitespace-pre-wrap leading-relaxed">{p.copy}</p>
      </div>
    </div>}
    {privatePhoto && <p className="text-sm text-muted">{p.exported ? "Approved photo saved to Drive." :
      status.drive_export ? "Approval by the author and another owner sends this photo to the shared Drive folder. Anyone with folder access can see it." :
      "Private photo. Reconnect Google Drive with file creation enabled to export after approval."}</p>}
    {p.review && <div className="rounded-xl bg-amber-50 p-3 text-sm"><strong>Draft review</strong><p className="whitespace-pre-wrap">{p.review}</p></div>}
    {p.scheduled && <p className="flex gap-2 text-sm"><CalendarClock size={18} />{open ? timing : date(p.scheduled)}</p>}
    {open && stale && <p role="alert">{p.expired ? "Delivery window passed. Revise to choose a new time." : "Team or destination changed. Revise before approval."}</p>}
    {p.receipt && <p className="text-xs text-muted">Provider reference · {p.receipt}</p>}
    {["uncertain", "sending"].includes(p.state) && <p>Check the destination before posting again. Delivery is unconfirmed.</p>}
    {open && <div className="flex flex-wrap items-center gap-2">
      <span className="mr-auto text-sm">{stale ? 0 : votes.length} votes · {owners} owners{!stale && !p.ready && votes.length >= 2 && !changed ? " · Waiting for the author" : ""}</span>
      <Button size="sm" variant="ghost" disabled={busy} onClick={edit}>Revise</Button>
      <Button size="sm" variant="ghost" disabled={busy} onClick={() => act("archive", "Archive campaign")}>Archive</Button>
      {!stale && !changed && p.copy && !votes.some(e => e.mine) && <Button size="sm" disabled={busy} onClick={() => act("approve", exportPending ? "Approve revision and allow Drive export after the author and another owner approve" : "Approve revision")}>Approve</Button>}
      {p.ready && !stale && exportPending && <Button disabled={busy} onClick={exportPhoto}>Save approved photo to Drive</Button>}
      {p.ready && !p.scheduled && !stale && !exportPending && (p.destination ?
        <Button disabled={busy} onClick={() => act("publish", "Queue for publishing")}>Queue for publishing</Button> :
        <Button disabled={busy} onClick={() => act("handoff", "Prepare manual handoff")}>Prepare manual handoff</Button>)}
    </div>}
    {open && !p.ready && !stale && !!p.copy && status.review_group &&
      <ReviewMessage key={p.revision} post={p} />}
    {((open && p.ready && !stale) || p.state === "handoff") && <Button onClick={async () => {
      try { await navigator.clipboard.writeText(p.copy); setCopied(true); } catch { setError("Select the approved text above and copy it manually."); }
    }}>{copied ? "Copied" : "Copy approved text"}</Button>}
    <details className="border-t border-line pt-3 text-sm" open={changed || undefined}>
      <summary className="cursor-pointer font-medium">Feedback & history · {p.events.length}</summary>
      {p.events.map((e, i) => <div key={i} className="my-3"><strong>{e.name}</strong> · {e.action} · v{e.revision} · {date(e.created)}
        {(e.action !== "save" || e.revision !== p.revision) && <p className="whitespace-pre-wrap">{e.comment}</p>}</div>)}
      {open && <><Field label="Owner feedback"><textarea rows={2} className={inputCls} maxLength={1000} value={note} onChange={e => setNote(e.target.value)} /></Field>
        <div className="mt-2 flex flex-wrap gap-2"><Button size="sm" variant="soft" disabled={busy || !note.trim()} onClick={() => act("comment")}>Comment</Button>
          <Button size="sm" variant="ghost" disabled={busy || !note.trim()} onClick={() => act("changes", "Request changes")}>Request changes</Button></div></>}
    </details>
    <ErrorNote message={error} />
  </Card>;
}

export default function Marketing() {
  const { data, error, reload } = useLoad(() => Promise.all([api<Board>(root), api<Status>(root + "/status")]), "");
  const [editor, setEditor] = useState<Campaign | "new" | null>(null);
  const [seed, setSeed] = useState("");
  const [filter, setFilter] = useState("All");
  useEffect(() => {
    const timer = setInterval(() => { if (!document.hidden) reload(); }, 60000);
    return () => clearInterval(timer);
  }, [reload]);
  if (!data) return error ? <><ErrorNote message={error} /><Button onClick={reload}>Retry</Button></> : <Loading />;
  const [board, status] = data;
  const groups: Record<string, Campaign[]> = { All: board.posts, Review: board.posts.filter(p => p.state === "review" && (!p.ready || p.expired)),
    Approved: board.posts.filter(p => p.ready && !p.expired), History: board.posts.filter(p => p.state !== "review") };
  return <div className="space-y-5">
    <div className="flex flex-wrap items-center justify-between gap-3">
      <div><h1 className="text-2xl font-bold">Marketing</h1><p className="text-sm text-muted">All {board.owners} owners can review. The author and one other owner must approve.</p></div>
      <div className="flex gap-2"><Button variant="ghost" aria-label="Refresh campaigns" onClick={reload}><RefreshCw size={16} /></Button>
        <Button onClick={() => { setSeed(""); setEditor("new"); }}><Plus size={17} />New campaign</Button></div>
    </div>
    <ErrorNote message={error} />
    <a className="inline-flex min-h-11 items-center font-semibold text-brand underline underline-offset-4 xl:hidden" href="#assistants">My assistants</a>
    <ConsentResult reload={reload} />
    <SecurityPanel refresh={reload} />
    <div className="grid items-start gap-5 xl:grid-cols-[minmax(0,1fr)_18rem]">
      <div className="min-w-0 space-y-4">
        <PostReview status={status} done={() => { setFilter("Review"); reload(); }} />
        <Leads start={brief => { setSeed(brief); setEditor("new"); }} />
        <div className="flex flex-wrap gap-2">{Object.entries(groups).map(([key, list]) =>
          <Button key={key} size="sm" aria-pressed={filter === key} variant={filter === key ? "soft" : "ghost"} onClick={() => setFilter(key)}>{key} · {list.length}</Button>)}</div>
        {!groups[filter].length && <Card className="py-12 text-center"><Megaphone className="mx-auto mb-3 text-brand" />
          <h2 className="font-semibold">{board.posts.length ? "No campaigns in this view" : "What’s cooking this week?"}</h2>
          <p className="mx-auto mt-2 max-w-sm text-sm text-muted">Start with a lunch special or a menu reminder. Review the wording together before sharing.</p></Card>}
        {groups[filter].map(post => <Review key={post.id} post={post} owners={board.owners} status={status} reload={reload} edit={() => setEditor(post)} />)}
      </div>
      <aside id="assistants" className="min-w-0 scroll-mt-24 space-y-4">
        <Assistants connections={board.connections} status={status} reload={reload} />
        <Connections status={status} reload={reload} />
      </aside>
    </div>
    {editor && <Composer initialBrief={editor === "new" ? seed : ""} post={editor === "new" ? undefined : editor} status={status} close={() => setEditor(null)}
      done={() => { setEditor(null); setFilter("All"); reload(); }} />}
  </div>;
}
