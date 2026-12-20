import AsyncStorage from "@react-native-async-storage/async-storage";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";

export type Cart = Record<string, Record<string, number>>;
const KEY = "tiffin.cart";

type CartApi = {
  cart: Cart; meals: number;
  setQty: (date: string, itemId: string, qty: number) => void;
  prune: (valid: Set<string>) => void;
  clear: () => void;
};

const Ctx = createContext<CartApi | null>(null);
export const useCart = () => {
  const v = useContext(Ctx);
  if (!v) throw new Error("useCart outside provider");
  return v;
};

export function CartProvider({ children }: { children: ReactNode }) {
  const [cart, setCart] = useState<Cart>({});
  const [loaded, setLoaded] = useState(false);

  useEffect(() => {
    AsyncStorage.getItem(KEY).then((raw) => raw && setCart(JSON.parse(raw) as Cart)).finally(() => setLoaded(true));
  }, []);
  useEffect(() => {
    if (loaded) void AsyncStorage.setItem(KEY, JSON.stringify(cart));
  }, [cart, loaded]);

  const setQty = useCallback((date: string, itemId: string, qty: number) => {
    setCart((cur) => {
      const day = { ...cur[date] };
      if (qty <= 0) delete day[itemId];
      else day[itemId] = Math.min(qty, 20);
      const next = { ...cur, [date]: day };
      if (Object.keys(day).length === 0) delete next[date];
      return next;
    });
  }, []);
  const prune = useCallback((valid: Set<string>) => {
    setCart((cur) => {
      const keep = Object.keys(cur).filter((d) => valid.has(d));
      return keep.length === Object.keys(cur).length ? cur : Object.fromEntries(keep.map((d) => [d, cur[d]]));
    });
  }, []);
  const clear = useCallback(() => setCart({}), []);
  const meals = useMemo(() => Object.values(cart).reduce((n, d) => n + Object.values(d).reduce((a, b) => a + b, 0), 0), [cart]);
  const value = useMemo(() => ({ cart, meals, setQty, prune, clear }), [cart, meals, setQty, prune, clear]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
