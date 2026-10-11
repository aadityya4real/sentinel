import { API_URL, USE_MOCK_DATA } from '@/config/env';
import type { ApiError } from '@/types/api';

export class ApiClientError extends Error {
  code: string;
  status: number;

  constructor(code: string, message: string, status: number) {
    super(message);
    this.code = code;
    this.status = status;
    this.name = 'ApiClientError';
  }
}

let csrfToken: string | null = null;

export function setCsrfToken(token: string | null): void {
  csrfToken = token;
}

function notifyUnauthorized(path: string): void {
  if (path.startsWith('/api/v1/auth/')) return;
  window.dispatchEvent(new Event('sentinel:unauthorized'));
}

async function responseError(res: Response, path: string): Promise<ApiClientError> {
  let code = 'request_failed';
  let message = `Request failed (${res.status})`;
  try {
    const body = (await res.json()) as ApiError;
    code = body.error?.code ?? code;
    message = body.error?.message ?? message;
  } catch {
    // Keep the status-based message when the server did not return JSON.
  }
  if (res.status === 401) notifyUnauthorized(path);
  return new ApiClientError(code, message, res.status);
}

function buildUrl(path: string, params?: Record<string, string | number | undefined>): string {
  const base = API_URL ? `${API_URL}${path}` : path;
  if (!params) return base;
  const search = new URLSearchParams();
  for (const [key, value] of Object.entries(params)) {
    if (value !== undefined && value !== '') search.set(key, String(value));
  }
  const qs = search.toString();
  return qs ? `${base}?${qs}` : base;
}

export async function apiGet<T>(path: string, params?: Record<string, string | number | undefined>): Promise<T> {
  const res = await fetch(buildUrl(path, params), { credentials: 'include' });
  if (!res.ok) {
    throw await responseError(res, path);
  }
  return res.json();
}

export async function apiPost<T>(path: string, body: unknown): Promise<T> {
  const base = API_URL ? `${API_URL}${path}` : path;
  const isLogin = path === '/api/v1/auth/login';
  if (!isLogin && !csrfToken) {
    const csrfResponse = await fetch(API_URL ? `${API_URL}/api/v1/auth/csrf` : '/api/v1/auth/csrf', { credentials: 'include' });
    if (!csrfResponse.ok) throw await responseError(csrfResponse, '/api/v1/auth/csrf');
    csrfToken = ((await csrfResponse.json()) as { csrf_token: string }).csrf_token;
  }
  const headers: Record<string, string> = { 'Content-Type': 'application/json' };
  if (csrfToken && !isLogin) headers['X-CSRF-Token'] = csrfToken;
  const res = await fetch(base, {
    method: 'POST',
    credentials: 'include',
    headers,
    body: JSON.stringify(body),
  });
  if (!res.ok) {
    throw await responseError(res, path);
  }
  return res.json();
}

export { USE_MOCK_DATA };
