import { useEffect, useState } from "react";
import { api } from "./api";
import type { MenuDay } from "./types";

type MenuResponse = { days: MenuDay[]; community?: { customers: number; orders?: number } };

export function useStorefrontMenu() {
  const [menu, setMenu] = useState<MenuResponse | null>(null);
  const [error, setError] = useState<string | null>(null);
  useEffect(() => {
    const controller = new AbortController();
    let pending = false;
    async function refresh() {
      if (pending || document.hidden) return;
      pending = true;
      try {
        const result = await api<MenuResponse>("/menu", { signal: controller.signal });
        if (!controller.signal.aborted) {
          setMenu(result);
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
  return { days: menu?.days ?? null, community: menu?.community, error };
}
