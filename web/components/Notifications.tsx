"use client";
import { createContext, useContext, useEffect, useState, type ReactNode } from "react";
import { pollClock } from "@/lib/live";
import { useChime } from "@/lib/useChime";
import { Bell, Volume2, VolumeX } from "lucide-react";
import { usePathname } from "next/navigation";
import Link from "next/link";
import { api, cognito } from "@/lib/api";
import { useSession } from "./session";
import { Popover, PopoverContent, PopoverTrigger } from "./shadcn/popover";

type Event = { id: number; kind: string; subject: string; seen: boolean; at: string };
type Feed = { events: Event[]; state: string; position: number; waiting: number };
const Context = createContext<Feed | null>(null);
const labels: Record<string, string> = {
  "chat.active": "Chat accepted",
  "chat.ended": "Chat ended",
  "chat.waiting": "Chat added to queue",
  "chat.reply": "New kitchen reply",
  "chat.message": "New customer message",
};
export function Notifications({ children }: { children: ReactNode }) {
  const { user } = useSession();
  const page = usePathname();
  const staff = page.startsWith("/admin");
  const chatting = page === "/chat" || page === "/admin/messages";
  const enabled = user && (!staff || user.is_admin || user.is_chef);
  const path = (staff ? "/admin" : "") + "/notifications";
  const key = enabled ? user.id + path : "";
  const [result, setResult] = useState<{ key: string; feed: Feed }>();
  useEffect(() => {
    if (!key) return;
    const ctl = new AbortController();
    const waitForChange = pollClock(ctl.signal, "refresh");
    async function refresh() {
      try {
        const feed = await api<Feed>(path, { signal: ctl.signal });
        if (!ctl.signal.aborted) setResult({ key, feed });
      } catch {
        /* Resume after temporary connection failures. */
      }
      if (!ctl.signal.aborted) {
        const delay = document.hidden ? 60000 : chatting ? 2000 : cognito ? 10000 : 1500;
        await waitForChange(delay + Math.floor(Math.random() * delay * .15));
        if (!ctl.signal.aborted) void refresh();
      }
    }
    void refresh();
    return () => {
      ctl.abort();

    };
  }, [path, key, chatting]);
  return <Context.Provider value={result?.key === key ? result.feed : null}>{children}</Context.Provider>;
}
export function useActiveChat() {
  return useContext(Context)?.state === "active";
}
export function QueueStatus() {
  const feed = useContext(Context);
  if (!feed?.state || feed.state === "idle") return null;
  return (
    <p role="status" className="mt-2 rounded-md bg-brand-soft px-3 py-2 text-sm font-medium">
      {feed.state === "waiting"
        ? `Queue position ${feed.position} · ${feed.waiting - 1} waiting ahead · ${feed.position - feed.waiting} in service`
        : feed.state === "active"
          ? "Connected to the kitchen. Reply within 30 minutes of a kitchen message to keep this chat open."
          : "Chat ended. Send a new message to rejoin the queue."}
    </p>
  );
}
export function NotificationBell({ staff = false }: { staff?: boolean }) {
  const feed = useContext(Context);
  const [open, setOpen] = useState(false);
  const [error, setError] = useState(false);
  const events = feed?.events ?? [];
  const sound = useChime(feed ? (events[0]?.id ?? 0) : undefined);
  const unread = events.filter((e) => !e.seen);
  async function mark(ids: number[]) {
    setError(false);
    try {
      await api((staff ? "/admin" : "") + "/notifications/read", { body: { ids } });
    } catch {
      setError(true);
    }
  }
  return (
    <Popover open={open} onOpenChange={setOpen}>
      <PopoverTrigger
        aria-label={`Notifications, ${unread.length} unread`}
        className="relative rounded-md p-2 hover:bg-cream"
      >
        <Bell size={19} />
        {unread.length > 0 && (
          <span
            aria-live="polite"
            className="absolute -right-1 -top-1 rounded-full bg-brand px-1.5 text-xs text-white"
          >
            {unread.length}
          </span>
        )}
      </PopoverTrigger>
      <PopoverContent align="end" collisionPadding={10} className="w-80 max-w-[95vw]">
        <div className="flex items-center justify-between">
          <h2 className="font-semibold">Notifications</h2>
          {!!unread.length && (
            <button className="text-sm underline" onClick={() => mark(unread.map((e) => e.id))}>
              Mark all read
            </button>
          )}
        </div>
        <button
          type="button"
          aria-pressed={sound.enabled}
          onClick={sound.toggle}
          className="mt-2 inline-flex items-center gap-2 rounded-md bg-cream px-2 py-1 text-sm"
        >
          {sound.enabled ? <Volume2 size={16} /> : <VolumeX size={16} />}
          {sound.enabled ? "Sound on" : "Sound off"}
        </button>
        {error && <p role="alert">Could not mark as read. Try again.</p>}
        <ul className="mt-2 max-h-[55vh] divide-y divide-line overflow-auto">
          {events.map((e) => {
            const chat = e.kind.startsWith("chat.");
            const href = chat
              ? staff
                ? "/admin/messages?thread=" + e.subject
                : "/chat"
              : staff
                ? "/admin/queue?date=" + e.subject.slice(0, 10)
                : "/orders";
            return (
              <li key={e.id}>
                <Link
                  href={href}
                  onClick={() => {
                    setOpen(false);
                    if (!e.seen) void mark([e.id]);
                  }}
                  className={`block rounded px-2 py-2 text-sm hover:bg-cream ${e.seen ? "text-muted" : "bg-brand-soft/50 font-semibold"}`}
                >
                  {e.kind === "order.auto_accepted" ? `Order automatically accepted · ${e.subject}` : labels[e.kind] ?? `Order ${e.kind.slice(6).replaceAll("_", " ")} · ${e.subject}`}
                  <span className="block text-xs font-normal text-muted">
                    {new Date(e.at).toLocaleString("en-AU")}
                  </span>
                </Link>
              </li>
            );
          })}
        </ul>
        {!events.length && <p className="text-sm text-muted">{feed ? "No notifications yet" : "Connecting…"}</p>}
      </PopoverContent>
    </Popover>
  );
}
