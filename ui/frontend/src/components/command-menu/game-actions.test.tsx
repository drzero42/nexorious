import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { createMemoryHistory, createRouter, RouterProvider } from '@tanstack/react-router';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { configure, render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';
import { routeTree } from '@/routeTree.gen';

// The real app: which game is current depends on the page and on what has the
// focus in it.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));
vi.mock('@/providers', () => {
  const Children = ({ children }: { children: ReactNode }) => <>{children}</>;
  return {
    useAuth: () => ({
      user: { username: 'abo', isAdmin: false },
      isAuthenticated: true,
      isLoading: false,
    }),
    // The test's own query client is around the router.
    QueryProvider: Children,
    AuthProvider: Children,
  };
});

configure({ asyncUtilTimeout: 3000 });

const API = '/api';

function tag(id: string, name: string) {
  return { id, user_id: 'u', name, color: null, created_at: '', updated_at: '' };
}

function userGame(id: string, title: string, overrides: object = {}) {
  return {
    id,
    game: { id: Number(id.slice(1)), title, igdb_game_type: 0 },
    personal_rating: null,
    is_loved: false,
    play_status: 'not_started',
    is_wishlisted: false,
    hours_played: 0,
    personal_notes: null,
    platforms: [] as object[],
    tags: [] as ReturnType<typeof tag>[],
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    ...overrides,
  };
}

type Game = ReturnType<typeof userGame>;

const finished = ['completed', 'mastered', 'dominated', 'dropped', 'not_interested'];

/** A server with a small Collection, which the requests change. */
function serve(initial: Game[]) {
  const state = {
    games: initial,
    tags: [tag('t1', 'Co-op'), tag('t2', 'Short'), tag('t3', 'Cozy')],
    pools: [
      { id: 'p1', name: 'Up next' },
      { id: 'p2', name: 'Weekend' },
    ],
    members: { p1: [] as string[], p2: [] as string[] } as Record<string, string[]>,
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
    http.get(`${API}/settings`, () => HttpResponse.json({})),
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
        queue: [],
        candidates: state.games.filter((g) => state.members[pool.id].includes(g.id)),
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

function renderApp(at: string) {
  const router = createRouter({
    routeTree,
    history: createMemoryHistory({ initialEntries: [at] }),
  });
  render(<RouterProvider router={router} />);
  return router;
}

let user: ReturnType<typeof userEvent.setup>;

beforeEach(() => {
  sessionStorage.clear();
  user = userEvent.setup();
  vi.mocked(window.matchMedia).mockImplementation(
    (query: string) =>
      ({
        matches: false,
        media: query,
        addEventListener() {},
        removeEventListener() {},
        addListener() {},
        removeListener() {},
      }) as never,
  );
});

const box = async () => within(await screen.findByRole('dialog')).findByRole('combobox');
const option = (name: string | RegExp) => screen.findByRole('option', { name });
const optionNames = () => screen.queryAllByRole('option').map((o) => o.textContent);
const selected = () =>
  screen.getAllByRole('option').find((o) => o.getAttribute('data-selected') === 'true')
    ?.textContent;
const menuClosed = () =>
  waitFor(() => expect(screen.queryByRole('listbox')).not.toBeInTheDocument());

async function pressShortcut() {
  await user.keyboard('{Control>}k{/Control}');
  await box();
}

/** Focuses a game in a list, as Tab does, and opens the menu. */
async function openOn(title: string) {
  (await screen.findByRole('link', { name: title })).focus();
  await pressShortcut();
}

/** The items of the group named after the current game. */
async function gameActions(title: string) {
  const group = await screen.findByRole('group', { name: title });
  return within(group)
    .getAllByRole('option')
    .map((o) => o.textContent);
}

const actions = ['Set play status…', 'Love', 'Pools…', 'Tags…', 'Edit', 'Remove'];
const wishlistActions = [
  'Set play status…',
  'Love',
  'Pools…',
  'Tags…',
  'Move to library',
  'Edit',
  'Remove',
];

describe('the current game', () => {
  it("is the open one on a game's page, its actions listed first", async () => {
    serve([userGame('g1', 'Hades')]);
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    expect(await gameActions('Hades')).toEqual(actions);
    expect(optionNames().slice(0, 7)).toEqual([...actions, 'Dashboard']);
    expect(selected()).toBe('Set play status…');
  });

  it.each(['/games', '/games?view=list'])('is the focused one in the Library at %s', async (at) => {
    serve([userGame('g1', 'Hades'), userGame('g2', 'Celeste')]);
    renderApp(at);
    await openOn('Celeste');
    expect(await gameActions('Celeste')).toEqual(actions);
  });

  it('is the focused one on the Wishlist, which can move to the library', async () => {
    serve([userGame('g1', 'Hades', { is_wishlisted: true })]);
    renderApp('/wishlist');
    await openOn('Hades');
    expect(await gameActions('Hades')).toEqual(wishlistActions);
  });

  it('is the focused one in a Pool, a suggestion included', async () => {
    const state = serve([userGame('g1', 'Hades'), userGame('g2', 'Celeste')]);
    state.members.p1 = ['g1'];
    renderApp('/pools/p1');
    await openOn('Hades');
    expect(await gameActions('Hades')).toEqual(actions);
    await user.keyboard('{Escape}');
    await menuClosed();
    await openOn('Celeste');
    expect(await gameActions('Celeste')).toEqual(actions);
  });

  it.each(['/games', '/games/g1/edit'])('is none at %s with no game focused', async (at) => {
    serve([userGame('g1', 'Hades')]);
    renderApp(at);
    await screen.findAllByText('Hades');
    await pressShortcut();
    await option('Dashboard');
    expect(optionNames()[0]).toBe('Dashboard');
    expect(screen.queryByRole('group', { name: 'Hades' })).not.toBeInTheDocument();
  });
});

describe('setting the play status', () => {
  it('applies the one picked, closes the menu and gives the focus back to the game', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set play status…'));
    expect(screen.getByRole('dialog', { name: 'Set play status' })).toHaveAccessibleDescription(
      'Hades',
    );
    expect(await box()).toHaveFocus();
    await user.type(await box(), 'mast{Enter}');
    await menuClosed();
    await waitFor(() => expect(state.games[0].play_status).toBe('mastered'));
    await waitFor(() => expect(screen.getByRole('link', { name: 'Hades' })).toHaveFocus());
  });

  it('goes back to the menu with Esc, which closes it with another', async () => {
    serve([userGame('g1', 'Hades')]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Tags…'));
    await option('Co-op');
    await user.keyboard('{Escape}');
    await option('Dashboard');
    expect(selected()).toBe('Tags…');
    expect(await box()).toHaveFocus();
    await user.keyboard('{Escape}');
    await menuClosed();
  });

  it('shows the error of one that fails, and the status the game has', async () => {
    serve([userGame('g1', 'Hades', { play_status: 'in_progress' })]);
    server.use(
      http.put(`${API}/user-games/:id`, () =>
        HttpResponse.json({ message: 'the server is on fire' }, { status: 500 }),
      ),
    );
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Set play status…'));
    await user.click(await option('Completed'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('the server is on fire'));
    await pressShortcut();
    await user.click(await option('Set play status…'));
    expect(await option('In Progress')).toHaveAttribute('aria-checked', 'true');
    expect(await option('Completed')).toHaveAttribute('aria-checked', 'false');
  });
});

describe('loving', () => {
  it('loves the game, and then offers to unlove it', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Love'));
    await menuClosed();
    await waitFor(() => expect(state.games[0].is_loved).toBe(true));
    await screen.findByRole('img', { name: 'Loved' });
    await pressShortcut();
    await user.click(await option('Unlove'));
    await waitFor(() => expect(state.games[0].is_loved).toBe(false));
  });
});

describe('the tags', () => {
  const checked = async (name: string) => (await option(name)).getAttribute('aria-checked');

  it('are a checklist that stays open and offers to create the name typed', async () => {
    const state = serve([userGame('g1', 'Hades', { tags: [tag('t2', 'Short')] })]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Tags…'));
    await waitFor(async () => expect(await checked('Short')).toBe('true'));
    expect(await checked('Co-op')).toBe('false');
    await user.click(await option('Short'));
    await waitFor(() => expect(state.games[0].tags).toEqual([]));

    await user.type(await box(), 'CO-OP');
    await option('Co-op');
    expect(screen.queryByRole('option', { name: /Create/ })).not.toBeInTheDocument();
    await user.clear(await box());
    await user.type(await box(), 'Roguelike{Enter}');
    await waitFor(async () => expect(await checked('Roguelike')).toBe('true'));
    expect(await box()).toHaveValue('');
    await waitFor(() => expect(state.games[0].tags.map((t) => t.name)).toEqual(['Roguelike']));
  });

  it('keep every one of several quick changes, also over closing the menu', async () => {
    const state = serve([userGame('g1', 'Hades', { tags: [tag('t2', 'Short')] })]);
    const held = heldResponse();
    server.use(
      http.put(
        `${API}/user-games/:id/tags`,
        async () => {
          await held.released;
        },
        { once: true },
      ),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Tags…'));
    await waitFor(async () => expect(await checked('Short')).toBe('true'));
    await user.click(await option('Co-op'));
    await user.click(await option('Short'));
    expect(await checked('Co-op')).toBe('true');
    expect(await checked('Short')).toBe('false');
    await user.keyboard('{Escape}{Escape}');
    await menuClosed();

    await openOn('Hades');
    await user.click(await option('Tags…'));
    await waitFor(async () => expect(await checked('Co-op')).toBe('true'));
    await user.click(await option('Cozy'));
    held.release();
    await waitFor(() => expect(state.games[0].tags.map((t) => t.name)).toEqual(['Co-op', 'Cozy']));
    expect(await checked('Co-op')).toBe('true');
    expect(await checked('Short')).toBe('false');
    expect(await checked('Cozy')).toBe('true');
  });

  it('show an error for a change that fails, and what the game has', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    server.use(
      http.put(
        `${API}/user-games/:id/tags`,
        () => HttpResponse.json({ message: 'the server is on fire' }, { status: 500 }),
        { once: true },
      ),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Tags…'));
    await user.click(await option('Co-op'));
    await user.click(await option('Cozy'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('the server is on fire'));
    await waitFor(() => expect(state.games[0].tags.map((t) => t.name)).toEqual(['Cozy']));
    await waitFor(async () => expect(await checked('Co-op')).toBe('false'));
    expect(await checked('Cozy')).toBe('true');
  });
});

describe('the pools', () => {
  const checked = async (name: string) => (await option(name)).getAttribute('aria-checked');

  it('stay on the game that was current when it leaves the list behind the menu', async () => {
    const state = serve([userGame('g1', 'Hades'), userGame('g2', 'Celeste')]);
    state.members.p1 = ['g1'];
    server.use(
      http.get(`${API}/user-games`, () =>
        HttpResponse.json({ user_games: [], total: 0, page: 1, per_page: 24, pages: 1 }),
      ),
    );
    renderApp('/pools/p1');
    await openOn('Hades');
    await user.click(await option('Pools…'));
    await waitFor(async () => expect(await checked('Up next')).toBe('true'));
    await user.click(await option('Up next'));
    await waitFor(() =>
      expect(screen.queryByText('Hades', { selector: 'a' })).not.toBeInTheDocument(),
    );
    expect(state.members.p1).toEqual([]);

    await user.click(await option('Weekend'));
    await waitFor(() => expect(state.members.p2).toEqual(['g1']));
    await user.keyboard('{Escape}');
    expect(await gameActions('Hades')).toEqual(actions);
    await user.click(await option('Love'));
    await waitFor(() => expect(state.games[0].is_loved).toBe(true));
  });

  it('offer to create the name typed, with the game in it', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Pools…'));
    await option('Weekend');
    await user.type(await box(), 'Holidays');
    await user.click(await option("Create 'Holidays'"));
    await waitFor(async () => expect(await checked('Holidays')).toBe('true'));
    expect(state.members.p3).toEqual(['g1']);
  });

  it('show an error for a change that fails, and what the game is in', async () => {
    serve([userGame('g1', 'Hades')]);
    server.use(
      http.post(`${API}/pools/:id/games`, () =>
        HttpResponse.json({ message: 'the server is on fire' }, { status: 500 }),
      ),
    );
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Pools…'));
    await user.click(await option('Weekend'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('the server is on fire'));
    await waitFor(async () => expect(await checked('Weekend')).toBe('false'));
  });
});

describe('moving to the library', () => {
  it('opens the dialog for the game', async () => {
    const state = serve([userGame('g1', 'Hades', { is_wishlisted: true })]);
    renderApp('/wishlist');
    await openOn('Hades');
    await user.click(await option('Move to library'));
    const dialog = await screen.findByRole('dialog', { name: 'Move to library' });
    expect(within(dialog).getByRole('button', { name: 'Move to library' })).toBeDisabled();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(screen.getByRole('link', { name: 'Hades' })).toHaveFocus());
    expect(state.writes).toEqual([]);
  });

  it('offers the platforms IGDB lists for the game first', async () => {
    const hades = userGame('g1', 'Hades', { is_wishlisted: true });
    Object.assign(hades.game, { igdb_platform_ids: '[167]' });
    serve([hades]);
    server.use(
      http.get(`${API}/platforms`, () =>
        HttpResponse.json({
          platforms: [
            { name: 'android', display_name: 'Android', igdb_platform_id: 34 },
            { name: 'playstation-5', display_name: 'PlayStation 5', igdb_platform_id: 167 },
          ],
        }),
      ),
    );
    renderApp('/wishlist');
    await openOn('Hades');
    await user.click(await option('Move to library'));
    const dialog = await screen.findByRole('dialog', { name: 'Move to library' });
    expect(
      await within(dialog).findByRole('checkbox', { name: 'PlayStation 5' }),
    ).toBeInTheDocument();
    expect(within(dialog).queryByRole('checkbox', { name: 'Android' })).not.toBeInTheDocument();
  });

  it('keeps the dialog open while it saves, so that it can show an error', async () => {
    serve([userGame('g1', 'Hades', { is_wishlisted: true })]);
    const held = heldResponse();
    server.use(
      http.post(`${API}/user-games/:id/move-to-library`, async () => {
        await held.released;
        return HttpResponse.json({ message: 'the server is on fire' }, { status: 500 });
      }),
    );
    renderApp('/wishlist');
    await openOn('Hades');
    await user.click(await option('Move to library'));
    const dialog = await screen.findByRole('dialog', { name: 'Move to library' });
    await user.click((await within(dialog).findAllByRole('checkbox'))[0]);
    await user.click(within(dialog).getByRole('button', { name: 'Move to library' }));
    await user.keyboard('{Escape}{Escape}');
    held.release();
    expect(await within(dialog).findByText('the server is on fire')).toBeInTheDocument();
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
  });
});

describe('editing', () => {
  it('waits for the changes made through the menu, which the form would undo', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    const held = heldResponse();
    server.use(
      http.put(
        `${API}/user-games/:id/tags`,
        async () => {
          await held.released;
        },
        { once: true },
      ),
    );
    const router = renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Tags…'));
    await user.click(await option('Co-op'));
    await user.click(await option('Cozy'));
    await user.keyboard('{Escape}');
    await user.click(await option('Love'));
    await pressShortcut();
    await user.click(await option('Edit'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1/edit'));
    await menuClosed();
    expect(screen.queryByRole('button', { name: 'Save Changes' })).not.toBeInTheDocument();

    held.release();
    await user.click((await screen.findAllByRole('button', { name: 'Save Changes' }))[0]);
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1'));
    expect(state.games[0].tags.map((t) => t.name)).toEqual(['Co-op', 'Cozy']);
    expect(state.games[0].is_loved).toBe(true);
  });

  it("opens the Edit page, from which the game's page leads back to the list", async () => {
    sessionStorage.setItem('game_return', JSON.stringify({ to: '/pools', label: 'pool' }));
    serve([userGame('g1', 'Hades')]);
    const router = renderApp('/games?q=had&view=list');
    await openOn('Hades');
    await user.click(await option('Edit'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1/edit'));
    await user.click((await screen.findAllByRole('button', { name: 'Cancel' }))[0]);
    await user.click(await screen.findByRole('button', { name: 'Back to Games' }));
    await waitFor(() => expect(router.state.location.pathname).toBe('/games'));
    expect(router.state.location.search).toEqual({ q: 'had', view: 'list' });
  });

  it("keeps where the game's page leads back to", async () => {
    sessionStorage.setItem('game_return', JSON.stringify({ to: '/wishlist', label: 'wishlist' }));
    serve([userGame('g1', 'Hades')]);
    const router = renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Edit'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1/edit'));
    await user.click((await screen.findAllByRole('button', { name: 'Cancel' }))[0]);
    expect(await screen.findByRole('button', { name: 'Back to Wishlist' })).toBeInTheDocument();
  });
});

describe('removing', () => {
  const confirm = async () =>
    user.click(
      within(await screen.findByRole('alertdialog')).getByRole('button', { name: 'Remove' }),
    );

  it('asks first, and stays on the list', async () => {
    const state = serve([userGame('g1', 'Hades'), userGame('g2', 'Celeste')]);
    const router = renderApp('/games?view=list');
    await openOn('Hades');
    await user.click(await option('Remove'));
    await screen.findByRole('alertdialog');
    expect(state.writes).toEqual([]);
    await confirm();
    await waitFor(() =>
      expect(screen.queryByRole('link', { name: 'Hades' })).not.toBeInTheDocument(),
    );
    expect(state.writes).toEqual(['DELETE /api/user-games/g1']);
    expect(router.state.location.href).toBe('/games?view=list');
  });

  it("goes where the game's page leads back to", async () => {
    sessionStorage.setItem('game_return', JSON.stringify({ to: '/wishlist', label: 'wishlist' }));
    serve([userGame('g1', 'Hades')]);
    const router = renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Remove'));
    await confirm();
    await waitFor(() => expect(router.state.location.pathname).toBe('/wishlist'));
  });

  it('shows an error when it fails, and keeps the page', async () => {
    serve([userGame('g1', 'Hades')]);
    server.use(
      http.delete(`${API}/user-games/:id`, () =>
        HttpResponse.json({ message: 'the server is on fire' }, { status: 500 }),
      ),
    );
    const router = renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Remove'));
    await confirm();
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('the server is on fire'));
    expect(router.state.location.pathname).toBe('/games/g1');
  });
});
