import { describe, it, expect, vi, beforeEach } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor, within } from '@/test/test-utils';
import type { PriceSummary } from '@/types/price-tracking';
import { Route } from './wishlist';

const { mockNavigate, searchState } = vi.hoisted(() => ({
  mockNavigate: vi.fn(),
  searchState: { current: {} as Record<string, string> },
}));

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    useNavigate: () => mockNavigate,
    useSearch: () => searchState.current,
    Link: ({ children, to }: { children: React.ReactNode; to: string }) => (
      <a href={to}>{children}</a>
    ),
  };
});

const API_URL = '/api';

function wishlistGame(n: number) {
  return {
    id: `ug-${n}`,
    game: { id: n, title: `Wished Game ${n}` },
    is_wishlisted: true,
    is_loved: false,
    play_status: 'not_started',
    platforms: [],
    tags: [],
  };
}

// Pages like the real server: per_page defaults to 25 when the request has none.
function serveWishlist(count: number, summaries: Record<number, PriceSummary> = {}) {
  const requests: URLSearchParams[] = [];
  const wished = Array.from({ length: count }, (_, i) => ({
    ...wishlistGame(i + 1),
    price_summary: summaries[i + 1],
  }));
  server.use(
    http.get(`${API_URL}/user-games`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      requests.push(params);
      const games =
        params.get('on_target') === 'true'
          ? wished.filter((g) => g.price_summary?.best?.on_target)
          : wished;
      const page = Number(params.get('page') ?? '1');
      const perPage = Number(params.get('per_page') ?? '25');
      return HttpResponse.json({
        user_games: games.slice((page - 1) * perPage, page * perPage),
        total: games.length,
        page,
        per_page: perPage,
        pages: Math.max(1, Math.ceil(games.length / perPage)),
      });
    }),
  );
  return requests;
}

function servePriceTracking(tracking: Record<string, unknown>, confirmed = true) {
  server.use(
    http.get(`${API_URL}/price-tracking`, () =>
      HttpResponse.json({
        enabled: true,
        tracks_any: true,
        has_untracked: false,
        storefronts: ['steam'],
        defaults: {
          storefronts: ['steam'],
          platforms: ['pc-windows'],
          min_discount: 50,
          frequency: 'daily',
          confirmed,
        },
        ...tracking,
      }),
    ),
  );
}

function renderWishlist(search: Record<string, string> = {}) {
  searchState.current = search;
  const Page = Route.options.component as React.ComponentType;
  return render(<Page />);
}

beforeEach(() => {
  mockNavigate.mockClear();
});

describe('wishlist pagination (#1999)', () => {
  it('shows the first page of a wishlist bigger than one page and a way to the next', async () => {
    const requests = serveWishlist(120);
    renderWishlist();

    expect(await screen.findByRole('link', { name: 'Wished Game 50' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Wished Game 51' })).not.toBeInTheDocument();
    expect(screen.getByText('120 games')).toBeInTheDocument();
    expect(screen.getAllByRole('link', { name: /next/i }).length).toBeGreaterThan(0);
    expect(requests.at(-1)?.get('wishlist')).toBe('true');
  });

  it('opens the page and page size the URL names', async () => {
    const requests = serveWishlist(120);
    renderWishlist({ page: '2', perPage: '25' });

    expect(await screen.findByRole('link', { name: 'Wished Game 26' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Wished Game 50' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Wished Game 25' })).not.toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Wished Game 51' })).not.toBeInTheDocument();
    expect(requests.at(-1)?.get('wishlist')).toBe('true');
  });

  it('shows the rest of the wishlist after moving to the next page', async () => {
    serveWishlist(120);
    const user = userEvent.setup();
    const { rerender } = renderWishlist();
    await screen.findByRole('link', { name: 'Wished Game 50' });

    await user.click(screen.getAllByRole('link', { name: /next/i })[0]);
    // Follow the URL change the page asked for, as the router would.
    searchState.current = mockNavigate.mock.lastCall?.[0].search;
    const Page = Route.options.component as React.ComponentType;
    rerender(<Page />);

    expect(await screen.findByRole('link', { name: 'Wished Game 51' })).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Wished Game 100' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Wished Game 50' })).not.toBeInTheDocument();
  });

  it('puts the chosen page and page size in the URL', async () => {
    serveWishlist(120);
    const user = userEvent.setup();
    renderWishlist({ page: '2' });
    await screen.findByRole('link', { name: 'Wished Game 51' });

    await user.click(screen.getAllByRole('link', { name: '3' })[0]);
    expect(mockNavigate).toHaveBeenLastCalledWith({
      to: '/wishlist',
      search: { page: '3' },
      replace: true,
    });

    await user.click(screen.getByRole('combobox'));
    await user.click(screen.getByRole('option', { name: '100' }));
    expect(mockNavigate).toHaveBeenLastCalledWith({
      to: '/wishlist',
      search: { perPage: '100' },
      replace: true,
    });
  });

  it('shows a wishlist that fits on one page without page controls', async () => {
    serveWishlist(3);
    renderWishlist();

    expect(await screen.findByRole('link', { name: 'Wished Game 3' })).toBeInTheDocument();
    expect(screen.getByText('3 games')).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: /next/i })).not.toBeInTheDocument();
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('goes back to the first page when the URL is past the last one', async () => {
    serveWishlist(30);
    renderWishlist({ page: '5' });

    await waitFor(() =>
      expect(mockNavigate).toHaveBeenCalledWith({ to: '/wishlist', search: {}, replace: true }),
    );
    // The wishlist still holds 30 games, so it must not claim to be empty or
    // suggest changing filters while it heads back.
    expect(screen.queryByText('Your wishlist is empty.')).not.toBeInTheDocument();
    expect(screen.queryByText('No games found')).not.toBeInTheDocument();
  });
});

