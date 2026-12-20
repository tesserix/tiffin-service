"use client";
import { useCallback, useEffect, useRef, useState } from "react";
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
        void api(path, { body: { typing: true } }).catch(() => {});
      } else stop();
      function stop() {
        if (!last.current || !path) return;
        last.current = 0;
        void api(path, { body: { typing: false } }).catch(() => {});
      }
    },
    [path],
  );
  useEffect(() => {
    if (!path) return;
    const endpoint = path;
    const ctl = new AbortController();
    let timer: ReturnType<typeof setTimeout>;
    async function poll() {
      try {
        const { typing } = await api<{ typing: boolean }>(endpoint, { signal: ctl.signal });
        if (!ctl.signal.aborted) setPeer(typing ? endpoint : null);
      } catch {
        if (!ctl.signal.aborted) setPeer(null);
      }
      if (!ctl.signal.aborted) timer = setTimeout(poll, 800);
    }
    void poll();
    return () => {
      ctl.abort();
      clearTimeout(timer);
      publish(false);
    };
  }, [path, publish]);
  return { typing: !!path && peer === path, publish };
}
