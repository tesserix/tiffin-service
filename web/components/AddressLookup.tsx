"use client";
import { useEffect, useId, useState } from "react";
import { api } from "@/lib/api";
import { inputCls } from "./ui";

type Suggestion = { line1: string; suburb: string; postcode: string; state: string };
type Props = {
  value: string;
  onChange: (value: string) => void;
  onPick: (item: Suggestion) => void;
  label?: string;
};

export function AddressLookup({ value, onChange, onPick, label = "Street address (required)" }: Props) {
  const id = useId();
  const [query, setQuery] = useState("");
  const [items, setItems] = useState<Suggestion[]>([]);
  const [message, setMessage] = useState("");
  const [active, setActive] = useState(-1);
  const close = () => { setItems([]); setQuery(""); setActive(-1); setMessage(""); };
  const pick = (item: Suggestion) => { close(); onPick(item); };
  useEffect(() => {
    if (query.length < 4) return;
    const controller = new AbortController();
    const timer = setTimeout(async () => {
      try {
        const { suggestions } = await api<{ suggestions: Suggestion[] }>("/me/address/suggest", {
          body: { query }, signal: controller.signal,
        });
        if (controller.signal.aborted) return;
        setItems(suggestions);
        setMessage(suggestions.length ? "" : "No matches. Try including your suburb or enter the address manually.");
      } catch {
        if (!controller.signal.aborted) setMessage("Suggestions unavailable. Enter the address manually.");
      }
    }, 400);
    return () => { clearTimeout(timer); controller.abort(); };
  }, [query]);

  return (
    <div className="relative">
      <label htmlFor={id} className="mb-1 block text-sm font-medium">{label}</label>
      <input id={id} role="combobox" autoComplete="off" aria-autocomplete="list" aria-expanded={!!items.length}
        aria-controls={id + "-options"} aria-activedescendant={active < 0 ? undefined : id + "-" + active}
        maxLength={180} className={inputCls} placeholder="Start typing an Australian address" value={value}
        onBlur={close} onChange={(e) => {
          const text = e.target.value;
          onChange(text);
          close();
          setQuery(text.trim());
        }} onKeyDown={(e) => {
          if (e.key === "Escape") close();
          if (!items.length) return;
          if (e.key === "ArrowDown" || e.key === "ArrowUp") {
            e.preventDefault();
            setActive(e.key === "ArrowDown" ? (active + 1) % items.length : active <= 0 ? items.length - 1 : active - 1);
          }
          if (e.key === "Enter" && active >= 0) { e.preventDefault(); pick(items[active]); }
        }} />
      <ul id={id + "-options"} role="listbox" aria-label="Australian addresses" hidden={!items.length}
        className="absolute inset-x-0 z-40 mt-1 divide-y divide-line rounded-xl border border-line bg-white shadow-lg">
        {items.map((item, i) => (
          <li id={id + "-" + i} key={i} role="option" aria-selected={active === i}
            className="cursor-pointer px-3 py-3 text-sm hover:bg-cream aria-selected:bg-brand-soft"
            onMouseDown={(e) => e.preventDefault()} onClick={() => pick(item)}>
            {item.line1}, {item.suburb} {item.state} {item.postcode}
          </li>
        ))}
      </ul>
      {message && <p role="status" className="mt-1 text-sm text-muted">{message}</p>}
    </div>
  );
}
