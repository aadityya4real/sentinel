import { API_URL } from '@/config/env';
import { apiPost, setCsrfToken, ApiClientError } from '@/services/http';

type LoginResponse = { authenticated: true; csrf_token: string };

function apiURL(path: string): string {
  return API_URL ? `${API_URL}${path}` : path;
}

export async function checkBrowserSession(): Promise<boolean> {
  const response = await fetch(apiURL('/api/v1/auth/session'), { credentials: 'include' });
  if (response.status === 401) {
    setCsrfToken(null);
    return false;
  }
  if (!response.ok) throw new ApiClientError('session_check_failed', 'Could not verify the administrator session', response.status);

  const csrfResponse = await fetch(apiURL('/api/v1/auth/csrf'), { credentials: 'include' });
  if (!csrfResponse.ok) throw new ApiClientError('csrf_setup_failed', 'Could not initialize request verification', csrfResponse.status);
  const csrf = (await csrfResponse.json()) as { csrf_token: string };
  setCsrfToken(csrf.csrf_token);
  return true;
}

export async function login(password: string): Promise<void> {
  const result = await apiPost<LoginResponse>('/api/v1/auth/login', { password });
  setCsrfToken(result.csrf_token);
}

export async function logout(): Promise<void> {
  try {
    await apiPost('/api/v1/auth/logout', {});
  } finally {
    setCsrfToken(null);
  }
}
