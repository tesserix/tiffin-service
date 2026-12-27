"use client";
import { useEffect, useEffectEvent, useState } from "react";
import { api, cognito } from "./api";

export function useOrderUpdates(scope: "staff" | "customer", enabled: boolean, reload: () => void) {
  const [live, setLive] = useState(false);
  const refresh = useEffectEvent(reload);
  useEffect(() => {
    if (!enabled) return;
    const ctl = new AbortController();
    const { signal } = ctl;
    let ws: WebSocket | undefined;
    let retry: ReturnType<typeof setTimeout>;
    let expiry: ReturnType<typeof setTimeout>;
    let pending: ReturnType<typeof setTimeout> | undefined;
    let backoff = 1000;
    function schedule() {
      if (signal.aborted || document.hidden || pending) return;
      pending = setTimeout(() => {
        pending = undefined;
        refresh();
      }, 120);
    }
    function reconnect() {
      if (signal.aborted) return;
      setLive(false);
      clearTimeout(expiry);
      retry = setTimeout(connect, backoff);
      backoff = Math.min(30000, backoff * 2);
    }
    async function connect() {
      try {
        const path = scope === "staff" ? "/admin/order-socket" : "/order-socket";
        const { url, ticket } = await api<{ url: string; ticket: string }>(path, { signal });
        if (signal.aborted) return;
        const socket = new WebSocket(url, ticket);
        ws = socket;
        socket.onopen = () => {
          if (signal.aborted) return socket.close();
          setLive(true);
          backoff = 1000;
          schedule();
          expiry = setTimeout(() => socket.close(), Math.max(0, Number(ticket.split(".")[2]) * 1000 - Date.now()));
        };
        socket.onmessage = event => { if (event.data === "refresh") schedule(); };
        socket.onclose = reconnect;
      } catch { reconnect(); }
    }
    if (cognito) void connect();
    let fallback: ReturnType<typeof setTimeout>;
    function reconcile() {
      const delay = ws?.readyState === WebSocket.OPEN ? 60000 : 15000;
      fallback = setTimeout(() => { schedule(); reconcile(); }, delay + Math.random() * 2500);
    }
    reconcile();
    window.addEventListener("online", schedule, { signal });
    document.addEventListener("visibilitychange", schedule, { signal });
    return () => {
      ctl.abort();
      clearTimeout(fallback);
      clearTimeout(pending);
      clearTimeout(retry);
      clearTimeout(expiry);
      ws?.close();
    };
  }, [scope, enabled]);
  return enabled && live;
}
