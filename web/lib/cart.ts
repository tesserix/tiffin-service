"use client";
import { useSyncExternalStore } from "react";

export type Cart = Record<string, Record<string, number>>;

const KEY = "tiffin.cart";
const empty: Cart = {};
let state: Cart | null = null;
const listeners = new Set<() => void>();

function load(): Cart {
  if (state) return state;
  try {
    state = JSON.parse(window.localStorage.getItem(KEY) ?? "{}") as Cart;
  } catch {
    state = {};
  }
  return state;
}

function commit(next: Cart) {
  state = next;
  window.localStorage.setItem(KEY, JSON.stringify(next));
  listeners.forEach((l) => l());
}

const subscribe = (l: () => void) => {
  listeners.add(l);
  return () => listeners.delete(l);
};

export const useCart = () => useSyncExternalStore(subscribe, load, () => empty);

export function setQty(date: string, itemId: string, qty: number) {
  const next: Cart = { ...load(), [date]: { ...load()[date] } };
  if (qty <= 0) delete next[date][itemId];
  else next[date][itemId] = Math.min(qty, 20);
  if (Object.keys(next[date]).length === 0) delete next[date];
  commit(next);
}

export function addBulk(itemId: string, qty: number, dates: string[]) {
  const next: Cart = { ...load() };
  for (const d of dates) next[d] = { ...next[d], [itemId]: qty };
  commit(next);
}

export function pruneCart(validDates: Set<string>) {
  const cur = load();
  const keep = Object.keys(cur).filter((d) => validDates.has(d));
  if (keep.length !== Object.keys(cur).length) commit(Object.fromEntries(keep.map((d) => [d, cur[d]])));
}

export const clearCart = () => commit({});

export const cartLines = (cart: Cart) =>
  Object.entries(cart)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([date, items]) => ({ date, lines: Object.entries(items).map(([item_id, qty]) => ({ item_id, qty })) }));
