"use client";
import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { api, ApiError, cognito, getToken, setToken } from "@/lib/api";
import { clearCart } from "@/lib/cart";
import type { Address, PublicConfig, User } from "@/lib/types";

type Session = {
  user: User | null;
  address: Address | null;
  config: PublicConfig | null;
  ready: boolean;
  refresh: () => Promise<void>;
  login: (email: string, name: string, referralCode?: string) => Promise<User>;
  logout: () => void;
};

const Ctx = createContext<Session | null>(null);
export const useSession = () => {
  const v = useContext(Ctx);
  if (!v) throw new Error("useSession outside provider");
  return v;
};

const accountKey = "tiffin.account";

export function resetAccount() {
  clearCart();
  window.localStorage.removeItem(accountKey);
  window.localStorage.setItem("tiffin.logout", String(Date.now()));
}

function accessDenied(error: unknown) {
  return error instanceof ApiError && (error.status === 401 || error.status === 403);
}

async function loadProfile() {
  const read = () => api<{ user: User; picture?: string; address?: Address }>("/me");
  try {
    return await read();
  } catch (error) {
    if (error instanceof ApiError && error.status < 500 && error.status !== 429) throw error;
    await new Promise((resolve) => setTimeout(resolve, 500));
    return read();
  }
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const [user, setUser] = useState<User | null>(null);
  const [address, setAddress] = useState<Address | null>(null);
  const [config, setConfig] = useState<PublicConfig | null>(null);
  const [logoutError, setLogoutError] = useState(false);
  const [profileError, setProfileError] = useState(false);
  const [ready, setReady] = useState(false);

  const refresh = useCallback(async () => {
    if (cognito || getToken()) {
      try {
        const me = await loadProfile();
        const previous = window.localStorage.getItem(accountKey);
        if (previous && previous !== me.user.id) clearCart();
        window.localStorage.setItem(accountKey, me.user.id);
        setUser({ ...me.user, picture: me.picture });
        setAddress(me.address ?? null);
      } catch (error) {
        if (!accessDenied(error)) {
          setProfileError(true);
          return;
        }
        if (!cognito) setToken(null);
        if (window.localStorage.getItem(accountKey)) resetAccount();
        setUser(null);
        setAddress(null);
      }
    }
    setProfileError(false);
    setReady(true);
  }, []);

  useEffect(() => {
    // A login in another tab changes the bearer token for every tab.
    const syncSession = (event: StorageEvent) => {
      if (event.key === null || event.key === accountKey || event.key === "tiffin.token" || event.key === "tiffin.logout") window.location.reload();
    };
    const restore = (event: PageTransitionEvent) => {
      if (event.persisted) window.location.reload();
    };
    window.addEventListener("pageshow", restore);
    window.addEventListener("storage", syncSession);
    // Recheck the kitchen date across midnight, including tabs waking from sleep.
    const controller = new AbortController();
    let latest: PublicConfig | undefined;
    let pending = false;
    async function syncConfig() {
      if (pending || document.hidden) return;
      if (latest && new Date().toLocaleDateString("sv-SE", { timeZone: latest.timezone }) === latest.today) return;
      pending = true;
      try {
        latest = await api<PublicConfig>("/config", { signal: controller.signal });
        if (!controller.signal.aborted) setConfig(latest);
      } catch {
        // Keep the last server date until the next refresh succeeds.
      } finally {
        pending = false;
      }
    }
    void syncConfig();
    const timer = window.setInterval(syncConfig, 30000);
    window.addEventListener("focus", syncConfig);
    document.addEventListener("visibilitychange", syncConfig);
    // eslint-disable-next-line react-hooks/set-state-in-effect
    void refresh();
    return () => {
      controller.abort();
      window.clearInterval(timer);
      window.removeEventListener("focus", syncConfig);
      document.removeEventListener("visibilitychange", syncConfig);
      window.removeEventListener("pageshow", restore);
      window.removeEventListener("storage", syncSession);
    };
  }, [refresh]);

  const login = useCallback(async (email: string, name: string, referralCode?: string) => {
    const res = await api<{ token: string; user: User }>("/auth/dev", { body: { email, name, referral_code: referralCode } });
    setToken(res.token);
    await refresh();
    return res.user;
  }, [refresh]);

  const logout = useCallback(() => {
    if (cognito) {
      void api("/auth/logout", { method: "POST" }).then(() => {
        resetAccount();
        window.location.replace("/login");
      }).catch(() => setLogoutError(true));
      return;
    }
    resetAccount();
    setToken(null);
    setUser(null);
    setAddress(null);
  }, []);

  const value = useMemo(() => ({ user, address, config, ready, refresh, login, logout }), [user, address, config, ready, refresh, login, logout]);
  return <Ctx.Provider value={value}>
    {children}
    {profileError && !logoutError && <div role="alert" className="fixed inset-x-4 bottom-5 z-50 mx-auto flex max-w-md items-center justify-between gap-3 rounded-2xl border border-line bg-white p-4 shadow-xl">
      We couldn’t check your session. Please try again.
      <button className="min-h-11 font-semibold text-brand" onClick={() => void refresh()}>Retry</button>
    </div>}
    {logoutError && <div role="alert" className="fixed inset-x-4 bottom-5 z-50 mx-auto flex max-w-md items-center justify-between gap-3 rounded-2xl border border-line bg-white p-4 shadow-xl">
      Sign out failed. You’re still signed in.
      <button className="min-h-11 font-semibold text-brand" onClick={() => { setLogoutError(false); logout(); }}>Retry</button>
      <button className="min-h-11 text-muted" onClick={() => setLogoutError(false)}>Dismiss</button>
    </div>}
  </Ctx.Provider>;
}