describe('checking prices from the wishlist', () => {
  it('offers it when a game is tracked', async () => {
    serveWishlist(1);
    servePriceTracking({});
    renderWishlist();
    expect(await screen.findByRole('button', { name: 'Check now' })).toBeInTheDocument();
  });

  it.each([
    ['no game is tracked', true, false],
    ['price tracking is switched off', false, true],
  ])('leaves it out when %s', async (_name, enabled, tracksAny) => {
    serveWishlist(1);
    servePriceTracking({ enabled, tracks_any: tracksAny });
    const answered = vi.fn();
    server.events.on('response:mocked', ({ request }) => answered(new URL(request.url).pathname));
    renderWishlist();
    await screen.findByRole('link', { name: 'Wished Game 1' });
    await waitFor(() => expect(answered).toHaveBeenCalledWith('/api/price-tracking'));
    expect(screen.queryByRole('button', { name: 'Check now' })).not.toBeInTheDocument();
    server.events.removeAllListeners();
  });
});

const onTargetPrice: PriceSummary = {
  best: {
    state: 'priced',
    price: { current: 1000, regular: 2500, currency: 'EUR' },
    discount: 60,
    on_target: true,
    seller: 'humble-bundle-steam',
    seller_name: 'Humble Bundle (Steam key)',
    storefront: 'steam',
    edition: 'Wished Game 1 Deluxe',
  },
  no_price: '',
};

describe('prices on the wishlist (#2199)', () => {
  it('shows the best price of a tracked game, or why it has none', async () => {
    servePriceTracking({});
    serveWishlist(3, { 1: onTargetPrice, 2: { best: null, no_price: 'choose_product' } });
    renderWishlist();

    const card = (n: number) =>
      screen
        .getByRole('link', { name: `Wished Game ${n}` })
        .closest<HTMLElement>('[data-user-game-id]')!;
    await screen.findByRole('link', { name: 'Wished Game 1' });
    expect(within(card(1)).getByText('€10.00')).toBeInTheDocument();
    expect(within(card(1)).getByText('-60%')).toBeInTheDocument();
    expect(within(card(1)).getByText('On target')).toBeInTheDocument();
    expect(within(card(1)).getByText('Wished Game 1 Deluxe')).toBeInTheDocument();
    expect(within(card(1)).getByText('Humble Bundle (Steam key)')).toBeInTheDocument();
    expect(within(card(2)).getByText('Choose a product')).toBeInTheDocument();
    expect(within(card(2)).queryByText('On target')).not.toBeInTheDocument();
    expect(card(3)).not.toHaveTextContent(/€|target|product/i);
  });

  it('puts the filter in the URL and starts at its first page', async () => {
    servePriceTracking({});
    serveWishlist(60);
    renderWishlist({ page: '2' });
    await userEvent.setup().click(await screen.findByRole('switch', { name: /on target/i }));
    expect(mockNavigate).toHaveBeenLastCalledWith({
      to: '/wishlist',
      search: { onTarget: 'true' },
      replace: true,
    });
  });

  it('shows only the games on target', async () => {
    servePriceTracking({});
    serveWishlist(3, { 1: onTargetPrice });
    renderWishlist({ onTarget: 'true' });
    expect(await screen.findByRole('link', { name: 'Wished Game 1' })).toBeInTheDocument();
    expect(screen.queryByRole('link', { name: 'Wished Game 2' })).not.toBeInTheDocument();
  });

  it('says that no game is on target, not that the wishlist is empty', async () => {
    servePriceTracking({});
    serveWishlist(3);
    renderWishlist({ onTarget: 'true' });
    expect(await screen.findByText('No game on your wishlist is on target.')).toBeInTheDocument();
    expect(screen.queryByText('Your wishlist is empty.')).not.toBeInTheDocument();
    expect(await screen.findByRole('switch', { name: /on target/i })).toBeChecked();
  });

  it('ignores the filter while price tracking is switched off', async () => {
    servePriceTracking({ enabled: false });
    serveWishlist(3);
    renderWishlist({ onTarget: 'true' });
    expect(await screen.findByRole('link', { name: 'Wished Game 3' })).toBeInTheDocument();
    expect(screen.queryByRole('switch')).not.toBeInTheDocument();
  });
});

