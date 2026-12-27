"use client";
import { useCallback, useEffect, useRef, useState } from "react";
import { api } from "./api";
import type { DayContact } from "./types";

// A reveal lasts for one foreground view and never goes to persistent storage.
export function useContact(view: string) {
  const [entry, setEntry] = useState<{ view: string; id: string; detail: DayContact }>();
  const sequence = useRef(0);
  const hide = useCallback(() => {
    sequence.current++;
    setEntry(undefined);
  }, []);
  useEffect(() => {
    const leave = () => { if (document.hidden) hide(); };
    document.addEventListener("visibilitychange", leave);
    window.addEventListener("pagehide", hide);
    return () => {
      sequence.current++;
      document.removeEventListener("visibilitychange", leave);
      window.removeEventListener("pagehide", hide);
    };
  }, [hide, view]);
  useEffect(() => {
    if (!entry) return;
    const timer = setTimeout(hide, 60000);
    return () => clearTimeout(timer);
  }, [entry, hide]);
  async function open(id: string) {
    hide();
    const request = sequence.current;
    const detail = await api<DayContact>(`/admin/queue/${id}/contact`, { body: {} });
    if (request === sequence.current && !document.hidden) setEntry({ view, id, detail });
  }
  const revealed: Record<string, DayContact> = view && entry?.view === view ? { [entry.id]: entry.detail } : {};
  return { revealed, open, hide };
}
