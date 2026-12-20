"use client";
import { useSyncExternalStore } from "react";

export type Cart = Record<string, Record<string, number>>;

// A cart key is the item id, plus "@size" for a sized thali.
export const cartKey = (id: string, size?: string) => (size ? `${id}@${size}` : id);
export const parseKey = (key: string) => {
  const [item_id, size] = key.split("@");
  return { item_id, size };
};

function createStore(key: string, maxQty: number) {
  const empty: Cart = {};
  let state: Cart | null = null;
  const listeners = new Set<() => void>();

  const load = (): Cart => {
    if (state) return state;
    try {
      state = JSON.parse(window.localStorage.getItem(key) ?? "{}") as Cart;
    } catch {
      state = {};
    }
    return state;
  };
  const commit = (next: Cart) => {
    state = next;
    window.localStorage.setItem(key, JSON.stringify(next));
    listeners.forEach((l) => l());
  };
  const subscribe = (l: () => void) => {
    listeners.add(l);
    return () => listeners.delete(l);
  };
  return {
    use: () => useSyncExternalStore(subscribe, load, () => empty),
    setQty(date: string, id: string, qty: number) {
      const next: Cart = { ...load(), [date]: { ...load()[date] } };
      if (qty <= 0) delete next[date][id];
      else next[date][id] = Math.min(qty, maxQty);
      if (Object.keys(next[date]).length === 0) delete next[date];
      commit(next);
    },
    addBulk(id: string, qty: number, dates: string[]) {
      const next: Cart = { ...load() };
      for (const d of dates) next[d] = { ...next[d], [id]: qty };
      commit(next);
    },
    prune(valid: Set<string>) {
      const cur = load();
      const keep = Object.keys(cur).filter((d) => valid.has(d));
      if (keep.length !== Object.keys(cur).length) commit(Object.fromEntries(keep.map((d) => [d, cur[d]])));
    },
    clear: () => commit({}),
  };
}

const meals = createStore("tiffin.cart", 20);
const rewards = createStore("tiffin.rewards", 10);

export const useCart = meals.use;
export const setQty = meals.setQty;
export const addBulk = meals.addBulk;
export const useRewardCart = rewards.use;
export const setRewardQty = rewards.setQty;

export function pruneCart(validDates: Set<string>) {
  meals.prune(validDates);
  rewards.prune(validDates);
}

export function clearCart() {
  meals.clear();
  rewards.clear();
}

export const cartLines = (cart: Cart, rewardCart: Cart = {}) =>
  Object.entries(cart)
    .sort(([a], [b]) => a.localeCompare(b))
    .map(([date, items]) => ({
      date,
      lines: Object.entries(items).map(([key, qty]) => ({ ...parseKey(key), qty })),
      rewards: Object.entries(rewardCart[date] ?? {}).map(([reward_id, qty]) => ({ reward_id, qty })),
    }));
