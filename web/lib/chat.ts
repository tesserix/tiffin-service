"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { connected, pollClock, signal } from "./live";
import { api, ApiError, cognito } from "@/lib/api";

export type ChatMessage = {
  seq: number;
  id: string;
  from: "customer" | "owner";
  body: string;
  created_at: string;
};
export type Row = ChatMessage & { clientId?: string; local?: "sending" | "failed" };

const WAIT_SECONDS = cognito ? 0 : 25;
const pending = Number.MAX_SAFE_INTEGER;

const sortRows = (rows: Row[]) => [...rows].sort((a, b) => a.seq - b.seq);

type Opts = {
  me: "customer" | "owner";
  key: string;
  poll: (after: number, wait: number) => string;
  send: string;
  read: string;
};

// One conversation (remount it with a new key per thread): long-polls for new messages and sends with a client id so a retry never duplicates.
export function useConversation({ me, key, poll, send, read }: Opts) {
  const [rows, setRows] = useState<Row[]>([]);
  const [error, setError] = useState<string | null>(null);
  const [receipt, setReceipt] = useState({ delivered: 0, read: 0 });
  const [loaded, setLoaded] = useState(false);
  const cursor = useRef(0);
  const readUpTo = useRef(0);
  const pollRef = useRef(poll);
  useEffect(() => {
    pollRef.current = poll;
  });

  useEffect(() => {
    if (!key) return;
    cursor.current = 0;
    readUpTo.current = 0;
    const ctl = new AbortController();
    const waitForChange = pollClock(ctl.signal, "refresh");
    (async () => {
      let backoff = 1000;
      let first = true;
      while (!ctl.signal.aborted) {
        try {
          const r = await api<{ messages: ChatMessage[]; receipt?: { delivered: number; read: number } }>(
            pollRef.current(cursor.current, first ? 0 : WAIT_SECONDS),
            { signal: ctl.signal },
          );
          if (ctl.signal.aborted) return;
          if (r.receipt) setReceipt(r.receipt);
          first = false;
          setLoaded(true);
          setError(null);
          backoff = 1000;
          if (r.messages.length) {
            cursor.current = r.messages[r.messages.length - 1].seq;
            setRows((cur) => {
              const bySeq = new Map(cur.filter((x) => x.seq !== pending).map((x) => [x.seq, x]));
              for (const m of r.messages) bySeq.set(m.seq, m);
              return sortRows([...bySeq.values(), ...cur.filter((x) => x.seq === pending)]);
            });
          }
          if (cognito && r.messages.length < 100) await waitForChange(document.hidden ? 15000 : connected() ? 4500 : 1200);
        } catch (e) {
          if (ctl.signal.aborted) return;
          if (e instanceof ApiError && e.status === 401) return setError("Please sign in again.");
          setError("Reconnecting…");
          await waitForChange(backoff);
          backoff = Math.min(backoff * 2, 15000);
        }
      }
    })();
    return () => ctl.abort();
  }, [key]);

  const post = useCallback(
    async (clientId: string, body: string) => {
      try {
        const r = await api<{ message: ChatMessage }>(send, { body: { client_msg_id: clientId, body } });
        signal("refresh");
        setRows((cur) =>
          sortRows([
            ...cur.filter((x) => x.clientId !== clientId && x.seq !== r.message.seq),
            { ...r.message, clientId },
          ]),
        );
      } catch (e) {
        setRows((cur) => cur.map((x) => (x.clientId === clientId ? { ...x, local: "failed" } : x)));
        setError(e instanceof ApiError && e.status === 429 ? e.message : null);
      }
    },
    [send],
  );

  const submit = useCallback(
    (body: string) => {
      const clientId = crypto.randomUUID();
      setRows((cur) => [
        ...cur,
        {
          seq: pending,
          id: clientId,
          from: me,
          body,
          created_at: new Date().toISOString(),
          clientId,
          local: "sending",
        },
      ]);
      void post(clientId, body);
    },
    [me, post],
  );

  const retry = useCallback(
    (clientId: string) => {
      const row = rows.find((x) => x.clientId === clientId);
      if (!row) return;
      setRows((cur) => cur.map((x) => (x.clientId === clientId ? { ...x, local: "sending" } : x)));
      void post(clientId, row.body);
    },
    [rows, post],
  );

  const markRead = useCallback(
    (upTo: number) => {
      if (upTo <= readUpTo.current) return;
      readUpTo.current = upTo;
      api(read, { body: { up_to: upTo } }).then(() => signal("refresh")).catch(() => {
        readUpTo.current = 0;
      });
    },
    [read],
  );

  const markDelivered = useCallback((upTo: number) => {
    void api(read, { body: { up_to: upTo, delivered: true } }).then(() => signal("refresh")).catch(() => {});
  }, [read]);
  return { rows, error, loaded, submit, retry, markRead, markDelivered, receipt };
}
