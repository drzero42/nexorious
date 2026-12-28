import { describe, it, expect, vi, beforeEach } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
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
function serveWishlist(count: number) {
  const requests: URLSearchParams[] = [];
  const games = Array.from({ length: count }, (_, i) => wishlistGame(i + 1));
  server.use(
    http.get(`${API_URL}/user-games`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      requests.push(params);
      const page = Number(params.get('page') ?? '1');
      const perPage = Number(params.get('per_page') ?? '25');
      return HttpResponse.json({
        user_games: games.slice((page - 1) * perPage, page * perPage),
        total: count,
        page,
        per_page: perPage,
        pages: Math.ceil(count / perPage),
      });
    }),
  );
  return requests;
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
  const servePriceTracking = (enabled: boolean, tracks_any: boolean) =>
    server.use(
      http.get(`${API_URL}/price-tracking`, () =>
        HttpResponse.json({
          enabled,
          tracks_any,
          storefronts: ['steam'],
          defaults: {
            storefronts: ['steam'],
            platforms: ['pc-windows'],
            min_discount: 50,
            frequency: 'daily',
            confirmed: true,
          },
        }),
      ),
    );

  it('offers it when a game is tracked', async () => {
    serveWishlist(1);
    servePriceTracking(true, true);
    renderWishlist();
    expect(await screen.findByRole('button', { name: 'Check now' })).toBeInTheDocument();
  });

  it.each([
    ['no game is tracked', true, false],
    ['price tracking is switched off', false, true],
  ])('leaves it out when %s', async (_name, enabled, tracksAny) => {
    serveWishlist(1);
    servePriceTracking(enabled, tracksAny);
    const answered = vi.fn();
    server.events.on('response:mocked', ({ request }) => answered(new URL(request.url).pathname));
    renderWishlist();
    await screen.findByRole('link', { name: 'Wished Game 1' });
    await waitFor(() => expect(answered).toHaveBeenCalledWith('/api/price-tracking'));
    expect(screen.queryByRole('button', { name: 'Check now' })).not.toBeInTheDocument();
    server.events.removeAllListeners();
  });
});
