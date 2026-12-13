import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { QueryClient } from '@tanstack/react-query';
import { server } from '@/test/mocks/server';
import { localStorageMock, sessionStorageMock } from '@/test/setup';
import { settingsKey, useSettings } from '@/hooks/use-settings';
import { gameKeys, useFilterOptions } from '@/hooks/use-games';
import { AuthProvider, useAuth } from './auth-provider';

// One navigate for the whole provider, so a test can make it fail.
const navigate = vi.hoisted(() => vi.fn());
vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => navigate,
}));

// In test environment, NODE_ENV is 'test' so apiUrl defaults to '/api'
// MSW intercepts relative URLs as absolute URLs with the origin
const API_URL = '/api';

// Mock user data
const mockApiUser = {
  id: 'test-user-id',
  username: 'testuser',
  is_admin: false,
};

// Test component that uses the auth context
function TestConsumer() {
  const auth = useAuth();

  const handleLogin = async () => {
    try {
      await auth.login('testuser', 'password123');
    } catch {
      // Error is set in context, no need to handle here
    }
  };

  return (
    <div>
      <div data-testid="loading">{auth.isLoading ? 'loading' : 'not-loading'}</div>
      <div data-testid="authenticated">
        {auth.isAuthenticated ? 'authenticated' : 'not-authenticated'}
      </div>
      <div data-testid="user">{auth.user?.username ?? 'no-user'}</div>
      <div data-testid="error">{auth.error ?? 'no-error'}</div>
      <button onClick={handleLogin}>Login</button>
      <button onClick={() => void auth.logout()}>Logout</button>
      <button onClick={() => auth.clearError()}>Clear Error</button>
    </div>
  );
}

// Signs out where a failed sign-out is expected, so it is not an unhandled
// rejection.
function LogoutIgnoringFailure() {
  const { logout } = useAuth();
  return <button onClick={() => logout().catch(() => {})}>Logout ignoring failure</button>;
}

// Shows the signed-in user's data only while signed in, as the authenticated
// layout does: their settings and something from their library.
function SignedInData() {
  const { isAuthenticated } = useAuth();
  return isAuthenticated ? <UserDataProbe /> : null;
}

function UserDataProbe() {
  const { data: settings } = useSettings();
  const { data: filterOptions } = useFilterOptions();
  return (
    <>
      <div data-testid="deal-region">{settings?.dealRegion ?? 'none'}</div>
      <div data-testid="genres">{filterOptions?.genres.join(',') ?? 'none'}</div>
    </>
  );
}

// Test component that throws when used outside provider
function TestConsumerWithoutProvider() {
  let errorMessage: string | null = null;
  try {
    useAuth();
  } catch (error) {
    errorMessage = (error as Error).message;
  }
  if (errorMessage !== null) {
    return <div data-testid="error-thrown">{errorMessage}</div>;
  }
  return <div>Should have thrown</div>;
}

