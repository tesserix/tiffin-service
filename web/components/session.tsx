"use client";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, cognito, getToken, setToken } from "@/lib/api";
import type { Address, PublicConfig, User } from "@/lib/types";

type Session = {
  user: User | null;
  address: Address | null;
  config: PublicConfig | null;
  ready: boolean;
  refresh: () => Promise<void>;
  login: (email: string, name: string) => Promise<User>;
  logout: () => void;
};

const Ctx = createContext<Session | null>(null);
export const useSession = () => {
  const v = useContext(Ctx);
  if (!v) throw new Error("useSession outside provider");
  return v;
};

export function SessionProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [address, setAddress] = useState<Address | null>(null);
  const [config, setConfig] = useState<PublicConfig | null>(null);
  const [ready, setReady] = useState(false);

  const refresh = useCallback(async () => {
    if (cognito || getToken()) {
      try {
        const me = await api<{ user: User; picture?: string; address?: Address }>("/me");
        setUser({ ...me.user, picture: me.picture });
        setAddress(me.address ?? null);
      } catch {
        if (!cognito) setToken(null);
        setUser(null);
        setAddress(null);
      }
    }
    setReady(true);
  }, []);

  useEffect(() => {
    // A login in another tab changes the bearer token for every tab.
    const syncSession = (event: StorageEvent) => {
      if (event.key === null || event.key === "tiffin.token" || event.key === "tiffin.logout") window.location.reload();
    };
    window.addEventListener("storage", syncSession);
    api<PublicConfig>("/config").then(setConfig).catch(() => undefined);
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void refresh();
    return () => window.removeEventListener("storage", syncSession);
  }, [refresh]);

  const login = useCallback(async (email: string, name: string) => {
    const res = await api<{ token: string; user: User }>("/auth/dev", { body: { email, name } });
    setToken(res.token);
    await refresh();
    return res.user;
  }, [refresh]);

  const logout = useCallback(() => {
    if (cognito) {
      void api("/auth/logout", { method: "POST" }).then(() => {
        window.localStorage.setItem("tiffin.logout", String(Date.now()));
        window.location.replace("/login");
      }).catch(() => window.alert("Sign out failed. Please try again."));
      return;
    }
    setToken(null);
    setUser(null);
    setAddress(null);
  }, []);

  const value = useMemo(() => ({ user, address, config, ready, refresh, login, logout }), [user, address, config, ready, refresh, login, logout]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
