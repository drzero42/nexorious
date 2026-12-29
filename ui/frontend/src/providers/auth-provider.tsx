import { createContext, useContext, useState, useEffect, useCallback, type ReactNode } from 'react';
import { useNavigate } from '@tanstack/react-router';
import { useTranslation } from 'react-i18next';
import { useQueryClient } from '@tanstack/react-query';
import type { User } from '@/types';
import * as authApi from '@/api/auth';
import { ApiErrorException } from '@/api/client';
import { endSession } from '@/lib/session';
import { unsubscribeThisBrowser } from '@/lib/push';
import { errorText } from '@/api/error-text';

interface AuthContextValue {
  user: User | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  error: string | null;
  // Resolves to a pending login when the user has Two-factor sign-in on:
  // loginWithCode then finishes it. Resolves to null once signed in.
  login: (username: string, password: string) => Promise<string | null>;
  loginWithCode: (pendingToken: string, code: string) => Promise<void>;
  logout: () => Promise<void>;
  clearError: () => void;
}

const AuthContext = createContext<AuthContextValue | null>(null);

export function AuthProvider({ children }: { children: ReactNode }) {
  const navigate = useNavigate();
  const queryClient = useQueryClient();
  const [user, setUser] = useState<User | null>(null);
  const [isLoading, setIsLoading] = useState(true);
  const { t } = useTranslation('shell');
  // The failure itself, not its text: the text is built when shown, so it
  // follows a language change.
  const [loginError, setLoginError] = useState<{ cause: unknown } | null>(null);
  const error = loginError && errorText(loginError.cause, t('login.failed'));

  const isAuthenticated = !!user;

  // Initialize: check if a session exists by calling GET /api/auth/me.
  useEffect(() => {
    authApi
      .getMe()
      .then(setUser)
      .catch((err: unknown) => {
        // Only a missing session ends the session: an expired one leaves its
        // user's language and library view in the browser. A network error or
        // a 5xx says nothing about the session, and ending it then would bring
        // back the flash of the browser's language the cached one prevents.
        if (err instanceof ApiErrorException && err.status === 401) endSession();
        setUser(null);
      })
      .finally(() => setIsLoading(false));
  }, []);

  const attempt = useCallback(async (signIn: () => Promise<authApi.LoginResult>) => {
    setIsLoading(true);
    setLoginError(null);
    try {
      const result = await signIn();
      if ('pendingToken' in result) return result.pendingToken;
      setUser(result.user);
      return null;
    } catch (err) {
      setLoginError({ cause: err });
      setUser(null);
      throw err;
    } finally {
      setIsLoading(false);
    }
  }, []);

  const login = useCallback(
    (username: string, password: string) => attempt(() => authApi.login(username, password)),
    [attempt],
  );

  const loginWithCode = useCallback(
    async (pendingToken: string, code: string): Promise<void> => {
      await attempt(async () => ({ user: await authApi.loginWithCode(pendingToken, code) }));
    },
    [attempt],
  );

  const logout = useCallback(async (): Promise<void> => {
    try {
      // Logging out in a browser turns push off there.
      await authApi.logout(await unsubscribeThisBrowser());
    } catch {
      // Ignore errors — the server clears the cookie; we clear local state regardless.
    }
    // The next user of this browser must not inherit anything kept or cached
    // for this one. The cache is cleared after leaving the signed-in pages, so
    // their queries are not refetched without a session. A poll that fires
    // before then gets a 401 and reloads the page, which empties the cache too.
    endSession();
    setUser(null);
    setLoginError(null);
    try {
      await navigate({ to: '/login' });
    } finally {
      queryClient.clear();
    }
  }, [navigate, queryClient]);

  const clearError = useCallback(() => setLoginError(null), []);

  const value: AuthContextValue = {
    user,
    isAuthenticated,
    isLoading,
    error,
    login,
    loginWithCode,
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