describe('tracking the whole wishlist (#2199)', () => {
  // The Job runs until it is cancelled; started says whether one is under way.
  function serveTrackAll(started: boolean) {
    const calls: string[] = [];
    let active = started;
    server.use(
      http.get(`${API_URL}/settings`, () =>
        HttpResponse.json({ deal_region: 'us', date_format: 'auto' }),
      ),
      http.post(`${API_URL}/price-tracking/track-all`, () => {
        calls.push('track-all');
        active = true;
        return HttpResponse.json({ job_id: 'job-1' }, { status: 202 });
      }),
      http.put(`${API_URL}/price-tracking/defaults`, async ({ request }) => {
        calls.push(`defaults ${((await request.json()) as { min_discount: number }).min_discount}`);
        return HttpResponse.json({
          enabled: true,
          tracks_any: false,
          has_untracked: true,
          storefronts: ['steam'],
          defaults: {
            storefronts: ['steam'],
            platforms: ['pc-windows'],
            min_discount: 50,
            frequency: 'daily',
            confirmed: true,
          },
        });
      }),
      http.get(`${API_URL}/jobs/status/track_all_prices`, () =>
        HttpResponse.json({
          is_active: active,
          active_job_id: active ? 'job-1' : null,
          last_completed_job_id: null,
          last_completed_at: null,
        }),
      ),
      http.get(`${API_URL}/jobs/job-1`, () =>
        HttpResponse.json({
          id: 'job-1',
          job_type: 'track_all_prices',
          source: 'manual',
          status: active ? 'processing' : 'cancelled',
          is_terminal: !active,
          created_at: '2026-12-29T10:00:00Z',
          progress: {
            pending: 68,
            cancelled: 0,
            done: 12,

            completed: 12,
            pending_review: 0,
            skipped: 0,
            failed: 0,
            total: 80,
            percent: 15,
          },
        }),
      ),
      http.post(`${API_URL}/jobs/job-1/cancel`, () => {
        calls.push('cancel');
        active = false;
        return HttpResponse.json({ status: 'cancelled' });
      }),
    );
    return calls;
  }

  it('starts it and shows how far it is', async () => {
    servePriceTracking({ has_untracked: true });
    serveWishlist(1);
    const calls = serveTrackAll(false);
    renderWishlist();
    const user = userEvent.setup();
    const button = await screen.findByRole('button', { name: 'Track all' });
    await waitFor(() => expect(button).toBeEnabled());
    await user.click(button);
    expect(await screen.findByText('12 of 80 games')).toBeInTheDocument();
    expect(screen.queryByRole('button', { name: 'Track all' })).not.toBeInTheDocument();
    expect(calls).toEqual(['track-all']);
  });

  it('shows the progress on coming back, and can stop it', async () => {
    servePriceTracking({ has_untracked: true });
    serveWishlist(1);
    const calls = serveTrackAll(true);
    renderWishlist();
    expect(await screen.findByText('12 of 80 games')).toBeInTheDocument();
    await userEvent.setup().click(screen.getByRole('button', { name: 'Cancel' }));
    expect(await screen.findByRole('button', { name: 'Track all' })).toBeInTheDocument();
    expect(calls).toEqual(['cancel']);
  });

  it('shows the prices found so far while it runs', async () => {
    servePriceTracking({ has_untracked: true });
    const requests = serveWishlist(1);
    serveTrackAll(true);
    renderWishlist();
    await screen.findByText('12 of 80 games');
    await waitFor(() => expect(requests.length).toBeGreaterThan(1));
  });

  it('asks for the full setup first', async () => {
    servePriceTracking({ has_untracked: true, tracks_any: false }, false);
    serveWishlist(1);
    const calls = serveTrackAll(false);
    renderWishlist();
    const user = userEvent.setup();
    const button = await screen.findByRole('button', { name: 'Track all' });
    await waitFor(() => expect(button).toBeEnabled());
    await user.click(button);
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByText('Storefronts I buy from')).toBeInTheDocument();
    expect(within(dialog).getByText('Platforms I want games on')).toBeInTheDocument();
    expect(calls).toEqual([]);
    await user.click(within(dialog).getByRole('button', { name: 'Save and track all' }));
    await waitFor(() => expect(calls).toEqual(['defaults 50', 'track-all']));
  });

  it.each([
    ['every game is tracked', { has_untracked: false }],
    ['price tracking is switched off', { enabled: false, has_untracked: true }],
  ])('is not offered when %s', async (_name, tracking) => {
    servePriceTracking(tracking);
    serveWishlist(1);
    const answered = vi.fn();
    server.events.on('response:mocked', ({ request }) => answered(new URL(request.url).pathname));
    renderWishlist();
    await screen.findByRole('link', { name: 'Wished Game 1' });
    await waitFor(() => expect(answered).toHaveBeenCalledWith('/api/price-tracking'));
    expect(screen.queryByRole('button', { name: 'Track all' })).not.toBeInTheDocument();
    server.events.removeAllListeners();
  });
});
