import { createContext, useContext, useState, useEffect, useCallback, type ReactNode } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useQueryClient } from '@tanstack/react-query';
import type { User } from '@/types';
import * as authApi from '@/api/auth';
import { ApiErrorException } from '@/api/client';
import { followBrowserLanguage } from '@/i18n';
import { clearLibraryPrefs } from '@/lib/library-prefs';
import { clearExpandedChecks } from '@/lib/library-health-prefs';
import { errorText } from '@/api/error-text';

interface AuthContextValue {
  user: User | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  error: string | null;
  login: (username: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  clearError: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);

  const isAuthenticated = !!user;

  // Initialize: check if a session exists by calling GET /api/auth/me.
  useEffect(() => {
    authApi
      .getMe()
      .then(setUser)
      .catch((err: unknown) => {
        // Only a missing session ends the signed-in user's language. A network
        // error or a 5xx says nothing about the session, and clearing the cache
        // then would bring back the flash of the browser's language it prevents.
        if (err instanceof ApiErrorException && err.status === 401) followBrowserLanguage();
        setUser(null);
      })
      .finally(() => setIsLoading(false));
  }, []);

  const login = useCallback(async (username: string, password: string): Promise<void> => {
    setIsLoading(true);
    setError(null);
    try {
      const loggedInUser = await authApi.login(username, password);
      setUser(loggedInUser);
    } catch (err) {
      setError(errorText(err, 'Login failed'));
      setUser(null);
      throw err;
    } finally {
      setIsLoading(false);
    }
  }, []);

  const logout = useCallback(async (): Promise<void> => {
    try {
      await authApi.logout();
    } catch {
      // Ignore errors — the server clears the cookie; we clear local state regardless.
    }
    // The next user of this browser must not inherit this user's language or
    // anything cached for them. The cache is cleared after leaving the signed-in
    // pages, so their queries are not refetched without a session. A poll that
    // fires before then gets a 401 and reloads the page, which empties the
    // cache too.
    followBrowserLanguage();
    clearLibraryPrefs();
    clearExpandedChecks();
    setUser(null);
    setError(null);
    try {
      await navigate({ to: '/login' });
    } finally {
      queryClient.clear();
    }
  }, [navigate, queryClient]);

  const clearError = useCallback(() => setError(null), []);

  const value: AuthContextValue = {
    user,
    isAuthenticated,
    isLoading,
    error,
    login,
    logout,
    clearError,
  };

  return <AuthContext.Provider value={value}>{children}</AuthContext.Provider>;
}

// eslint-disable-next-line react-refresh/only-export-components
export function useAuth(): AuthContextValue {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return context;
}
