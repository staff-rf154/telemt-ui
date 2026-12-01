import { createContext, useCallback, useContext, useEffect, useMemo, type ReactNode } from 'react';
import { useQuery, useQueryClient } from '@tanstack/react-query';
import { api, setCsrfToken } from '../api/client';
import type { AuthStatus, MeResponse } from '../api/types';

type AuthContextValue = {
  status?: AuthStatus;
  me?: MeResponse;
  isLoading: boolean;
  isAuthenticated: boolean;
  isAdmin: boolean;
  login: (username: string, password: string, totpCode?: string) => Promise<MeResponse>;
  setup: (username: string, password: string) => Promise<MeResponse>;
  logout: () => Promise<void>;
  refresh: () => Promise<void>;
  applyMe: (me: MeResponse) => void;
};

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const queryClient = useQueryClient();

  const statusQuery = useQuery({
    queryKey: ['auth-status'],
    queryFn: () => api.get<AuthStatus>('/api/auth/status'),
    retry: false,
    staleTime: 30_000,
  });

  const authenticated = Boolean(statusQuery.data?.authenticated);
  const meQuery = useQuery({
    queryKey: ['me'],
    queryFn: () => api.get<MeResponse>('/api/auth/me'),
    enabled: authenticated,
    retry: false,
    staleTime: 30_000,
  });

  const applyMe = useCallback(
    (me: MeResponse) => {
      queryClient.setQueryData(['me'], me);
      queryClient.setQueryData<AuthStatus>(['auth-status'], {
        setup_required: false,
        authenticated: true,
        user: me.user,
        csrf_token: me.csrf_token,
      });
      setCsrfToken(me.csrf_token);
    },
    [queryClient],
  );

  useEffect(() => {
    if (meQuery.data?.csrf_token) {
      setCsrfToken(meQuery.data.csrf_token);
    } else if (statusQuery.data?.csrf_token) {
      setCsrfToken(statusQuery.data.csrf_token);
    }
  }, [meQuery.data?.csrf_token, statusQuery.data?.csrf_token]);

  const login = useCallback(
    async (username: string, password: string, totpCode?: string) => {
      const me = await api.post<MeResponse>('/api/auth/login', {
        username,
        password,
        totp_code: totpCode || undefined,
      });
      applyMe(me);
      return me;
    },
    [applyMe],
  );

  const setup = useCallback(
    async (username: string, password: string) => {
      const me = await api.post<MeResponse>('/api/auth/setup', { username, password });
      applyMe(me);
      return me;
    },
    [applyMe],
  );

  const logout = useCallback(async () => {
    try {
      await api.post('/api/auth/logout');
    } finally {
      queryClient.setQueryData(['me'], undefined);
      queryClient.setQueryData<AuthStatus>(['auth-status'], {
        setup_required: false,
        authenticated: false,
      });
      setCsrfToken('');
      queryClient.clear();
    }
  }, [queryClient]);

  const refresh = useCallback(async () => {
    await queryClient.invalidateQueries({ queryKey: ['auth-status'] });
    await queryClient.invalidateQueries({ queryKey: ['me'] });
  }, [queryClient]);

  const value = useMemo<AuthContextValue>(
    () => ({
      status: statusQuery.data,
      me: meQuery.data,
      isLoading: statusQuery.isLoading || (authenticated && meQuery.isLoading),
      isAuthenticated: authenticated,
      isAdmin: meQuery.data?.user.role === 'admin',
      login,
      setup,
      logout,
      refresh,
      applyMe,
    }),
    [statusQuery.data, statusQuery.isLoading, meQuery.data, meQuery.isLoading, authenticated, login, setup, logout, refresh, applyMe],
  );

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

export function useAuth(): AuthContextValue {
  const ctx = useContext(AuthContext);
  if (!ctx) {
    throw new Error('useAuth должен использоваться внутри AuthProvider');
  }
  return ctx;
}
