"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { pollClock, signal } from "./live";
import { api } from "./api";

export function useTyping(path?: string) {
  const [peer, setPeer] = useState<string | null>(null);
  const last = useRef(0);
  const idle = useRef<ReturnType<typeof setTimeout> | undefined>(undefined);
  const publish = useCallback(
    (typing: boolean) => {
      if (!path) return;
      clearTimeout(idle.current);
      const now = Date.now();
      if (typing) {
        idle.current = setTimeout(() => stop(), 2400);
        if (now - last.current < 1200) return;
        last.current = now;
        void api(path, { body: { typing: true } }).then(() => signal("typing")).catch(() => {});
      } else stop();
      function stop() {
        if (!last.current || !path) return;
        last.current = 0;
        void api(path, { body: { typing: false } }).then(() => signal("typing")).catch(() => {});
      }
    },
    [path],
  );
  useEffect(() => {
    if (!path) return;
    const endpoint = path;
    const ctl = new AbortController();
    const waitForChange = pollClock(ctl.signal, "typing");
    async function poll() {
      try {
        const { typing } = await api<{ typing: boolean }>(endpoint, { signal: ctl.signal });
        if (!ctl.signal.aborted) setPeer(typing ? endpoint : null);
      } catch {
        if (!ctl.signal.aborted) setPeer(null);
      }
      if (!ctl.signal.aborted) {
        await waitForChange(document.hidden ? 10000 : 1300);
        if (!ctl.signal.aborted) void poll();
      }
    }
    void poll();
    return () => {
      ctl.abort();

      publish(false);
    };
  }, [path, publish]);
  return { typing: !!path && peer === path, publish };
}
