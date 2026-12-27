import { useEffect, useState } from "react";
import { api } from "./api";
import type { MenuDay } from "./types";

export function useStorefrontMenu() {
  const [days, setDays] = useState<MenuDay[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    let pending = false;
    async function refresh() {
      if (pending || document.hidden) return;
      pending = true;
      try {
        const result = await api<{ days: MenuDay[] }>("/menu", { signal: controller.signal });
        if (!controller.signal.aborted) {
          setDays(result.days);
          setError(null);
        }
      } catch (e) {
        if (!controller.signal.aborted) setError((e as Error).message);
      } finally {
        pending = false;
      }
    }
    void refresh();
    const timer = window.setInterval(refresh, 30000);
    document.addEventListener("visibilitychange", refresh);
    window.addEventListener("focus", refresh);
    return () => {
      controller.abort();
      window.clearInterval(timer);
      document.removeEventListener("visibilitychange", refresh);
      window.removeEventListener("focus", refresh);
    };
  }, []);
  return { days, error };
}
