import * as SecureStore from "expo-secure-store";

export const API_URL = "https://mothersden.fe3dr.com";
const staffURL = "https://admin-mothersden.fe3dr.com";
let expire: (() => void) | undefined;
export function onExpiry(callback?: () => void) {
  expire = callback;
}
const TOKEN_KEY = "mothersden.mobile.session";

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export const getToken = () => SecureStore.getItemAsync(TOKEN_KEY);
export const setToken = (t: string | null) => (t ? SecureStore.setItemAsync(TOKEN_KEY, t) : SecureStore.deleteItemAsync(TOKEN_KEY));
export function mediaUrl(key: string) {
  const dish = /^md27-([a-z0-9]+)(?:-0-[a-f0-9]+)?\.jpg$/.exec(key)?.[1];
  const covers = "biryani dal egg eggcurry goat jamun kasha masala pickle raita rice canb3 chicken gobi dum chapati".split(" ");
  return dish && covers.includes(dish) ? `${API_URL}/dishes/${dish}.webp` : `${API_URL}/media/${key}`;
}

export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const origin = path.startsWith("/admin/") ? staffURL : API_URL;
  const headers: Record<string, string> = { "X-Mothersden": "1", Origin: origin };
  const token = path.startsWith("/auth/") || ["/menu", "/config", "/rewards"].includes(path) ? null : await getToken();
  if (token) headers["X-MD-Mobile"] = token;
  if (init.body !== undefined) headers["Content-Type"] = "application/json";
  let res: Response;
  try {
    res = await fetch(`${origin}/api/v1${path}`, {
      credentials: "omit",
      method: init.method ?? (init.body !== undefined ? "POST" : "GET"),
      headers,
      body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
    });
  } catch {
    throw new ApiError(0, "Can't reach the server. Check your connection and try again.");
  }
  if (res.status === 401 && token && token === await getToken()) expire?.();
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, data.error ?? "Something went wrong");
  return data as T;
}
