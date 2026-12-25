import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  RouterProvider,
} from '@tanstack/react-router';
import { http, HttpResponse } from 'msw';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';
import { Route as DashboardRoute } from './dashboard';

// The real router: the shared Link mock drops the search params, and where
// "Show all" leads is part of what these tests check.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));

const API_URL = '/api';

const LIBRARY_STATUSES = [
  'not_started',
  'in_progress',
  'completed',
  'mastered',
  'dominated',
  'shelved',
  'dropped',
  'replay',
];

function userGame(id: string, title: string) {
  return {
    id,
    game: { id: 1, title },
    play_status: 'completed',
    is_loved: false,
    is_wishlisted: false,
    platforms: [],
  };
}

type Shelf = 'active' | 'almostThere' | 'complete' | 'loved';

function shelfOf(q: URLSearchParams): Shelf {
  if (q.get('is_loved') === 'true') return 'loved';
  if (q.get('achievements_missing_max') === '0') return 'complete';
  if (q.get('achievements_missing_max') === '5') return 'almostThere';
  return 'active';
}

/** Serves the dashboard's requests; requests holds each shelf's query as sent. */
function serveDashboard({
  hidden = [],
  totals = {},
}: { hidden?: string[]; totals?: Partial<Record<Shelf, number>> } = {}) {
  const requests: Partial<Record<Shelf, URLSearchParams>> = {};
  server.use(
    http.get(`${API_URL}/user-games/stats`, () =>
      HttpResponse.json({
        total_games: 40,
        completion_stats: {},
        ownership_stats: {},
        platform_stats: {},
        genre_stats: {},
        pile_of_shame: 0,
        completion_rate: 0,
        average_rating: null,
        total_hours_played: 0,
      }),
    ),
    http.get(`${API_URL}/settings`, () =>
      HttpResponse.json({
        deal_region: 'us',
        date_format: 'auto',
        theme: 'system',
        language: 'en',
        hidden_dashboard_sections: hidden,
      }),
    ),
    http.get(`${API_URL}/user-games`, ({ request }) => {
      const q = new URL(request.url).searchParams;
      const shelf = shelfOf(q);
      requests[shelf] = q;
      const total = totals[shelf] ?? 1;
      return HttpResponse.json({
        user_games: total > 0 ? [userGame(shelf, `Game in ${shelf}`)] : [],
        total,
        page: 1,
        per_page: 20,
        pages: 1,
      });
    }),
  );
  return requests;
}

function renderDashboard() {
  const root = createRootRoute();
  const router = createRouter({
    routeTree: root.addChildren([
      createRoute({
        getParentRoute: () => root,
        path: '/dashboard',
        component: DashboardRoute.options.component,
      }),
      createRoute({ getParentRoute: () => root, path: '/games', component: () => 'library' }),
    ]),
    history: createMemoryHistory({ initialEntries: ['/dashboard'] }),
  });
  render(<RouterProvider router={router as never} />);
  return router;
}

const shelfHeading = (name: string) => screen.findByRole('heading', { level: 2, name });

describe('dashboard shelves', () => {
  let user: ReturnType<typeof userEvent.setup>;
  beforeEach(() => {
    user = userEvent.setup();
  });

  it('places each shelf where it belongs', async () => {
    serveDashboard();
    renderDashboard();

    await shelfHeading('Currently Playing');
    await shelfHeading('Almost there');
    await shelfHeading('100% achievements');
    await shelfHeading('Loved');
    expect(screen.getAllByRole('heading', { level: 2 }).map((h) => h.textContent)).toEqual([
      'Currently Playing',
      'Almost there',
      'Progress Breakdown',
      '100% achievements',
      'Loved',
      'Personal Stats',
    ]);
  });

  it.each([
    {
      title: 'Almost there',
      shelf: 'almostThere' as const,
      query: {
        achievements_missing_min: '1',
        achievements_missing_max: '5',
        sort_by: 'achievement_pct',
      },
      library: {
        achievementsMissingMin: '1',
        achievementsMissingMax: '5',
        sort: 'achievement_pct',
        order: 'desc',
      },
    },
    {
      title: '100% achievements',
      shelf: 'complete' as const,
      query: { achievements_missing_max: '0', sort_by: 'hours_played' },
      library: { achievementsMissingMax: '0', sort: 'hours_played', order: 'desc' },
    },
    {
      title: 'Loved',
      shelf: 'loved' as const,
      query: { is_loved: 'true', sort_by: 'hours_played' },
      library: { loved: 'true', sort: 'hours_played', order: 'desc' },
    },
  ])(
    '$title asks for the first 20 as the Library lists them and links to all of them',
    async ({ title, shelf, query, library }) => {
      const requests = serveDashboard({ totals: { [shelf]: 34 } });
      const router = renderDashboard();

      const section = (await shelfHeading(title)).closest('section')!;
      expect(within(section).getByRole('link', { name: `Game in ${shelf}` })).toBeInTheDocument();

      const { play_status: status, ...sent } = Object.fromEntries(requests[shelf]!);
      expect(status).toBeDefined();
      expect(requests[shelf]!.getAll('play_status').sort()).toEqual([...LIBRARY_STATUSES].sort());
      expect(sent).toEqual({ ...query, sort_order: 'desc', kind: 'game', per_page: '20' });

      await user.click(within(section).getByRole('link', { name: /^Show all \(34\)/ }));
      await waitFor(() => expect(router.state.location.pathname).toBe('/games'));
      expect(router.state.location.search).toEqual(library);
    },
  );

  it('shows no shelf without games', async () => {
    serveDashboard({ totals: { loved: 0 } });
    renderDashboard();

    await shelfHeading('Almost there');
    await shelfHeading('100% achievements');
    expect(screen.queryByRole('heading', { name: 'Loved' })).not.toBeInTheDocument();
  });

  it('neither shows nor fetches a hidden shelf', async () => {
    const requests = serveDashboard({ hidden: ['almost_there', 'loved'] });
    renderDashboard();

    await shelfHeading('100% achievements');
    expect(screen.queryByRole('heading', { name: 'Almost there' })).not.toBeInTheDocument();
    expect(screen.queryByRole('heading', { name: 'Loved' })).not.toBeInTheDocument();
    expect(Object.keys(requests).sort()).toEqual(['active', 'complete']);
  });

  it('fetches no shelf until it knows which ones are hidden', async () => {
    const requests = serveDashboard();
    const settings = heldResponse();
    server.use(
      http.get(`${API_URL}/settings`, async () => {
        await settings.released;
        return HttpResponse.json({ hidden_dashboard_sections: ['loved'] });
      }),
    );
    renderDashboard();

    await shelfHeading('Currently Playing');
    expect(Object.keys(requests)).toEqual(['active']);

    settings.release();
    await shelfHeading('Almost there');
    await shelfHeading('100% achievements');
    expect(requests.loved).toBeUndefined();
  });
});
