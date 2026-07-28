// Typed fetch client with auth and refresh handling.
// All app data goes through here so we have one place to fix timeouts, retries, error shape.

const API_URL = process.env.NEXT_PUBLIC_API_URL ?? "http://localhost:8080";

export class ApiError extends Error {
  constructor(public status: number, public code: string, message: string) {
    super(message);
    this.name = "ApiError";
  }
}

const ACCESS_KEY = "lumara_access";

export function getAccessToken(): string | null {
  if (typeof window === "undefined") return null;
  return window.localStorage.getItem(ACCESS_KEY);
}

export function setAccessToken(token: string | null) {
  if (typeof window === "undefined") return;
  if (token) window.localStorage.setItem(ACCESS_KEY, token);
  else window.localStorage.removeItem(ACCESS_KEY);
}

type FetchOpts = Omit<RequestInit, "body"> & {
  body?: unknown;
  auth?: boolean;
  query?: Record<string, string | number | boolean | undefined>;
};

export async function apiFetch<T>(path: string, opts: FetchOpts = {}): Promise<T> {
  const { body, auth, query, headers: headerInit, ...rest } = opts;
  const headers = new Headers(headerInit ?? {});
  const init: RequestInit = { ...rest, headers, credentials: "include" };

  if (body !== undefined) {
    headers.set("content-type", "application/json");
    init.body = JSON.stringify(body);
  }
  if (auth !== false) {
    const t = getAccessToken();
    if (t) headers.set("authorization", `Bearer ${t}`);
  }

  let url = `${API_URL}${path}`;
  if (query) {
    const search = new URLSearchParams();
    for (const [k, v] of Object.entries(query)) {
      if (v !== undefined) search.set(k, String(v));
    }
    const qs = search.toString();
    if (qs) url += `?${qs}`;
  }

  const res = await fetch(url, init);

  // Auto-refresh on 401 once.
  if (res.status === 401 && opts.auth !== false && !(opts as any)._retried) {
    const ok = await tryRefresh();
    if (ok) return apiFetch<T>(path, { ...opts, _retried: true } as any);
  }

  const ct = res.headers.get("content-type") ?? "";
  const payload = ct.includes("application/json") ? await res.json() : null;

  if (!res.ok) {
    throw new ApiError(
      res.status,
      (payload as { code?: string } | null)?.code ?? "unknown",
      (payload as { error?: string } | null)?.error ?? res.statusText,
    );
  }
  return payload as T;
}

async function tryRefresh(): Promise<boolean> {
  try {
    const res = await fetch(`${API_URL}/v1/auth/refresh`, {
      method: "POST",
      credentials: "include",
    });
    if (!res.ok) return false;
    const data = await res.json();
    if (data?.access_token) {
      setAccessToken(data.access_token);
      return true;
    }
  } catch {
    /* noop */
  }
  return false;
}

export function oauthStartURL(provider: "google" | "github" | "linkedin", returnTo?: string) {
  const r = returnTo ? `?return_to=${encodeURIComponent(returnTo)}` : "";
  return `${API_URL}/v1/auth/${provider}/start${r}`;
}

/**
 * Uploads a file as multipart/form-data.
 *
 * Kept separate from apiFetch because the browser must set the multipart
 * boundary itself — forcing a content-type here produces a body the server
 * cannot parse.
 */
export async function apiUpload<T>(
  path: string,
  form: FormData,
  opts: { retried?: boolean } = {},
): Promise<T> {
  const headers = new Headers();
  const token = getAccessToken();
  if (token) headers.set("authorization", `Bearer ${token}`);

  const res = await fetch(`${API_URL}${path}`, {
    method: "POST",
    body: form,
    headers,
    credentials: "include",
  });

  if (res.status === 401 && !opts.retried) {
    if (await tryRefresh()) return apiUpload<T>(path, form, { retried: true });
  }

  const ct = res.headers.get("content-type") ?? "";
  const payload = ct.includes("application/json") ? await res.json() : null;
  if (!res.ok) {
    throw new ApiError(
      res.status,
      (payload as { code?: string } | null)?.code ?? "unknown",
      (payload as { error?: string } | null)?.error ?? res.statusText,
    );
  }
  return payload as T;
}

/**
 * Downloads a file from an authenticated endpoint and saves it.
 *
 * A plain link cannot carry the Authorization header, so the bytes are fetched
 * as a blob and handed to a temporary anchor. The object URL is revoked
 * afterwards to avoid leaking the blob for the life of the page.
 */
export async function apiDownload(
  path: string,
  fallbackName: string,
  opts: { retried?: boolean } = {},
): Promise<void> {
  const headers = new Headers();
  const token = getAccessToken();
  if (token) headers.set("authorization", `Bearer ${token}`);

  const res = await fetch(`${API_URL}${path}`, { headers, credentials: "include" });

  if (res.status === 401 && !opts.retried) {
    if (await tryRefresh()) return apiDownload(path, fallbackName, { retried: true });
  }

  if (!res.ok) {
    const ct = res.headers.get("content-type") ?? "";
    const payload = ct.includes("application/json") ? await res.json() : null;
    throw new ApiError(
      res.status,
      (payload as { code?: string } | null)?.code ?? "unknown",
      (payload as { error?: string } | null)?.error ?? "Download failed",
    );
  }

  const blob = await res.blob();
  const url = URL.createObjectURL(blob);
  try {
    const a = document.createElement("a");
    a.href = url;
    a.download = filenameFromDisposition(res.headers.get("content-disposition")) ?? fallbackName;
    document.body.appendChild(a);
    a.click();
    a.remove();
  } finally {
    URL.revokeObjectURL(url);
  }
}

/** Reads the server's suggested filename, preferring the UTF-8 form. */
function filenameFromDisposition(header: string | null): string | undefined {
  if (!header) return undefined;
  const utf8 = /filename\*=UTF-8''([^;]+)/i.exec(header);
  if (utf8?.[1]) {
    try {
      return decodeURIComponent(utf8[1]);
    } catch {
      /* fall through to the plain form */
    }
  }
  return /filename="?([^";]+)"?/i.exec(header)?.[1];
}
