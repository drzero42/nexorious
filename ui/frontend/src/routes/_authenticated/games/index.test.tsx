import { describe, it, expect, vi, beforeEach } from 'vitest';
import { http, HttpResponse } from 'msw';
import { server } from '@/test/mocks/server';
import userEvent from '@testing-library/user-event';
import { render, screen, waitFor } from '@/test/test-utils';
import { Route } from './index';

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

function libraryGame(n: number) {
  return {
    id: `ug-${n}`,
    game: { id: n, title: `Library Game ${n}` },
    is_wishlisted: false,
    is_loved: false,
    play_status: 'not_started',
    platforms: [],
    tags: [],
  };
}

// Pages like the real server: per_page defaults to 25 when the request has none.
function serveLibrary(count: number) {
  const games = Array.from({ length: count }, (_, i) => libraryGame(i + 1));
  server.use(
    http.get(`${API_URL}/user-games`, ({ request }) => {
      const params = new URL(request.url).searchParams;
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
}

function renderLibrary(search: Record<string, string> = {}) {
  searchState.current = search;
  const Page = Route.options.component as React.ComponentType;
  return render(<Page />);
}

// The last-used view the library saved; the test setup's localStorage only
// records calls.
function savedView() {
  const value = vi.mocked(localStorage.setItem).mock.lastCall?.[1];
  return value === undefined ? undefined : JSON.parse(value);
}

beforeEach(() => {
  mockNavigate.mockClear();
  vi.mocked(localStorage.setItem).mockClear();
});

describe('library pagination', () => {
  it.each([
    ['grid', {}],
    ['list', { view: 'list' }],
  ])(
    'goes back to the first page when the URL is past the last one (%s view)',
    async (_view, viewParams: Record<string, string>) => {
      serveLibrary(60);
      renderLibrary({ ...viewParams, page: '5' });

      await waitFor(() =>
        expect(mockNavigate).toHaveBeenCalledWith({
          to: '/games',
          search: viewParams,
          replace: true,
        }),
      );
      // The library still holds 60 games, so it must not claim to be empty
      // while it heads back.
      expect(screen.queryByText('No games found')).not.toBeInTheDocument();
    },
  );

  it('writes the chosen page and page size to the URL, saves the view and clears the selection', async () => {
    serveLibrary(120);
    const user = userEvent.setup();
    renderLibrary({ sort: 'title', perPage: '25', page: '2' });
    await screen.findByRole('checkbox', { name: 'Select Library Game 26' });

    await user.click(screen.getByRole('checkbox', { name: 'Select Library Game 26' }));
    expect(screen.getByText('1 game selected')).toBeInTheDocument();
    await user.click(screen.getAllByRole('link', { name: '3' })[0]);
    const page3 = { sort: 'title', perPage: '25', page: '3' };
    expect(mockNavigate).toHaveBeenLastCalledWith({ to: '/games', search: page3, replace: true });
    expect(savedView()).toEqual(page3);
    expect(screen.queryByText('1 game selected')).not.toBeInTheDocument();

    // The default page size is left out of the URL, and a new page size starts
    // on the first page.
    await user.click(screen.getByRole('checkbox', { name: 'Select Library Game 27' }));
    expect(screen.getByText('1 game selected')).toBeInTheDocument();
    await user.click(screen.getByRole('combobox', { name: /per page/i }));
    await user.click(screen.getByRole('option', { name: '50' }));
    expect(mockNavigate).toHaveBeenLastCalledWith({
      to: '/games',
      search: { sort: 'title' },
      replace: true,
    });
    expect(savedView()).toEqual({ sort: 'title' });
    expect(screen.queryByText('1 game selected')).not.toBeInTheDocument();

    await user.click(screen.getByRole('combobox', { name: /per page/i }));
    await user.click(screen.getByRole('option', { name: '100' }));
    expect(mockNavigate).toHaveBeenLastCalledWith({
      to: '/games',
      search: { sort: 'title', perPage: '100' },
      replace: true,
    });
  });
});

describe('library play status filter', () => {
  // The play_status values of every user-games list request the page makes.
  function recordStatusRequests() {
    const requests: string[][] = [];
    server.use(
      http.get(`${API_URL}/user-games`, ({ request }) => {
        requests.push(new URL(request.url).searchParams.getAll('play_status'));
        return HttpResponse.json({ user_games: [], total: 0, page: 1, per_page: 25, pages: 0 });
      }),
    );
    return requests;
  }

  it('hides Not Interested games when no play status is selected', async () => {
    const requests = recordStatusRequests();
    renderLibrary();

    await waitFor(() => expect(requests.length).toBeGreaterThan(0));
    for (const statuses of requests) {
      expect(statuses).toEqual([
        'not_started',
        'in_progress',
        'completed',
        'mastered',
        'dominated',
        'shelved',
        'dropped',
        'replay',
      ]);
    }
  });

  it('shows only Not Interested games when that status is selected', async () => {
    const requests = recordStatusRequests();
    renderLibrary({ status: 'not_interested' });

    await waitFor(() => expect(requests.length).toBeGreaterThan(0));
    for (const statuses of requests) {
      expect(statuses).toEqual(['not_interested']);
    }
  });
});

describe('GamesPage — games or DLC (#2017)', () => {
  function recordKindRequests() {
    const requests: (string | null)[] = [];
    server.use(
      http.get(`${API_URL}/user-games`, ({ request }) => {
        requests.push(new URL(request.url).searchParams.get('kind'));
        return HttpResponse.json({ user_games: [], total: 0, page: 1, per_page: 25, pages: 0 });
      }),
    );
    return requests;
  }

  it.each([
    ['lists only games by default', {}, 'game'],
    ['lists only DLC when DLC is picked', { kind: 'dlc' }, 'dlc'],
    ['lists games and DLC when both are picked', { kind: 'all' }, null],
    ['still lists only games from an old games-only link', { kind: 'game' }, 'game'],
  ])('%s', async (_name, search: Record<string, string>, want) => {
    const requests = recordKindRequests();
    renderLibrary(search);

    await waitFor(() => expect(requests.length).toBeGreaterThan(0));
    for (const kind of requests) expect(kind).toBe(want);
  });
});

describe('GamesPage — each game once (#2018)', () => {
  it.each([
    ['lists every version by default', {}, null],
    ['lists each game once when the option is on', { onePerGame: 'true' }, 'true'],
  ])('%s', async (_name, search: Record<string, string>, want) => {
    const requests: (string | null)[] = [];
    server.use(
      http.get(`${API_URL}/user-games`, ({ request }) => {
        requests.push(new URL(request.url).searchParams.get('one_per_game'));
        return HttpResponse.json({ user_games: [], total: 0, page: 1, per_page: 25, pages: 0 });
      }),
    );
    renderLibrary(search);

    await waitFor(() => expect(requests.length).toBeGreaterThan(0));
    for (const got of requests) expect(got).toBe(want);
  });
});
