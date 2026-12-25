import { describe, it, expect, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { ConnectionToggle, Route } from './$storefront';
import { syncKeys } from '@/hooks';

const routeParams = vi.hoisted(() => ({ storefront: 'steam' }));

vi.mock('@tanstack/react-router', () => ({
  createFileRoute: () => (options: object) => ({ ...options, useParams: () => routeParams }),
  Link: ({ children }: { children: React.ReactNode }) => <a>{children}</a>,
  useRouterState: ({ select }: { select: (s: { location: { hash: string } }) => unknown }) =>
    select({ location: { hash: '' } }),
}));

const API_URL = '/api';

describe('ConnectionToggle', () => {
  // The label is the only way to reach a store's connection card (and its
  // Disconnect), so it must be a real button a keyboard can reach and press,
  // saying whether the card is open.
  it.each([
    ['Connected', { status: 'connected' }],
    ['Not connected', { status: 'notConnected' }],
    ['Sign-in error', { status: 'signInError' }],
    ['Unavailable on this server', { status: 'unavailable' }],
  ] as const)('is a keyboard-operable button reading %s', async (label, props) => {
    const onToggle = vi.fn();
    const { rerender } = render(<ConnectionToggle {...props} open={false} onToggle={onToggle} />);
    const button = screen.getByRole('button', { name: label });
    expect(button).toHaveAttribute('aria-expanded', 'false');

    await userEvent.tab();
    expect(button).toHaveFocus();
    await userEvent.keyboard('{Enter}');
    expect(onToggle).toHaveBeenCalledTimes(1);

    rerender(<ConnectionToggle {...props} open onToggle={onToggle} />);
    expect(screen.getByRole('button', { name: label })).toHaveAttribute('aria-expanded', 'true');
  });
});

type PageServer = {
  credentialsError: boolean;
  disabled: boolean;
  status: { is_syncing: boolean; active_job_id: string | null };
  configRequests: number;
  connectionRequests: string[];
  storeSignIn?: 'stored' | 'refused';
};

// Serves the storefront page from the state in the returned object, which a
// test changes to change what the server answers next. The connection routes
// always say "not flagged", so a page showing the error took it from the config.
function servePage(): PageServer {
  const state: PageServer = {
    credentialsError: true,
    disabled: false,
    status: { is_syncing: false, active_job_id: null },
    configRequests: 0,
    connectionRequests: [],
  };
  server.use(
    http.get(`${API_URL}/sync/config/:storefront`, ({ params }) => {
      state.configRequests += 1;
      return HttpResponse.json({
        id: `c${state.configRequests}`,
        user_id: 'u1',
        storefront: params.storefront,
        frequency: 'manual',
        last_synced_at: null,
        created_at: '2025-01-01T00:00:00Z',
        updated_at: '2025-01-01T00:00:00Z',
        connected: true,
        credentials_error: state.credentialsError,
        disabled: state.disabled,
      });
    }),
    http.get(`${API_URL}/sync/:storefront/status`, ({ params }) =>
      HttpResponse.json({
        storefront: params.storefront,
        last_synced_at: null,
        external_game_count: 0,
        ...state.status,
      }),
    ),
    http.get(`${API_URL}/sync/:storefront/connection`, ({ params }) => {
      state.connectionRequests.push(String(params.storefront));
      return HttpResponse.json({
        connected: true,
        credentials_error: false,
        account: 'ana',
        disabled: false,
        store_sign_in: state.storeSignIn,
      });
    }),
    http.get(`${API_URL}/settings`, () => HttpResponse.json({})),
  );
  return state;
}

const Page = (Route as unknown as { component: React.ComponentType }).component;

// The page reads the credentials error from the config alone, so its header,
// connection section and card cannot disagree when a connection query is stale
// (here it says the opposite), and it asks only its own store's connection.
describe('SyncDetailPage credentials error', () => {
  it.each([
    ['steam', 'Steam credentials are invalid or could not be decrypted'],
    ['gog', 'GOG credentials are invalid or could not be decrypted'],
  ])('shows %s flagged from its config', async (storefront, banner) => {
    routeParams.storefront = storefront;
    const state = servePage();
    render(<Page />);

    expect(await screen.findByRole('button', { name: 'Sign-in error' })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
    expect(await screen.findByText(banner)).toBeInTheDocument();
    expect(new Set(state.connectionRequests)).toEqual(new Set([storefront]));
  });

  // The page's config is refetched when its sync ends, so a sign-in the sync
  // just flagged shows without a reload.
  it('shows a sign-in flagged by a sync that just ended', async () => {
    routeParams.storefront = 'steam';
    const state = servePage();
    state.credentialsError = false;
    state.status = { is_syncing: true, active_job_id: 'job-1' };
    const { queryClient } = render(<Page />);
    expect(await screen.findByRole('button', { name: 'Connected' })).toBeInTheDocument();
    const served = state.configRequests;

    state.credentialsError = true;
    state.status = { is_syncing: false, active_job_id: null };
    await queryClient.refetchQueries({ queryKey: syncKeys.status('steam' as never) });
    expect(await screen.findByRole('button', { name: 'Sign-in error' })).toBeInTheDocument();
    expect(state.configRequests).toBeGreaterThan(served);
  });
});

// A store this server cannot sync (here Epic Games Store without legendary)
// says so in the header, opens its connection section, offers no sync, and
// still lets a stored sign-in be removed (#1488).
describe('SyncDetailPage disabled store', () => {
  it.each([false, true])(
    'marks the store unavailable and offers no sync (flagged: %s)',
    async (credentialsError) => {
      routeParams.storefront = 'epic-games-store';
      const state = servePage();
      state.credentialsError = credentialsError;
      state.disabled = true;
      render(<Page />);

      const toggle = await screen.findByRole('button', { name: 'Unavailable on this server' });
      expect(toggle).toHaveAttribute('aria-expanded', 'true');
      expect(within(toggle).getByText('Unavailable on this server')).toHaveClass('bg-muted');
      expect(screen.getByRole('button', { name: /sync now/i })).toBeDisabled();
      expect(await screen.findByText(/sync is disabled on this server/i)).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Disconnect' })).toBeInTheDocument();
      expect(screen.queryByRole('combobox', { name: /frequency/i })).not.toBeInTheDocument();
    },
  );
});

// The connection section follows the connection state, but a toggle by hand
// wins until that state changes (#1671).
describe('SyncDetailPage connection section', () => {
  it('keeps a hand toggle until the connection state changes', async () => {
    routeParams.storefront = 'steam';
    const state = servePage();
    const { queryClient } = render(<Page />);

    const flagged = await screen.findByRole('button', { name: 'Sign-in error' });
    expect(flagged).toHaveAttribute('aria-expanded', 'true');
    await userEvent.click(flagged);
    expect(flagged).toHaveAttribute('aria-expanded', 'false');

    // A refetch that changes nothing leaves the user's choice alone.
    const served = state.configRequests;
    await queryClient.refetchQueries({ queryKey: syncKeys.config('steam' as never) });
    expect(state.configRequests).toBeGreaterThan(served);
    expect(screen.getByRole('button', { name: 'Sign-in error' })).toHaveAttribute(
      'aria-expanded',
      'false',
    );

    // A new connection state that needs attention opens it again.
    state.credentialsError = false;
    state.disabled = true;
    await queryClient.refetchQueries({ queryKey: syncKeys.config('steam' as never) });
    expect(
      await screen.findByRole('button', { name: 'Unavailable on this server' }),
    ).toHaveAttribute('aria-expanded', 'true');
  });

  // Fixing the sign-in and having a later sync flag it again is a change too,
  // so the section opens even though the user closed it in that same state.
  it('drops a hand toggle when the state changes back', async () => {
    routeParams.storefront = 'steam';
    const state = servePage();
    const { queryClient } = render(<Page />);

    const flagged = await screen.findByRole('button', { name: 'Sign-in error' });
    await userEvent.click(flagged);
    expect(flagged).toHaveAttribute('aria-expanded', 'false');

    state.credentialsError = false;
    await queryClient.refetchQueries({ queryKey: syncKeys.config('steam' as never) });
    expect(await screen.findByRole('button', { name: 'Connected' })).toHaveAttribute(
      'aria-expanded',
      'false',
    );

    state.credentialsError = true;
    await queryClient.refetchQueries({ queryKey: syncKeys.config('steam' as never) });
    expect(await screen.findByRole('button', { name: 'Sign-in error' })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
  });
});

// The DLC sign-in sits in the closed connection section of a connected Steam,
// so the page's panel says DLC is not synced and leads to it.
describe('SyncDetailPage Steam DLC hint', () => {
  it('opens the connection section at the DLC sign-in', async () => {
    routeParams.storefront = 'steam';
    const state = servePage();
    state.credentialsError = false;
    render(<Page />);

    expect(await screen.findByText('DLC is not synced.')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: 'Connected' })).toHaveAttribute(
      'aria-expanded',
      'false',
    );
    await userEvent.click(screen.getByRole('button', { name: 'Set up DLC sync' }));

    expect(screen.getByRole('button', { name: 'Connected' })).toHaveAttribute(
      'aria-expanded',
      'true',
    );
    expect(screen.getByRole('heading', { name: 'DLC (optional)' })).toHaveFocus();
  });

  it.each([
    ['a store sign-in is stored', 'steam', false, 'stored'],
    ['Steam refused the API key', 'steam', true, undefined],
    ['the store is not Steam', 'gog', false, undefined],
  ] as const)('is not shown when %s', async (_case, storefront, credentialsError, storeSignIn) => {
    routeParams.storefront = storefront;
    const state = servePage();
    state.credentialsError = credentialsError;
    state.storeSignIn = storeSignIn;
    render(<Page />);

    const toggle = await screen.findByRole('button', { name: /^(Connected|Sign-in error)$/ });
    // The account name shows that the connection has loaded.
    if (!credentialsError) {
      await userEvent.click(toggle);
      expect(await screen.findByText(/ana/)).toBeInTheDocument();
    } else {
      await waitFor(() => expect(state.connectionRequests).not.toHaveLength(0));
    }
    expect(screen.queryByText('DLC is not synced.')).not.toBeInTheDocument();
  });
});

// The reset confirmation closes once the reset settles, whether it worked or
// not; a failure is reported by a toast.
describe('SyncDetailPage reset', () => {
  it.each([
    ['succeeds', () => new HttpResponse(null, { status: 204 })],
    ['fails', () => HttpResponse.json({ error: 'boom' }, { status: 500 })],
  ])('closes the dialog when the reset %s', async (_outcome, respond) => {
    routeParams.storefront = 'steam';
    const state = servePage();
    state.credentialsError = false;
    let resets = 0;
    server.use(
      http.delete(`${API_URL}/sync/:storefront/data`, () => {
        resets += 1;
        return respond();
      }),
    );
    render(<Page />);

    await userEvent.click(await screen.findByRole('button', { name: 'Reset' }));
    const dialog = await screen.findByRole('alertdialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Reset' }));

    await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
    expect(resets).toBe(1);
  });
});
