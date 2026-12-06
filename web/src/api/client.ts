// fetch wrapper for the REST API under /api.
// - credentials "include" (JWT cookie of the session)
// - guest view: the public token from ?token= is kept and appended as
//   token=<publicToken> to every request, like your_spotify's axios client
// - admin view: the id of the viewed account is kept and appended as
//   viewAs=<userId> (server checks that the session belongs to an admin)
// - 401 → /login (except on /login itself)
// - error answers {"code": "...", "message": "..."} become an ApiError
import { currentLanguage } from "@/i18n";

export const API_BASE = "/api";

const TOKEN_STORAGE_KEY = "ys-public-token";
const VIEW_AS_STORAGE_KEY = "ys-view-as";

let publicToken: string | null = readStored(TOKEN_STORAGE_KEY);
let viewAs: string | null = readStored(VIEW_AS_STORAGE_KEY);

function readStored(key: string): string | null {
  try {
    return sessionStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeStored(key: string, value: string | null) {
  try {
    if (value) sessionStorage.setItem(key, value);
    else sessionStorage.removeItem(key);
  } catch {
    // storage blocked: memory only
  }
}

/** Current public token of the guest view (null = normal session). */
export function getPublicToken(): string | null {
  return publicToken;
}

/**
 * Sets the public token. It lives in memory (as in your_spotify) and in
 * sessionStorage, so a reload of the same tab stays in the guest view.
 */
export function setPublicToken(token: string | null) {
  publicToken = token && token.length > 0 ? token : null;
  writeStored(TOKEN_STORAGE_KEY, publicToken);
}

/** Id of the account an admin is viewing (null = own account). */
export function getViewAs(): string | null {
  return viewAs;
}

/** Sets the viewed account; kept in sessionStorage like the public token. */
export function setViewAs(userId: string | null) {
  viewAs = userId && userId.length > 0 ? userId : null;
  writeStored(VIEW_AS_STORAGE_KEY, viewAs);
}

type UnauthorizedHandler = () => void;

let onUnauthorized: UnauthorizedHandler = () => {
  if (window.location.pathname !== "/login") {
    window.location.assign("/login");
  }
};

/** Replaces the 401 reaction (the app uses client-side navigation). */
export function setUnauthorizedHandler(handler: UnauthorizedHandler) {
  onUnauthorized = handler;
}

export class ApiError extends Error {
  readonly status: number;
  readonly code: string;

  constructor(status: number, code: string, message: string) {
    super(message || code || `HTTP ${status}`);
    this.name = "ApiError";
    this.status = status;
    this.code = code;
  }
}

export type QueryValue =
  string | number | boolean | Date | null | undefined | (string | number)[];

/**
 * Builds the query string like axios does in your_spotify:
 * Date → ISO string, arrays → key[]=a&key[]=b, null/undefined skipped,
 * plus token=<publicToken> in the guest view and viewAs=<userId> in the admin view.
 */
export function buildQuery(
  params: Record<string, QueryValue> = {},
  token: string | null = publicToken,
  view: string | null = viewAs,
): string {
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value === undefined || value === null) continue;
    if (Array.isArray(value)) {
      for (const v of value) search.append(`${key}[]`, String(v));
    } else if (value instanceof Date) {
      search.append(key, value.toISOString());
    } else {
      search.append(key, String(value));
    }
  }
  if (token) search.set("token", token);
  if (view) search.set("viewAs", view);
  const str = search.toString();
  return str ? `?${str}` : "";
}

export function apiUrl(
  path: string,
  params?: Record<string, QueryValue>,
): string {
  return `${API_BASE}${path}${buildQuery(params)}`;
}

interface RequestOptions {
  method?: "GET" | "POST" | "PUT" | "DELETE";
  params?: Record<string, QueryValue>;
  body?: unknown;
  signal?: AbortSignal;
}

async function parseError(res: Response): Promise<ApiError> {
  let code = "";
  let message = "";
  try {
    const data: unknown = await res.json();
    if (data && typeof data === "object") {
      const d = data as Record<string, unknown>;
      if (typeof d.code === "string") code = d.code;
      // your_spotify used "reason" for Spotify player errors
      else if (typeof d.reason === "string") code = d.reason;
      if (typeof d.message === "string") message = d.message;
    }
  } catch {
    // no JSON body
  }
  return new ApiError(res.status, code, message);
}

export async function request<T>(
  path: string,
  options: RequestOptions = {},
): Promise<T> {
  const { method = "GET", params, body, signal } = options;
  const init: RequestInit = {
    method,
    credentials: "include",
    signal,
    // UI language: the server writes texts on Spotify (archive and restored
    // playlists) in this language.
    headers: { "Accept-Language": currentLanguage() },
  };
  if (body instanceof FormData) {
    init.body = body;
  } else if (body !== undefined) {
    init.body = JSON.stringify(body);
    (init.headers as Record<string, string>)["Content-Type"] =
      "application/json";
  }
  const res = await fetch(apiUrl(path, params), init);
  if (!res.ok) {
    const err = await parseError(res);
    if (res.status === 401) {
      // An invalid public token must not stick: drop it, then go to /login.
      if (publicToken) setPublicToken(null);
      if (viewAs) setViewAs(null);
      onUnauthorized();
    }
    throw err;
  }
  if (res.status === 204) return undefined as T;
  const text = await res.text();
  if (!text) return undefined as T;
  return JSON.parse(text) as T;
}

export const http = {
  get: <T>(
    path: string,
    params?: Record<string, QueryValue>,
    signal?: AbortSignal,
  ) => request<T>(path, { params, signal }),
  post: <T>(path: string, body?: unknown) =>
    request<T>(path, { method: "POST", body }),
  put: <T>(path: string, body?: unknown) =>
    request<T>(path, { method: "PUT", body }),
  delete: <T>(path: string) => request<T>(path, { method: "DELETE" }),
};
