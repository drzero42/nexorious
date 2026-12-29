import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { http, HttpResponse } from 'msw';
import { routeTree } from '@/routeTree.gen';
import { server } from '@/test/mocks/server';
import { render } from '@/test/test-utils';

export const API = '/api';

export function tag(id: string, name: string) {
  return { id, user_id: 'u', name, color: null, created_at: '', updated_at: '' };
}

type Copy = ReturnType<typeof copy>;

export function userGame(id: string, title: string, overrides: object = {}) {
  return {
    id,
    game: { id: Number(id.slice(1)), title, igdb_game_type: 0 },
    personal_rating: null,
    is_loved: false,
    play_status: 'not_started',
    is_wishlisted: false,
    hours_played: 0,
    personal_notes: null,
    platforms: [] as Copy[],
    tags: [] as ReturnType<typeof tag>[],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

type Game = ReturnType<typeof userGame>;

/** A platform with its storefronts, each a `[name, display name]`. */
export function platform(
  [name, display_name]: [string, string],
  storefronts: [string, string][] = [],
  overrides: object = {},
) {
  return {
    name,
    display_name,
    icon_url: `/logos/${name}.svg`,
    storefronts: storefronts.map(([name, display_name]) => ({
      name,
      display_name,
      icon_url: `/logos/${name}.svg`,
    })),
    ...overrides,
  };
}

const platforms = [
  platform(['android', 'Android']),
  platform(
    ['pc-windows', 'PC (Windows)'],
    [
      ['steam', 'Steam'],
      ['gog', 'GOG'],
    ],
  ),
  platform(['playstation-5', 'PlayStation 5'], [['psn', 'PlayStation Store']]),
];

/** A Copy as the server answers it, with the platform and storefront it names. */
export function copy(id: string, on: string, storefront: string | null, overrides: object = {}) {
  const platform_details = platforms.find((p) => p.name === on);
  return {
    id,
    platform: on,
    storefront,
    platform_details,
    storefront_details: platform_details?.storefronts.find((s) => s.name === storefront),
    is_available: true,
    hours_played: 0,
    ownership_status: 'owned',
    acquired_date: null as string | null,
    ...overrides,
  };
}

const finished = ['completed', 'mastered', 'dominated', 'dropped', 'not_interested'];

/** A server with a small Collection, which the requests change. */
export function serve(initial: Game[]) {
  const state = {
    games: initial,
    tags: [tag('t1', 'Co-op'), tag('t2', 'Short'), tag('t3', 'Cozy')],
    pools: [
      { id: 'p1', name: 'Up next' },
      { id: 'p2', name: 'Weekend' },
    ],
    /** The games in a pool's queue, which are members of it too. */
    queued: [] as string[],
    members: { p1: [] as string[], p2: [] as string[] } as Record<string, string[]>,
    settings: {} as { keyboard_shortcuts?: boolean },
    /** The changes made, as `METHOD path`. */
    writes: [] as string[],
  };
  const find = (id: unknown) => state.games.find((g) => g.id === id);
  const listed = (games: Game[]) => ({
    user_games: games,
    total: games.length,
    page: 1,
    per_page: 50,
    pages: 1,
  });
  const notFound = () => HttpResponse.json({ message: 'not found' }, { status: 404 });
  const listedPool = (p: { id: string; name: string }) => ({
    ...p,
    color: null,
    position: 0,
    has_filter: true,
    queue_count: 0,
    candidate_count: state.members[p.id].length,
  });

  server.events.removeAllListeners();
  server.events.on('request:start', ({ request }) => {
    if (request.method !== 'GET') {
      state.writes.push(`${request.method} ${new URL(request.url).pathname}`);
    }
  });
  server.use(
    http.get('/health', () => HttpResponse.json({ igdb_status: 'ok' })),
    http.get(`${API}/version`, () => HttpResponse.json({ version: 'dev' })),
    http.get(`${API}/changelog/unseen`, () => HttpResponse.json({ has_unseen: false })),
    http.get(`${API}/settings`, () => HttpResponse.json(state.settings)),
    http.patch(`${API}/settings`, async ({ request }) => {
      Object.assign(state.settings, await request.json());
      return HttpResponse.json(state.settings);
    }),
    http.get(`${API}/auth/me`, () => HttpResponse.json({ preferences: {} })),
    http.get(`${API}/sync/config`, () => HttpResponse.json({ configs: [], total: 0 })),
    http.get(`${API}/sync/config/:s`, () => HttpResponse.json({ connected: false })),
    http.get(`${API}/platforms/storefronts`, () => HttpResponse.json({ storefronts: [] })),
    http.get(`${API}/jobs/status/:type`, () => HttpResponse.json({ is_active: false })),
    http.get(`${API}/jobs/pending-review-count`, () =>
      HttpResponse.json({ pending_review_count: 0, counts_by_source: {} }),
    ),
    http.get(`${API}/import/sources`, () => HttpResponse.json([])),
    http.get(`${API}/library/smells`, () => HttpResponse.json([])),
    http.get(`${API}/search`, () => HttpResponse.json({ games: [], more_games: false, pools: [] })),
    http.get(`${API}/user-games/filter-options`, () =>
      HttpResponse.json({ genres: [], game_modes: [], themes: [], player_perspectives: [] }),
    ),
    http.get(`${API}/user-games/:id/dlc`, () =>
      HttpResponse.json({ parent: null, dlc: [], has_dlc: false, igdb_configured: true }),
    ),
    http.get(`${API}/user-games/:id/versions`, () =>
      HttpResponse.json({ other_versions: [], remakes: [], remake_of: null }),
    ),
    http.get(`${API}/user-games`, ({ request }) => {
      const params = new URL(request.url).searchParams;
      if (params.has('pool')) {
        const members = state.members[params.get('pool')!] ?? [];
        return HttpResponse.json(listed(state.games.filter((g) => !members.includes(g.id))));
      }
      const wishlist = params.get('wishlist') === 'true';
      return HttpResponse.json(listed(state.games.filter((g) => g.is_wishlisted === wishlist)));
    }),
    http.get(`${API}/user-games/:id`, ({ params }) => {
      const game = find(params.id);
      return game ? HttpResponse.json(game) : notFound();
    }),
    http.put(`${API}/user-games/:id`, async ({ params, request }) => {
      const game = find(params.id)!;
      Object.assign(game, await request.json());
      if (finished.includes(game.play_status)) {
        for (const p of Object.keys(state.members)) {
          state.members[p] = state.members[p].filter((id) => id !== game.id);
        }
      }
      return HttpResponse.json(game);
    }),
    http.delete(`${API}/user-games/:id`, ({ params }) => {
      state.games = state.games.filter((g) => g.id !== params.id);
      return new HttpResponse(null, { status: 204 });
    }),
    http.get(`${API}/platforms`, () => HttpResponse.json({ platforms })),
    http.post(`${API}/user-games/:id/platforms`, async ({ params, request }) => {
      const { platform, storefront, ...rest } = (await request.json()) as Copy;
      const game = find(params.id)!;
      const id = `c${game.platforms.length + 1}`;
      const added = copy(id, platform, storefront ?? null, rest);
      game.platforms = [...game.platforms, added];
      return HttpResponse.json(added, { status: 201 });
    }),
    // Changes what is sent. Raised hours start a game that was Not Started.
    http.put(`${API}/user-games/:id/platforms/:copy`, async ({ params, request }) => {
      const change = (await request.json()) as Partial<Copy>;
      const game = find(params.id)!;
      const old = game.platforms.find((c) => c.id === params.copy);
      if (!old) return notFound();
      const changed = { ...old, ...change };
      if (change.acquired_date === '') changed.acquired_date = null;
      if (changed.hours_played > old.hours_played && game.play_status === 'not_started') {
        game.play_status = 'in_progress';
      }
      game.platforms = game.platforms.map((c) => (c === old ? changed : c));
      return HttpResponse.json(changed);
    }),
    http.delete(`${API}/user-games/:id/platforms/:copy`, ({ params }) => {
      const game = find(params.id)!;
      game.platforms = game.platforms.filter((c) => c.id !== params.copy);
      return new HttpResponse(null, { status: 204 });
    }),
    http.post(`${API}/user-games/:id/move-to-library`, ({ params }) => {
      const game = find(params.id)!;
      game.is_wishlisted = false;
      return HttpResponse.json(game);
    }),
    // Replaces the whole set, creating the tags that don't exist.
    http.put(`${API}/user-games/:id/tags`, async ({ params, request }) => {
      const { tags } = (await request.json()) as { tags: string[] };
      for (const name of tags) {
        if (!state.tags.some((t) => t.name.toLowerCase() === name.toLowerCase())) {
          state.tags.push(tag(`t${state.tags.length + 1}`, name));
        }
      }
      const game = find(params.id)!;
      game.tags = state.tags.filter((t) =>
        tags.some((name) => name.toLowerCase() === t.name.toLowerCase()),
      );
      return HttpResponse.json({ ...game });
    }),
    http.get(`${API}/tags`, () => HttpResponse.json(state.tags)),
    http.get(`${API}/pools`, () => HttpResponse.json(state.pools.map(listedPool))),
    http.post(`${API}/pools`, async ({ request }) => {
      const { name } = (await request.json()) as { name: string };
      const pool = { id: `p${state.pools.length + 1}`, name };
      state.pools.push(pool);
      state.members[pool.id] = [];
      return HttpResponse.json(listedPool(pool), { status: 201 });
    }),
    http.get(`${API}/pools/memberships`, ({ request }) => {
      const id = new URL(request.url).searchParams.get('user_game_id')!;
      return HttpResponse.json(
        Object.entries(state.members)
          .filter(([, members]) => members.includes(id))
          .map(([pool_id]) => ({ pool_id, position: null })),
      );
    }),
    http.get(`${API}/pools/:id`, ({ params }) => {
      const pool = state.pools.find((p) => p.id === params.id)!;
      return HttpResponse.json({
        ...listedPool(pool),
        filter: null,
        queue: state.games.filter(
          (g) => state.members[pool.id].includes(g.id) && state.queued.includes(g.id),
        ),
        candidates: state.games.filter(
          (g) => state.members[pool.id].includes(g.id) && !state.queued.includes(g.id),
        ),
      });
    }),
    http.post(`${API}/pools/:id/games`, async ({ params, request }) => {
      const { user_game_id } = (await request.json()) as { user_game_id: string };
      state.members[params.id as string].push(user_game_id);
      return new HttpResponse(null, { status: 204 });
    }),
    http.delete(`${API}/pools/:id/games/:game`, ({ params }) => {
      const pool = params.id as string;
      state.members[pool] = state.members[pool].filter((id) => id !== params.game);
      return new HttpResponse(null, { status: 204 });
    }),
  );
  return state;
}

/** Renders the real app; the test file unmocks the router and mocks the providers. */
export function renderApp(at: string) {
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: [at] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}
