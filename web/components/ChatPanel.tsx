"use client";
import { useLive } from "@/lib/live";
import { useEffect, useRef, useState } from "react";
import { useTyping } from "@/lib/useTyping";
import type { Row } from "@/lib/chat";
import { Button } from "@/components/ui";

const MAX = 2000;

const clock = (iso: string) => new Date(iso).toLocaleTimeString("en-AU", { hour: "numeric", minute: "2-digit" });
const dayHeading = (iso: string) =>
  new Date(iso).toLocaleDateString("en-AU", { weekday: "short", day: "numeric", month: "short" });

type Props = {
  typingPath?: string;
  draft?: string;
  readOnly?: boolean;
  me: "customer" | "owner";
  theirName: string;
  rows: Row[];
  error: string | null;
  loaded: boolean;
  onSend: (body: string) => void;
  onRetry: (clientId: string) => void;
  onSeen: (upTo: number) => void;
  receipt: { delivered: number; read: number };
  markDelivered: (upTo: number) => void;
  empty: string;
};

export function ChatPanel({
  typingPath,
  draft = "",
  readOnly = false,
  me,
  theirName,
  rows,
  error,
  loaded,
  onSend,
  onRetry,
  onSeen,
  markDelivered,
  receipt,
  empty,
}: Props) {
  const live = useLive(typingPath);
  const { typing, publish } = useTyping(typingPath);
  const [text, setText] = useState(draft);
  const end = useRef<HTMLDivElement>(null);
  const lastSeq = rows.filter((r) => r.local === undefined && r.from !== me).at(-1)?.seq ?? 0;

  useEffect(() => {
    end.current?.scrollIntoView({ block: "end" });
  }, [rows.length]);
  useEffect(() => {
    if (!lastSeq || readOnly) return;
    if (document.visibilityState === "visible") onSeen(lastSeq);
    else markDelivered(lastSeq);
    const h = () => document.visibilityState === "visible" && lastSeq && onSeen(lastSeq);
    document.addEventListener("visibilitychange", h);
    return () => document.removeEventListener("visibilitychange", h);
  }, [lastSeq, onSeen, markDelivered, readOnly]);

  const send = () => {
    const body = text.trim();
    if (!body || body.length > MAX) return;
    publish(false);
    onSend(body);
    setText("");
  };

  return (
    <div className="flex h-full min-h-0 flex-col">
      <div
        className="min-h-0 flex-1 space-y-1 overflow-y-auto px-4 py-4"
        role="log"
        aria-live="polite"
        aria-label="Messages"
      >
        {!loaded && <p className="text-sm text-muted">Loading…</p>}
        {loaded && rows.length === 0 && (
          <p className="mx-auto max-w-sm py-10 text-center text-sm text-muted">{empty}</p>
        )}
        {rows.map((r, n) => {
          const mine = r.from === me;
          const newDay = n === 0 || dayHeading(rows[n - 1].created_at) !== dayHeading(r.created_at);
          return (
            <div key={r.clientId ?? r.id}>
              {newDay && <p className="my-3 text-center text-xs text-muted">{dayHeading(r.created_at)}</p>}
              <div className={`flex ${mine ? "justify-end" : "justify-start"}`}>
                <div
                  className={`max-w-[85%] rounded-2xl px-4 py-2.5 text-[15px] ${mine ? "rounded-br-sm bg-brand text-white" : "rounded-bl-sm bg-brand-soft text-ink"} ${r.local === "failed" ? "opacity-70" : ""}`}
                >
                  {!mine && <p className="mb-0.5 text-xs font-semibold text-muted">{theirName}</p>}
                  <p className="whitespace-pre-wrap break-words">{r.body}</p>
                  <p className={`mt-1 text-right text-[11px] ${mine ? "text-white/70" : "text-muted"}`}>
                    {r.local === "sending" ? (
                      "Sending…"
                    ) : r.local === "failed" ? (
                      <button
                        type="button"
                        className="underline"
                        onClick={() => r.clientId && onRetry(r.clientId)}
                      >
                        Not sent. Retry
                      </button>
                    ) : (
                      <>
                        {clock(r.created_at)}
                        {mine && <span className="ml-2">{receipt.read >= r.seq ? "Read" : receipt.delivered >= r.seq ? "Delivered" : "Sent"}</span>}
                      </>
                    )}
                  </p>
                </div>
              </div>
            </div>
          );
        })}
        <div ref={end} />
      </div>
      {error && (
        <p role="status" className="border-t border-line px-4 py-1.5 text-xs text-muted">
          {error}
        </p>
      )}
      {typingPath && (
        <div className="flex min-h-8 items-center gap-2 px-4 text-xs text-muted">
          <span role="status" className="mr-auto font-medium text-brand">{typing ? theirName + " is typing…" : ""}</span>
          <span className={`size-2 rounded-full ${live ? "bg-leaf" : "bg-amber-500"}`} />
          <span>{live ? "Live" : "Checking for messages"}</span>
        </div>
      )}
      {!readOnly && (
        <form
          className="flex items-end gap-2 border-t border-line p-3"
          onSubmit={(e) => {
            e.preventDefault();
            send();
          }}
        >
          <textarea
            aria-label="Message"
            rows={1}
            value={text}
            maxLength={MAX}
            placeholder="Write a message"
            onBlur={() => publish(false)}
            onChange={(e) => {
              setText(e.target.value);
              publish(!!e.target.value.trim());
            }}
            onKeyDown={(e) => {
              if (e.key === "Enter" && !e.shiftKey && !e.nativeEvent.isComposing) {
                e.preventDefault();
                send();
              }
            }}
            className="max-h-32 min-h-11 min-w-0 flex-1 resize-none rounded-xl border border-line bg-cream px-3 py-2 text-base"
          />
          <Button type="submit" disabled={!text.trim()}>
            Send
          </Button>
        </form>
      )}
    </div>
  );
}
