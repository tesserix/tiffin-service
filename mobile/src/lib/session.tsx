import { createContext, useCallback, useContext, useEffect, useMemo, useState, type ReactNode } from "react";
import { openAuthSessionAsync } from "expo-web-browser";
import { callbackCode, callbackURI } from "./portal";
import { api, getToken, setToken, onExpiry } from "./api";
import type { Address, PublicConfig, User } from "./types";

type Session = {
  user: User | null; address: Address | null; config: PublicConfig | null; ready: boolean;
  refresh: () => Promise<void>; login: (referralCode?: string) => Promise<void>; logout: () => Promise<void>;
};

const Ctx = createContext<Session | null>(null);
export const useSession = () => {
  const v = useContext(Ctx);
  if (!v) throw new Error("useSession outside provider");
  return v;
};

type Profile = { user: User; address?: Address };

async function loadProfile() {
  if (!(await getToken())) return null;
  try {
    return await api<Profile>("/me");
  } catch {
    await setToken(null);
    return null;
  }
}

export function SessionProvider({ children }: { children: ReactNode }) {
  const [profile, setProfile] = useState<Profile | null>();
  const [config, setConfig] = useState<PublicConfig | null>(null);
  const user = profile?.user ?? null;
  const address = profile?.address ?? null;
  const ready = profile !== undefined;
  const refresh = useCallback(() => loadProfile().then(setProfile), []);

  useEffect(() => {
    api<PublicConfig>("/config").then(setConfig).catch(() => undefined);
    void refresh();
  }, [refresh]);

  const login = useCallback(async (referralCode?: string) => {
    const flow = await api<{ url: string; state: string; verifier: string }>("/auth/mobile/start", { method: "POST" });
    if (!flow.url.startsWith("https://login.fe3dr.com/oauth2/authorize?")) throw new Error("Invalid sign-in provider");
    const result = await openAuthSessionAsync(flow.url, callbackURI, { preferEphemeralSession: true });
    if (result.type !== "success") return;
    const code = callbackCode(result.url, flow.state);
    const res = await api<{ token: string }>("/auth/mobile/exchange", { body: { code, verifier: flow.verifier, referral_code: referralCode } });
    await setToken(res.token);
    await refresh();
  }, [refresh]);

  const logout = useCallback(async () => {
    await setToken(null);
    setProfile(null);
  }, []);

  useEffect(() => {
    onExpiry(() => { void logout(); });
    return () => onExpiry();
  }, [logout]);

  const value = useMemo(() => ({ user, address, config, ready, refresh, login, logout }), [user, address, config, ready, refresh, login, logout]);
  return <Ctx.Provider value={value}>{children}</Ctx.Provider>;
}
