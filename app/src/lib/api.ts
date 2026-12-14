// The only place the app talks HTTP. Screens call api.get/post/... with types
// from lib/types. Every POST that creates something passes an idempotency key
// (create it once per user action with newKey(), reuse it on retry).
import { Platform } from 'react-native';

const DEFAULT_URL =
  process.env.EXPO_PUBLIC_API_URL ?? (Platform.OS === 'android' ? 'http://10.0.2.2:8080' : 'http://localhost:8080');

let baseUrl = DEFAULT_URL;
let token: string | null = null;
let onUnauthorized: (() => void) | null = null;

export const apiConfig = {
  get baseUrl() {
    return baseUrl;
  },
  setBaseUrl(url: string) {
    baseUrl = url.replace(/\/+$/, '') || DEFAULT_URL;
  },
  get token() {
    return token;
  },
  setToken(t: string | null) {
    token = t;
  },
  onUnauthorized(fn: () => void) {
    onUnauthorized = fn;
  },
  defaultUrl: DEFAULT_URL,
};

export class ApiError extends Error {
  constructor(
    public status: number,
    message: string,
  ) {
    super(message);
  }
  /** 409: the record changed under you — re-fetch and retry. */
  get isConflict() {
    return this.status === 409;
  }
}

/** A fresh idempotency key. Create once per user action; reuse it when retrying. */
export function newKey(): string {
  const c = globalThis.crypto as Crypto | undefined;
  if (c?.randomUUID) return c.randomUUID();
  return `${Date.now().toString(36)}-${Math.random().toString(36).slice(2)}-${Math.random().toString(36).slice(2)}`;
}

type Opts = { idempotencyKey?: string };

async function request<T>(method: string, path: string, body?: unknown, opts: Opts = {}): Promise<T> {
  const headers: Record<string, string> = {};
  if (token) headers.Authorization = `Bearer ${token}`;
  if (opts.idempotencyKey) headers['Idempotency-Key'] = opts.idempotencyKey;
  let payload: BodyInit | undefined;
  if (body instanceof FormData) payload = body;
  else if (body !== undefined) {
    headers['Content-Type'] = 'application/json';
    payload = JSON.stringify(body);
  }
  let res: Response;
  try {
    res = await fetch(baseUrl + path, { method, headers, body: payload });
  } catch {
    throw new ApiError(0, `Cannot reach server at ${baseUrl}`);
  }
  if (res.status === 401 && token) onUnauthorized?.();
  const text = await res.text();
  const data = text ? safeJson(text) : undefined;
  if (!res.ok) {
    const msg = (data as { error?: string } | undefined)?.error ?? `HTTP ${res.status}`;
    throw new ApiError(res.status, msg);
  }
  return data as T;
}

function safeJson(t: string): unknown {
  try {
    return JSON.parse(t);
  } catch {
    return t;
  }
}

export const api = {
  get: <T>(path: string) => request<T>('GET', path),
  post: <T>(path: string, body?: unknown, opts?: Opts) => request<T>('POST', path, body ?? {}, opts),
  put: <T>(path: string, body?: unknown) => request<T>('PUT', path, body ?? {}),
  patch: <T>(path: string, body: unknown) => request<T>('PATCH', path, body),
  del: <T>(path: string) => request<T>('DELETE', path),
  /** Multipart upload of a local image (uri from expo-image-picker). */
  async upload<T>(path: string, uri: string, field = 'image', mimeType = 'image/jpeg'): Promise<T> {
    const form = new FormData();
    if (Platform.OS === 'web') {
      const blob = await (await fetch(uri)).blob();
      form.append(field, blob, 'upload.jpg');
    } else {
      // React Native's FormData accepts {uri, name, type}.
      form.append(field, { uri, name: 'upload.jpg', type: mimeType } as unknown as Blob);
    }
    return request<T>('POST', path, form);
  },
  /** Absolute URL for things opened outside fetch (invoice HTML, QR sheet, KYC image). */
  url(path: string, withToken = false): string {
    const sep = path.includes('?') ? '&' : '?';
    return baseUrl + path + (withToken && token ? `${sep}token=${encodeURIComponent(token)}` : '');
  },
};

/** Query-string helper that drops undefined/empty values. */
export function qs(params: Record<string, string | number | boolean | undefined>): string {
  const p = Object.entries(params).filter(([, v]) => v !== undefined && v !== '');
  return p.length ? '?' + p.map(([k, v]) => `${k}=${encodeURIComponent(String(v))}`).join('&') : '';
}