describe('AuthProvider', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  afterEach(() => {
    vi.restoreAllMocks();
  });

  describe('initial state', () => {
    it('starts in loading state', () => {
      // Override getMe to hang so we can observe the loading state
      server.use(
        http.get(`${API_URL}/auth/me`, async () => {
          await new Promise(() => {}); // never resolves
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      expect(screen.getByTestId('loading')).toHaveTextContent('loading');
    });

    it('renders not-authenticated when no session exists (getMe returns 401)', async () => {
      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 });
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      expect(screen.getByTestId('authenticated')).toHaveTextContent('not-authenticated');
      expect(screen.getByTestId('user')).toHaveTextContent('no-user');
    });

    it('restores session when getMe succeeds (cookie is valid)', async () => {
      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json(mockApiUser);
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      expect(screen.getByTestId('user')).toHaveTextContent('testuser');
    });
  });

  describe('useAuth hook', () => {
    it('throws error when used outside AuthProvider', () => {
      const consoleSpy = vi.spyOn(console, 'error').mockImplementation(() => {});

      render(<TestConsumerWithoutProvider />);

      expect(screen.getByTestId('error-thrown')).toHaveTextContent(
        'useAuth must be used within an AuthProvider',
      );

      consoleSpy.mockRestore();
    });
  });

  describe('login', () => {
    it('successfully logs in user', async () => {
      const user = userEvent.setup();

      // No active session initially
      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 });
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      // Login sets a cookie server-side and returns the user
      server.use(
        http.post(`${API_URL}/auth/login`, () => {
          return HttpResponse.json(mockApiUser);
        }),
      );

      await user.click(screen.getByText('Login'));

      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      });

      expect(screen.getByTestId('user')).toHaveTextContent('testuser');
    });

    it('sets error state on login failure', async () => {
      const user = userEvent.setup();

      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 });
        }),
        http.post(`${API_URL}/auth/login`, () => {
          return HttpResponse.json({ detail: 'Invalid credentials' }, { status: 401 });
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      await user.click(screen.getByText('Login'));

      await waitFor(() => {
        expect(screen.getByTestId('error')).toHaveTextContent('Invalid credentials');
      });

      expect(screen.getByTestId('authenticated')).toHaveTextContent('not-authenticated');
    });

    it('clears error state on successful login after failure', async () => {
      const user = userEvent.setup();
      let loginAttempts = 0;

      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 });
        }),
        http.post(`${API_URL}/auth/login`, () => {
          loginAttempts++;
          if (loginAttempts === 1) {
            return HttpResponse.json({ detail: 'Invalid credentials' }, { status: 401 });
          }
          return HttpResponse.json(mockApiUser);
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      // First login attempt fails
      await user.click(screen.getByText('Login'));

      await waitFor(() => {
        expect(screen.getByTestId('error')).toHaveTextContent('Invalid credentials');
      });

      // Second login attempt succeeds
      await user.click(screen.getByText('Login'));

      await waitFor(() => {
        expect(screen.getByTestId('error')).toHaveTextContent('no-error');
        expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      });
    });
  });

  describe('logout', () => {
    it('clears auth state and calls logout API', async () => {
      const user = userEvent.setup();

      // Active session
      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json(mockApiUser);
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      });

      let logoutCalled = false;
      server.use(
        http.post(`${API_URL}/auth/logout`, () => {
          logoutCalled = true;
          return HttpResponse.json({ message: 'Logged out' });
        }),
      );

      await user.click(screen.getByText('Logout'));

      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('not-authenticated');
      });

      expect(logoutCalled).toBe(true);
      expect(screen.getByTestId('user')).toHaveTextContent('no-user');
      expect(screen.getByTestId('error')).toHaveTextContent('no-error');
    });

    it('clears local state even when logout API call fails', async () => {
      const user = userEvent.setup();

      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json(mockApiUser);
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      });

      server.use(
        http.post(`${API_URL}/auth/logout`, () => {
          return HttpResponse.json({ detail: 'Server error' }, { status: 500 });
        }),
      );

      await user.click(screen.getByText('Logout'));

      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('not-authenticated');
      });

      expect(screen.getByTestId('user')).toHaveTextContent('no-user');
    });
  });

  describe('session end', () => {
    it('drops the cached language and all cached data on logout', async () => {
      const user = userEvent.setup();
      server.use(http.get(`${API_URL}/auth/me`, () => HttpResponse.json(mockApiUser)));

      // Default gcTime, so the seeded settings outlive having no observer.
      const queryClient = new QueryClient();
      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
        { queryClient },
      );
      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      });
      expect(localStorageMock.removeItem).not.toHaveBeenCalledWith('nexorious:language:v1');
      queryClient.setQueryData(settingsKey, { language: 'es' });
      queryClient.setQueryData(gameKeys.lists(), [{ id: 'first-users-game' }]);
      expect(queryClient.getQueryData(settingsKey)).toBeDefined();

      server.use(http.post(`${API_URL}/auth/logout`, () => HttpResponse.json({})));
      await user.click(screen.getByText('Logout'));

      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('not-authenticated');
      });
      // The next user of this browser must not inherit the saved language.
      expect(localStorageMock.removeItem).toHaveBeenCalledWith('nexorious:language:v1');
      expect(queryClient.getQueryData(settingsKey)).toBeUndefined();
      // Nor anything else cached for the signed-in user.
      expect(queryClient.getQueryData(gameKeys.lists())).toBeUndefined();
      // Nor their library view or expanded health checks.
      expect(localStorageMock.removeItem).toHaveBeenCalledWith('nexorious:library-view:v1');
      expect(sessionStorageMock.removeItem).toHaveBeenCalledWith(
        'nexorious:library-health-expanded:v1',
      );
      expect(sessionStorageMock.removeItem).toHaveBeenCalledWith('game_return');
    });

    it('shows the next user their own data after a sign-out without a reload', async () => {
      const user = userEvent.setup();
      const first = { region: 'DK', genres: ['RPG'], user: mockApiUser };
      const second = {
        region: 'US',
        genres: ['Puzzle'],
        user: { id: 'second-user-id', username: 'seconduser', is_admin: false },
      };
      let current = first;
      server.use(
        http.get(`${API_URL}/auth/me`, () =>
          HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 }),
        ),
        http.get(`${API_URL}/settings`, () =>
          HttpResponse.json({
            deal_region: current.region,
            date_format: 'auto',
            theme: 'system',
            language: 'en',
          }),
        ),
        http.get(`${API_URL}/user-games/filter-options`, () =>
          HttpResponse.json({
            genres: current.genres,
            game_modes: [],
            themes: [],
            player_perspectives: [],
          }),
        ),
        http.post(`${API_URL}/auth/login`, () => HttpResponse.json(current.user)),
        http.post(`${API_URL}/auth/logout`, () => HttpResponse.json({})),
      );

      // Nothing goes stale during the test, so a kept entry would be shown
      // as is rather than refetched.
      const queryClient = new QueryClient({
        defaultOptions: { queries: { staleTime: Infinity, retry: false } },
      });
      render(
        <AuthProvider>
          <TestConsumer />
          <SignedInData />
        </AuthProvider>,
        { queryClient },
      );
      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      await user.click(screen.getByText('Login'));
      await waitFor(() => {
        expect(screen.getByTestId('deal-region')).toHaveTextContent('DK');
      });
      await waitFor(() => {
        expect(screen.getByTestId('genres')).toHaveTextContent('RPG');
      });

      await user.click(screen.getByText('Logout'));
      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('not-authenticated');
      });

      current = second;
      await user.click(screen.getByText('Login'));
      await waitFor(() => {
        expect(screen.getByTestId('user')).toHaveTextContent('seconduser');
      });
      await waitFor(() => {
        expect(screen.getByTestId('genres')).toHaveTextContent('Puzzle');
      });
      await waitFor(() => {
        expect(screen.getByTestId('deal-region')).toHaveTextContent('US');
      });
    });

    it('drops the cached language when the session check finds no session', async () => {
      server.use(
        http.get(`${API_URL}/auth/me`, () =>
          HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 }),
        ),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });
      expect(localStorageMock.removeItem).toHaveBeenCalledWith('nexorious:language:v1');
      // An expired session leaves its user's library view behind as well.
      expect(localStorageMock.removeItem).toHaveBeenCalledWith('nexorious:library-view:v1');
    });

    it('keeps the cached language when the session check fails for another reason', async () => {
      server.use(
        http.get(`${API_URL}/auth/me`, () =>
          HttpResponse.json({ detail: 'database error' }, { status: 500 }),
        ),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });
      // A failed check says nothing about the session: the next load that
      // succeeds should still paint in the cached language.
      expect(localStorageMock.removeItem).not.toHaveBeenCalledWith('nexorious:language:v1');
      expect(localStorageMock.removeItem).not.toHaveBeenCalledWith('nexorious:library-view:v1');
    });

    it('clears the cache even when leaving the signed-in pages fails', async () => {
      const user = userEvent.setup();
      server.use(
        http.get(`${API_URL}/auth/me`, () => HttpResponse.json(mockApiUser)),
        http.post(`${API_URL}/auth/logout`, () => HttpResponse.json({})),
      );
      navigate.mockRejectedValueOnce(new Error('navigation failed'));
      const queryClient = new QueryClient();
      render(
        <AuthProvider>
          <TestConsumer />
          <LogoutIgnoringFailure />
        </AuthProvider>,
        { queryClient },
      );
      await waitFor(() => {
        expect(screen.getByTestId('authenticated')).toHaveTextContent('authenticated');
      });
      queryClient.setQueryData(gameKeys.lists(), [{ id: 'first-users-game' }]);

      await user.click(screen.getByText('Logout ignoring failure'));

      await waitFor(() => {
        expect(queryClient.getQueryData(gameKeys.lists())).toBeUndefined();
      });
      expect(navigate).toHaveBeenCalledWith({ to: '/login' });
    });
  });

  describe('clearError', () => {
    it('clears the error state', async () => {
      const user = userEvent.setup();

      server.use(
        http.get(`${API_URL}/auth/me`, () => {
          return HttpResponse.json({ detail: 'Not authenticated' }, { status: 401 });
        }),
        http.post(`${API_URL}/auth/login`, () => {
          return HttpResponse.json({ detail: 'Login failed' }, { status: 401 });
        }),
      );

      render(
        <AuthProvider>
          <TestConsumer />
        </AuthProvider>,
      );

      await waitFor(() => {
        expect(screen.getByTestId('loading')).toHaveTextContent('not-loading');
      });

      // Trigger an error
      await user.click(screen.getByText('Login'));

      await waitFor(() => {
        expect(screen.getByTestId('error')).toHaveTextContent('Login failed');
      });

      // Clear the error
      await user.click(screen.getByText('Clear Error'));

      expect(screen.getByTestId('error')).toHaveTextContent('no-error');
    });
  });
});
