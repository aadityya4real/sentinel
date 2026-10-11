import { createContext, useCallback, useContext, useEffect, useMemo, useState } from 'react';
import type { ReactNode } from 'react';
import { checkBrowserSession, login as loginRequest, logout as logoutRequest } from '@/services/api/auth';
import { queryClient } from '@/lib/queryClient';
import { setCsrfToken } from '@/services/http';

type AuthStatus = 'checking' | 'authenticated' | 'anonymous' | 'unavailable';
type AuthContextValue = { status: AuthStatus; error: string | null; login: (password: string) => Promise<void>; logout: () => Promise<void> };

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const [status, setStatus] = useState<AuthStatus>('checking');
  const [error, setError] = useState<string | null>(null);

  const clearAuthenticatedState = useCallback(() => {
    setCsrfToken(null);
    setStatus('anonymous');
    queryClient.clear();
  }, []);

  useEffect(() => {
    let active = true;
    const onUnauthorized = () => clearAuthenticatedState();
    window.addEventListener('sentinel:unauthorized', onUnauthorized);
    checkBrowserSession()
      .then((authenticated) => { if (active) setStatus(authenticated ? 'authenticated' : 'anonymous'); })
      .catch((reason: unknown) => {
        if (!active) return;
        setError(reason instanceof Error ? reason.message : 'Authentication service is unavailable');
        setStatus('unavailable');
      });
    return () => {
      active = false;
      window.removeEventListener('sentinel:unauthorized', onUnauthorized);
    };
  }, [clearAuthenticatedState]);

  const login = useCallback(async (password: string) => {
    setError(null);
    await loginRequest(password);
    setStatus('authenticated');
  }, []);

  const logout = useCallback(async () => {
    setError(null);
    try {
      await logoutRequest();
    } finally {
      clearAuthenticatedState();
    }
  }, [clearAuthenticatedState]);

  const value = useMemo(() => ({ status, error, login, logout }), [status, error, login, logout]);
  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const value = useContext(AuthContext);
  if (!value) throw new Error('useAuth must be used inside AuthProvider');
  return value;
}
