"use client";
import { useSession } from "@/components/session";
import Link from "next/link";
import { useSearchParams } from "next/navigation";
import { Suspense, useEffect, useState } from "react";
import { api, cognito } from "@/lib/api";
import { pollClock, signal, wake } from "@/lib/live";
import { useConversation } from "@/lib/chat";
import { ChatPanel } from "@/components/ChatPanel";
import { Loading, Button, ErrorNote } from "@/components/ui";

type Thread = {
  state: string;
  ticket: number;
  agent: string;
  user_id: string;
  thread_id: string;
  name: string;
  preview: string;
  from: string;
  unread: number;
  updated_at: string;
};
type Inbox = { threads: Thread[]; token: number };

function Conversation({ thread }: { thread: Thread }) {
  const { user } = useSession();
  const mine = thread.agent === user?.id;
  const id = thread.thread_id;
  const [name, setName] = useState("");
  useEffect(() => {
    if (!user?.is_admin) return;
    const ctl = new AbortController();
    api<{ name: string }>(`/admin/chat/threads/${id}/identity`, { method: "POST", signal: ctl.signal })
      .then((r) => setName(r.name))
      .catch(() => {});
    return () => ctl.abort();
  }, [id, user?.is_admin]);
  const customer = name || thread.name || "Customer";
  const chat = useConversation({
    me: "owner",
    key: id,
    poll: (after, wait) => `/admin/chat/threads/${id}?after=${after}&wait=${wait}`,
    send: `/admin/chat/threads/${id}/messages`,
    read: `/admin/chat/threads/${id}/read`,
  });
  return (
    <div className="flex h-full min-h-0 flex-col">
      <div className="flex flex-wrap items-center gap-2 border-b border-line px-4 py-2 text-sm">
        <span className="text-muted">Customer</span>
        <strong className="break-all">{customer}</strong>
        <span className="font-mono text-xs text-muted">#{thread.user_id.slice(0, 8)}</span>
      </div>
      <div className="min-h-0 flex-1">
        <ChatPanel
          typingPath={mine ? `/admin/chat/threads/${id}/typing` : undefined}
          readOnly={!mine}
          me="owner"
          theirName={customer}
          {...chat}
          onSend={chat.submit}
          onRetry={chat.retry}
          onSeen={mine ? chat.markRead : () => {}}
          empty="No messages yet."
        />
      </div>
    </div>
  );
}

export default function MessagesPage() {
  return (
    <Suspense>
      <InboxPage />
    </Suspense>
  );
}
function InboxPage() {
  const params = useSearchParams();
  return <Messages key={params.get("thread")} initial={params.get("thread")} />;
}
function Messages({ initial }: { initial: string | null }) {
  const { user } = useSession();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const [inbox, setInbox] = useState<Inbox | null>(null);
  const [selected, setSelected] = useState(initial);

  useEffect(() => {
    const ctl = new AbortController();
    const waitForChange = pollClock(ctl.signal, "refresh");
    (async () => {
      let token = 0;
      while (!ctl.signal.aborted) {
        try {
          const r = await api<Inbox>(`/admin/chat/threads?since=${token}&wait=${cognito || token === 0 ? 0 : 25}`, {
            signal: ctl.signal,
          });
          token = r.token || 1;
          setInbox(r);
          if (cognito) await waitForChange(document.hidden ? 15000 : 2500);
        } catch {
          if (ctl.signal.aborted) return;
          await new Promise((res) => setTimeout(res, 3000));
        }
      }
    })();
    return () => ctl.abort();
  }, []);

  if (!inbox) return <Loading />;
  const mine = inbox.threads.find((t) => t.agent === user?.id);
  const first = inbox.threads.find((t) => t.state === "waiting");
  const current = inbox.threads.find((t) => t.thread_id === selected) ?? mine ?? inbox.threads[0];
  async function transition(t: Thread, action: string) {
    setBusy(true);
    setError(null);
    try {
      await api("/admin/chat/threads/" + t.thread_id + "/" + action, { body: { ticket: t.ticket } });
      signal("refresh");
      wake("refresh");
      setSelected(action === "accept" ? t.thread_id : null);
    } catch (e) {
      setError((e as Error).message);
    } finally {
      setBusy(false);
    }
  }
  return (
    <div className="space-y-4">
      <div>
        <h1 className="text-xl font-semibold">Messages</h1>
        <p className="text-sm text-muted">
          Accept the first waiting chat. End your current chat before taking another.
        </p>
      </div>
      <ErrorNote message={error} />
      {current && (
        <div className="flex flex-wrap items-center gap-3">
          <strong>{current.name}</strong>
          {current === mine ? (
            <Button disabled={busy} onClick={() => transition(current, "end")}>
              End chat
            </Button>
          ) : current === first && !mine ? (
            <Button disabled={busy} onClick={() => transition(current, "accept")}>
              Accept chat
            </Button>
          ) : (
            <span className="text-sm text-muted">
              {current.state === "active"
                ? "With another team member"
                : current.state === "ended"
                  ? "Conversation ended"
                  : "Waiting"}
            </span>
          )}
          {user?.is_admin && (
            <Link className="text-sm underline" href={"/admin/manual?customer=" + current.user_id}>
              Add order manually
            </Link>
          )}
        </div>
      )}
      {inbox.threads.length === 0 ? (
        <p className="text-sm text-muted">No messages yet.</p>
      ) : (
        <div className="grid grid-rows-[9rem_1fr] md:grid-rows-1 h-[70vh] min-h-96 overflow-hidden rounded-lg border border-line bg-white md:grid-cols-[18rem_1fr]">
          <ul className="overflow-y-auto border-b border-line md:border-b-0 md:border-r">
            {inbox.threads.map((t) => (
              <li key={t.thread_id}>
                <button
                  type="button"
                  onClick={() => {
                    setSelected(t.thread_id);
                    setError(null);
                  }}
                  aria-current={current?.thread_id === t.thread_id}
                  className={`block w-full border-b border-line px-4 py-3 text-left hover:bg-cream ${current?.thread_id === t.thread_id ? "bg-cream" : ""}`}
                >
                  <span className="flex items-center justify-between gap-2">
                    <span className="font-medium">
                      {t.name} · {t === mine ? "Yours" : t.state}
                    </span>
                    {t.unread > 0 && (
                      <span className="rounded-full bg-brand px-2 text-xs font-semibold text-white">
                        {t.unread}
                      </span>
                    )}
                  </span>
                  <span className="mt-0.5 block truncate text-sm text-muted">
                    {t.from === "owner" ? "Kitchen: " : ""}
                    {t.preview}
                  </span>
                </button>
              </li>
            ))}
          </ul>
          <div className="min-h-0">{current && <Conversation key={current.thread_id} thread={current} />}</div>
        </div>
      )}
    </div>
  );
}
