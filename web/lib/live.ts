"use client";
import { useEffect, useState } from "react";
import { api, cognito } from "./api";

type Signal = "typing" | "refresh" | "typing-start" | "typing-stop";

// A page mounts one conversation. Frames only prompt authenticated reads.
let socket: WebSocket | undefined;
export const connected = () => socket?.readyState === WebSocket.OPEN;
export function signal(kind: Signal) {
  if (connected()) socket?.send(kind);
}
export function wake(kind: Signal) {
  window.dispatchEvent(new Event("md:" + kind));
}

export function useLive(path?: string) {
  const [active, setActive] = useState("");
  useEffect(() => {
    if (!path || !cognito) return;
    const endpoint = path.replace(/\/typing$/, "/socket");
    const ctl = new AbortController();
    let retry = 1000;
    let expiry: ReturnType<typeof setTimeout>;
    let timer: ReturnType<typeof setTimeout>;
    function reconnect() {
      if (ctl.signal.aborted) return;
      clearTimeout(expiry);
      setActive("");
      wake("typing-stop");
      wake("typing");
      wake("refresh");
      timer = setTimeout(connect, retry);
      retry = Math.min(retry * 2, 30000);
    }
    async function connect() {
      try {
        const { url, ticket } = await api<{ url: string; ticket: string }>(endpoint, { signal: ctl.signal });
        if (ctl.signal.aborted) return;
        const ws = new WebSocket(url, ticket);
        socket = ws;
        ws.onopen = () => {
          if (ctl.signal.aborted) return ws.close();
          retry = 1000;
          const until = Number(ticket.split(".")[2]) * 1000;
          if (Number.isFinite(until)) expiry = setTimeout(() => ws.close(), Math.max(0, until - Date.now()));
          setActive(endpoint);
          wake("typing");
          wake("refresh");
          signal("refresh");
        };
        ws.onmessage = ({ data }) => {
          if (!ctl.signal.aborted && ["typing", "refresh", "typing-start", "typing-stop"].includes(data)) wake(data);
        };
        ws.onclose = reconnect;
      } catch {
        reconnect();
      }
    }
    void connect();
    return () => {
      ctl.abort();
      clearTimeout(timer);
      clearTimeout(expiry);
      socket?.close();
      socket = undefined;
    };
  }, [path]);
  return !!path && active === path.replace(/\/typing$/, "/socket");
}

// An incoming event during an HTTP read queues another read without racing
// cursors. Returning to a tab also reconciles anything missed while asleep.
export function pollClock(signal: AbortSignal, kind: Signal) {
  let pending = false;
  let resume: (() => void) | undefined;
  const run = () => {
    if (resume) resume();
    else pending = true;
  };
  window.addEventListener("md:" + kind, run, { signal });
  window.addEventListener("online", run, { signal });
  window.addEventListener("focus", run, { signal });
  document.addEventListener("visibilitychange", run, { signal });
  signal.addEventListener("abort", run, { once: true });
  return (delay: number) => new Promise<void>(resolve => {
    if (pending || signal.aborted) {
      pending = false;
      resolve();
      return;
    }
    const timer = setTimeout(() => resume?.(), delay);
    resume = () => {
      clearTimeout(timer);
      resume = undefined;
      resolve();
    };
  });
}
