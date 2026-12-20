"use client";
import { useEffect, useRef, useState } from "react";

const preference = "tiffin.notificationSound";

export function useChime(latest: number | undefined) {
  const [enabled, setEnabled] = useState(
    () => typeof window === "undefined" || localStorage.getItem(preference) !== "off",
  );
  const audio = useRef<AudioContext | null>(null);
  const previous = useRef<number | undefined>(undefined);
  useEffect(() => {
    function unlock() {
      if (!window.AudioContext) return;
      const ctx = (audio.current ??= new AudioContext());
      if (ctx.state === "suspended") void ctx.resume().catch(() => {});
    }
    window.addEventListener("click", unlock);
    window.addEventListener("keydown", unlock);
    return () => {
      window.removeEventListener("click", unlock);
      window.removeEventListener("keydown", unlock);
      void audio.current?.close();
      audio.current = null;
    };
  }, []);
  useEffect(() => {
    const before = previous.current;
    previous.current = latest;
    const ctx = audio.current;
    if (!enabled || before === undefined || !latest || latest <= before || ctx?.state !== "running") return;
    const t = ctx.currentTime;
    const tone = ctx.createOscillator();
    const volume = ctx.createGain();
    tone.frequency.setValueAtTime(660, t);
    tone.frequency.setValueAtTime(880, t + 0.11);
    volume.gain.setValueAtTime(0, t);
    volume.gain.linearRampToValueAtTime(0.08, t + 0.015);
    volume.gain.exponentialRampToValueAtTime(0.0001, t + 0.45);
    tone.connect(volume).connect(ctx.destination);
    tone.start(t);
    tone.stop(t + 0.46);
  }, [enabled, latest]);
  return {
    enabled,
    toggle: () => {
      localStorage.setItem(preference, enabled ? "off" : "on");
      setEnabled(!enabled);
    },
  };
}
