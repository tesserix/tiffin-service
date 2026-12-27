"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { connected, pollClock, signal } from "./live";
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
        if (connected()) signal("typing-start");
        else void api(path, { body: { typing: true } }).catch(() => {});
      } else stop();
      function stop() {
        if (!last.current || !path) return;
        last.current = 0;
        if (connected()) signal("typing-stop");
        else void api(path, { body: { typing: false } }).catch(() => {});
      }
    },
    [path],
  );
  useEffect(() => {
    if (!path) return;
    const endpoint = path;
    const ctl = new AbortController();
    const waitForChange = pollClock(ctl.signal, "typing");
    let expires: ReturnType<typeof setTimeout>;
    function show(active: boolean) {
      clearTimeout(expires);
      setPeer(active ? endpoint : null);
      if (active) expires = setTimeout(() => setPeer(null), 4000);
    }
    window.addEventListener("md:typing-start", () => show(true), { signal: ctl.signal });
    window.addEventListener("md:typing-stop", () => show(false), { signal: ctl.signal });
    async function poll() {
      while (!ctl.signal.aborted) {
        if (!connected()) {
          try {
            const { typing } = await api<{ typing: boolean }>(endpoint, { signal: ctl.signal });
            if (!ctl.signal.aborted && !connected()) show(typing);
          } catch {
            if (!ctl.signal.aborted && !connected()) show(false);
          }
        }
        await waitForChange(connected() || document.hidden ? 15000 : 1300);
      }
    }
    void poll();
    return () => {
      ctl.abort();
      clearTimeout(expires);
      publish(false);
    };
  }, [path, publish]);
  return { typing: !!path && peer === path, publish };
}
