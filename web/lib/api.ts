const TOKEN_KEY = "tiffin.token";
export const cognito = process.env.NEXT_PUBLIC_AUTH_MODE === "cognito";
// Leave room for API Gateway's base64 envelope in Lambda's 6 MiB request.
export const photoLimit = cognito ? 4 : 5;
export const photoTooLarge = (file: File) => file.size > photoLimit * 1024 * 1024;

export class ApiError extends Error {
  constructor(public status: number, message: string) {
    super(message);
  }
}

export const getToken = () => (typeof window === "undefined" ? null : window.localStorage.getItem(TOKEN_KEY));
export const setToken = (t: string | null) => {
  if (t) window.localStorage.setItem(TOKEN_KEY, t);
  else window.localStorage.removeItem(TOKEN_KEY);
};

export function requestHeaders() {
  const headers: Record<string, string> = {};
  const token = cognito ? null : getToken();
  if (cognito) headers["X-Mothersden"] = "1";
  if (token) headers.Authorization = `Bearer ${token}`;
  return headers;
}

export async function api<T>(path: string, init: { method?: string; body?: unknown; form?: FormData; signal?: AbortSignal } = {}): Promise<T> {
  const headers = requestHeaders();
  if (init.body !== undefined) headers["Content-Type"] = "application/json";
  const res = await fetch(`/api/v1${path}`, {
    method: init.method ?? (init.body !== undefined || init.form ? "POST" : "GET"),
    headers,
    signal: init.signal,
    body: init.form ?? (init.body !== undefined ? JSON.stringify(init.body) : undefined),
  });
  if (res.status === 204) return undefined as T;
  const data = await res.json().catch(() => ({}));
  if (!res.ok) throw new ApiError(res.status, data.error ?? "Something went wrong");
  return data as T;
}

// Keep only an opaque retry key and digest. A successful checkout retires the key.
export async function placeOrder(path: string, customer: string, body: object) {
  const bytes = new TextEncoder().encode(JSON.stringify([path, customer, body]));
  const digest = new Uint8Array(await crypto.subtle.digest("SHA-256", bytes));
  const key = "md.checkout." + Array.from(digest, (b) => b.toString(16).padStart(2, "0")).join("");
  const request_id = localStorage.getItem(key) || crypto.randomUUID();
  localStorage.setItem(key, request_id);
  const order = await api<{ id: string }>(path, { body: { ...body, request_id } });
  localStorage.removeItem(key);
  return order.id;
}

export async function downloadFile(path: string, filename: string) {
  const headers = new Headers();
  if (cognito) headers.set("X-Mothersden", "1");
  else headers.set("Authorization", "Bearer " + getToken());
  const response = await fetch("/api/v1" + path, { headers, cache: "no-store" });
  if (!response.ok) throw new Error("Download unavailable. Please refresh and try again.");
  const link = document.createElement("a");
  const signed = response.headers.get("content-type")?.includes("application/json");
  if (signed) {
    const { url } = await response.json();
    const target = new URL(url);
    if (target.protocol !== "https:" || !target.hostname.endsWith(".amazonaws.com")) throw new Error("Invalid download location.");
    link.href = target.href;
    link.referrerPolicy = "no-referrer";
  } else {
    link.href = URL.createObjectURL(await response.blob());
  }
  link.download = filename;
  link.click();
  if (!signed) setTimeout(() => URL.revokeObjectURL(link.href), 30000);
}
