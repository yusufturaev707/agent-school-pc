// Backend bilan ishlash uchun yagona joy: token qo'shish, xatolarni bir xil qayta ishlash.

const TOKEN_KEY = "school-agent.token";

export const tokenStore = {
  get: () => localStorage.getItem(TOKEN_KEY),
  set: (token: string) => localStorage.setItem(TOKEN_KEY, token),
  clear: () => localStorage.removeItem(TOKEN_KEY),
};

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
}

/** 401 bo'lganda chaqiriladi (AuthProvider o'rnatadi) — foydalanuvchini login sahifasiga qaytaradi. */
let onUnauthorized: () => void = () => {};
export function setUnauthorizedHandler(fn: () => void) {
  onUnauthorized = fn;
}

type QueryValue = string | number | boolean | null | undefined;

/** {a: 1, b: undefined} -> "?a=1" (bo'sh qiymatlar tashlab yuboriladi) */
export function qs(params: Record<string, QueryValue>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== null && value !== "") search.set(key, String(value));
  }
  const s = search.toString();
  return s ? `?${s}` : "";
}

/** Ko'p qiymatli parametrlar: {cpu_vendor: ["Intel", "AMD"], q: "pc"} -> "?cpu_vendor=Intel&cpu_vendor=AMD&q=pc" */
export function qsMulti(params: Record<string, QueryValue | readonly string[]>): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (Array.isArray(value)) value.forEach((v) => v !== "" && search.append(key, v));
    else if (value !== undefined && value !== null && value !== "") search.set(key, String(value));
  }
  const s = search.toString();
  return s ? `?${s}` : "";
}

export async function api<T>(path: string, init: { method?: string; body?: unknown } = {}): Promise<T> {
  const headers: Record<string, string> = {};
  const token = tokenStore.get();
  if (token) headers.Authorization = `Bearer ${token}`;
  if (init.body !== undefined) headers["Content-Type"] = "application/json";

  const resp = await fetch(path, {
    method: init.method ?? "GET",
    headers,
    body: init.body !== undefined ? JSON.stringify(init.body) : undefined,
  });

  if (resp.status === 401) {
    onUnauthorized();
    throw new ApiError(401, "Sessiya tugagan, qayta kiring");
  }
  if (!resp.ok) {
    throw new ApiError(resp.status, await errorText(resp));
  }
  if (resp.status === 204) return undefined as T;
  return (await resp.json()) as T;
}

async function errorText(resp: Response): Promise<string> {
  try {
    const body = await resp.json();
    // Server xatolari: {"detail": "..."} (ro'yxat ko'rinishi ham qo'llab-quvvatlanadi)
    if (typeof body.detail === "string") return body.detail;
    if (Array.isArray(body.detail)) return body.detail.map((d: { msg: string }) => d.msg).join("; ");
  } catch {
    /* JSON emas */
  }
  return `Server xatosi (${resp.status})`;
}
