import { describe, it, expect, vi, beforeEach } from 'vitest';
import userEvent from '@testing-library/user-event';
import {
  createMemoryHistory,
  createRootRoute,
  createRoute,
  createRouter,
  Outlet,
  RouterProvider,
} from '@tanstack/react-router';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { configure, fireEvent, render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';
import { Dialog, DialogContent, DialogDescription, DialogTitle } from '@/components/ui/dialog';
import { Popover, PopoverContent, PopoverTrigger } from '@/components/ui/popover';
import { useUserGame } from '@/hooks';
import { getGameReturn } from '@/lib/game-return';
import { Route as AddGameRoute } from '@/routes/_authenticated/games/add.index';
import { CommandMenuProvider, useOpenCommandMenu } from './index';

// The real router: where an item leads is what these tests check.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));

const { auth } = vi.hoisted(() => ({ auth: { isAdmin: false } }));
vi.mock('@/providers', () => ({
  useAuth: () => ({ user: { username: 'abo', isAdmin: auth.isAdmin } }),
}));

configure({ asyncUtilTimeout: 4000 });

const API_URL = '/api';

const pc = { name: 'pc-windows', display_name: 'PC', icon_url: null };

function found(id: string, title: string, overrides: object = {}) {
  return {
    id,
    title,
    release_date: '2018-09-07T00:00:00Z',
    cover_art_url: null,
    igdb_game_type: 0,
    play_status: 'completed',
    is_wishlisted: false,
    platforms: [pc],
    ...overrides,
  };
}

function syncConfig(storefront: string, overrides: object = {}) {
  return {
    id: storefront,
    user_id: 'u',
    storefront,
    frequency: 'manual',
    last_synced_at: null,
    created_at: '2026-01-01T00:00:00Z',
    updated_at: '2026-01-01T00:00:00Z',
    connected: true,
    credentials_error: false,
    disabled: false,
    ...overrides,
  };
}

interface Served {
  configs?: object[];
  syncing?: string[];
  running?: string[];
  results?: Record<string, object>;
}

/** Serves what the menu asks for; started holds the syncs and exports begun. */
function serve({ configs = [], syncing = [], running = [], results = {} }: Served = {}) {
  const started: string[] = [];
  server.use(
    http.get(`${API_URL}/sync/config`, () => HttpResponse.json({ configs, total: configs.length })),
    http.get(`${API_URL}/platforms/storefronts`, () =>
      HttpResponse.json({
        storefronts: [
          { name: 'steam', display_name: 'Steam' },
          { name: 'gog', display_name: 'GOG' },
          { name: 'humble-bundle', display_name: 'Humble Bundle' },
        ],
      }),
    ),
    http.get(`${API_URL}/sync/:storefront/status`, ({ params }) => {
      const active = syncing.includes(params.storefront as string);
      return HttpResponse.json({
        storefront: params.storefront,
        is_syncing: active,
        last_synced_at: null,
        active_job_id: active ? 'job' : null,
        external_game_count: 0,
      });
    }),
    http.post(`${API_URL}/sync/:storefront`, ({ params }) => {
      started.push(`sync ${params.storefront as string}`);
      return HttpResponse.json({ job_id: 'job', message: '', status: 'pending' });
    }),
    http.get(`${API_URL}/jobs/status/:type`, ({ params }) => {
      const active = running.includes(params.type as string);
      return HttpResponse.json({
        is_active: active,
        active_job_id: active ? 'job' : null,
        last_completed_job_id: null,
        last_completed_at: null,
      });
    }),
    http.get(`${API_URL}/jobs/pending-review-count`, () =>
      HttpResponse.json({ pending_review_count: 0, counts_by_source: {} }),
    ),
    http.get(`${API_URL}/import/sources`, () => HttpResponse.json([])),
    http.get(`${API_URL}/library/smells`, () => HttpResponse.json([])),
    http.get('/health', () => HttpResponse.json({ igdb_status: 'ok' })),
    http.post(`${API_URL}/export/:format`, ({ params }) => {
      started.push(`export ${params.format as string}`);
      return HttpResponse.json({ job_id: 'job', estimated_items: 3, status: 'pending' });
    }),
    http.get(`${API_URL}/user-games/:id`, ({ params }) =>
      HttpResponse.json({
        id: params.id,
        game: { id: 1, title: `Title of ${params.id as string}` },
        platforms: [],
      }),
    ),
    http.get(`${API_URL}/search`, ({ request }) => {
      const q = new URL(request.url).searchParams.get('q') ?? '';
      return HttpResponse.json({ games: [], more_games: false, pools: [], ...results[q] });
    }),
  );
  return { started };
}

function Shell() {
  const openMenu = useOpenCommandMenu();
  return (
    <>
      <button onClick={openMenu}>open the menu</button>
      <input aria-label="some field" />
      <Popover>
        <PopoverTrigger>filters</PopoverTrigger>
        <PopoverContent>a popover</PopoverContent>
      </Popover>
      <Outlet />
    </>
  );
}

function GamePage() {
  const { data } = useUserGame(location().split('/')[2]);
  return <p>{data ? `page of ${data.game.title}` : 'loading'}</p>;
}

let location: () => string;

function renderApp(at = '/dashboard') {
  const root = createRootRoute({
    component: () => (
      <CommandMenuProvider>
        <Shell />
      </CommandMenuProvider>
    ),
  });
  const page = (path: string, component: () => React.ReactNode = () => null) =>
    createRoute({ getParentRoute: () => root, path, component });
  const router = createRouter({
    routeTree: root.addChildren([
      ...['/dashboard', '/games', '/tags', '/profile', '/import-export', '/pools/$id'].map((p) =>
        page(p),
      ),
      page('/sync/$storefront'),
      page('/admin/users'),
      page('/games/$id', GamePage),
      createRoute({
        getParentRoute: () => root,
        path: '/games/add',
        validateSearch: AddGameRoute.options.validateSearch as never,
        component: AddGameRoute.options.component,
      }) as never,
    ]),
    history: createMemoryHistory({ initialEntries: [at] }),
  });
  location = () => router.state.location.pathname;
  render(<RouterProvider router={router as never} />);
  return router;
}

const box = () => screen.findByRole('combobox');
const option = (name: string | RegExp) => screen.findByRole('option', { name });
const options = () => screen.getAllByRole('option').map((o) => o.textContent);
const selected = () =>
  screen.getAllByRole('option').find((o) => o.getAttribute('data-selected') === 'true')
    ?.textContent;

let user: ReturnType<typeof userEvent.setup>;

async function openMenu() {
  await user.click(await screen.findByRole('button', { name: 'open the menu' }));
  return box();
}

beforeEach(() => {
  auth.isAdmin = false;
  sessionStorage.clear();
  user = userEvent.setup();
  vi.mocked(window.matchMedia).mockImplementation(
    (query: string) =>
      ({ matches: false, media: query, addEventListener() {}, removeEventListener() {} }) as never,
  );
});

describe('opening the Command menu', () => {
  it('opens with Ctrl K while typing in a text field, and closes with it', async () => {
    serve();
    renderApp();
    await user.click(await screen.findByRole('textbox', { name: 'some field' }));
    await user.keyboard('{Control>}k{/Control}');
    expect(await box()).toHaveFocus();
    await user.keyboard('{Control>}k{/Control}');
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    await waitFor(() => expect(screen.getByRole('textbox', { name: 'some field' })).toHaveFocus());
  });

  it('does nothing while another dialog is open', async () => {
    serve();
    renderApp();
    await screen.findByRole('button', { name: 'open the menu' });
    render(
      <Dialog open>
        <DialogContent>
          <DialogTitle>another dialog</DialogTitle>
          <DialogDescription>open</DialogDescription>
        </DialogContent>
      </Dialog>,
    );
    fireEvent.keyDown(document.body, { key: 'k', ctrlKey: true });
    expect(screen.getAllByRole('dialog')).toHaveLength(1);
    expect(screen.queryByRole('combobox')).not.toBeInTheDocument();
  });

  it('opens over a popover, which is no dialog to the user', async () => {
    serve();
    renderApp();
    await user.click(await screen.findByRole('button', { name: 'filters' }));
    await screen.findByText('a popover');
    await user.keyboard('{Control>}k{/Control}');
    expect(await box()).toBeInTheDocument();
  });

  it('is presented as finding a game on a phone, with what it finds first', async () => {
    vi.mocked(window.matchMedia).mockImplementation(
      (query: string) =>
        ({
          matches: query === '(max-width: 767px)',
          media: query,
          addEventListener() {},
          removeEventListener() {},
        }) as never,
    );
    serve({ results: { tag: { games: [found('g1', 'Tag Team')] } } });
    renderApp();
    const input = await openMenu();
    expect(screen.getByRole('dialog', { name: 'Find a game' })).toHaveAccessibleDescription(
      'Do I already own this, and on what?',
    );
    await user.type(input, 'tag');
    await option(/Tag Team/);
    expect(options()).toEqual([expect.stringMatching(/^Tag Team/), 'Tags', "Add 'tag'…"]);
    expect(selected()).toMatch(/^Tag Team/);
  });
});

describe('the empty Command menu', () => {
  it('lists the pages, then the things to do, without the admin pages', async () => {
    serve({ configs: [syncConfig('steam'), syncConfig('gog', { connected: false })] });
    renderApp();
    await openMenu();
    await option('Sync Steam');
    expect(options()).toEqual([
      'Dashboard',
      'Library',
      'Wishlist',
      'Sync',
      'Tags',
      'Planning',
      'Library Health',
      'Import / Export',
      'Help',
      'Profile',
      'Steam sync page',
      'Add Game',
      'Sync Steam',
      'Export as JSON',
      'Export as CSV',
      'Keyboard shortcuts',
    ]);
  });

  it('lists the admin pages for an admin, and goes to the page picked', async () => {
    auth.isAdmin = true;
    serve();
    renderApp();
    await user.type(await openMenu(), 'user man');
    await user.click(await option('User Management'));
    await waitFor(() => expect(location()).toBe('/admin/users'));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});

describe('finding', () => {
  it('shows what a game is and on what the user has it, with a note when there are more', async () => {
    serve({
      results: {
        spider: {
          games: [
            found('g1', 'Spider-Man'),
            found('g2', 'Spider-Man 2', { is_wishlisted: true, platforms: [] }),
            found('g3', 'Spider-Man: The Heist', { igdb_game_type: 1 }),
          ],
          more_games: true,
          pools: [{ id: 'p1', name: 'Spider games', color: null }],
        },
      },
    });
    renderApp();
    await user.type(await openMenu(), 'spider');
    const owned = await option(/^\S*Spider-Man2018/);
    expect(within(owned).getByText('Completed')).toBeInTheDocument();
    expect(within(owned).getByText('PC')).toBeInTheDocument();
    expect(within(owned).queryByText('Wishlisted')).not.toBeInTheDocument();
    expect(within(await option(/Spider-Man 2/)).getByText('Wishlisted')).toBeInTheDocument();
    expect(within(await option(/The Heist/)).getByText('DLC')).toBeInTheDocument();
    expect(screen.getByRole('status')).toHaveTextContent('Only the first 3 games are shown');
    // Enter opens the first game found, although it arrived after "Add".
    expect(selected()).toMatch(/^Spider-Man/);

    await user.click(await option('Spider games'));
    await waitFor(() => expect(location()).toBe('/pools/p1'));
  });

  it('selects nothing for Enter while the search runs and only "Add" is listed', async () => {
    serve();
    const held = heldResponse();
    server.use(
      http.get(`${API_URL}/search`, async () => {
        await held.released;
        return HttpResponse.json({ games: [found('g1', 'Hades')], more_games: false, pools: [] });
      }),
    );
    renderApp();
    await user.type(await openMenu(), 'hades{Enter}');
    expect(options()).toEqual(["Add 'hades'…"]);
    expect(location()).toBe('/dashboard');
    held.release();
    await option(/^Hades/);
    await user.keyboard('{Enter}');
    await waitFor(() => expect(location()).toBe('/games/g1'));
  });

  it('does not open a result of the query before while the search runs', async () => {
    serve({ results: { portal: { games: [found('g1', 'Portal')] } } });
    renderApp();
    const input = await openMenu();
    await user.type(input, 'portal');
    await option(/^Portal/);
    const held = heldResponse();
    server.use(
      http.get(`${API_URL}/search`, async () => {
        await held.released;
        return HttpResponse.json({
          games: [found('g2', 'Portal 2')],
          more_games: false,
          pools: [],
        });
      }),
    );
    await user.type(input, ' 2{Enter}');
    expect(input).toBeInTheDocument();
    held.release();
    await option(/^Portal 22/);
    await user.keyboard('{Enter}');
    await waitFor(() => expect(location()).toBe('/games/g2'));
  });

  it('comes back to the game whose page the user was on, otherwise to the Library', async () => {
    serve({ results: { hades: { games: [found('g2', 'Hades')] } } });
    renderApp('/games/g1');
    await screen.findByText('page of Title of g1');
    await user.type(await openMenu(), 'hades');
    await user.click(await option(/^Hades/));
    await waitFor(() => expect(location()).toBe('/games/g2'));
    expect(getGameReturn('g2')).toMatchObject({
      to: '/games/$id',
      params: { id: 'g1' },
      title: 'Title of g1',
    });
  });

  it('comes back to the Library from a game opened on another page', async () => {
    sessionStorage.setItem('game_return', JSON.stringify({ to: '/wishlist', label: 'wishlist' }));
    serve({ results: { hades: { games: [found('g2', 'Hades')] } } });
    renderApp();
    await user.type(await openMenu(), 'hades');
    await user.click(await option(/^Hades/));
    await waitFor(() => expect(location()).toBe('/games/g2'));
    expect(getGameReturn('g2')).toEqual({ to: '/games', label: 'games' });
  });

  it('ends with adding what was typed, which opens Add game with it filled in', async () => {
    serve();
    renderApp();
    await user.type(await openMenu(), '1942');
    await user.click(await option("Add '1942'…"));
    await waitFor(() => expect(location()).toBe('/games/add'));
    await waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
    expect(await box()).toHaveValue('1942');
    expect(await box()).toHaveFocus();
  });
});

describe('doing', () => {
  it('starts a sync at once', async () => {
    const { started } = serve({ configs: [syncConfig('steam')] });
    renderApp();
    await openMenu();
    await user.click(await option('Sync Steam'));
    await waitFor(() => expect(toast.success).toHaveBeenCalledWith('Steam sync started'));
    expect(started).toEqual(['sync steam']);
  });

  it('offers no sync that runs already or that this server cannot run', async () => {
    serve({
      configs: [
        syncConfig('steam'),
        syncConfig('gog'),
        syncConfig('humble-bundle', { disabled: true }),
      ],
      syncing: ['gog'],
    });
    renderApp();
    await openMenu();
    await waitFor(async () =>
      expect(await option('Sync GOG')).toHaveAttribute('aria-disabled', 'true'),
    );
    expect(await option('Sync Humble Bundle')).toHaveAttribute('aria-disabled', 'true');
    expect(await option('Sync Steam')).toHaveAttribute('aria-disabled', 'false');
  });

  it('starts an export at once and opens the Import/Export page', async () => {
    const { started } = serve();
    renderApp();
    await openMenu();
    await user.click(await option('Export as CSV'));
    await waitFor(() => expect(location()).toBe('/import-export'));
    await waitFor(() => expect(started).toEqual(['export csv']));
  });

  it.each(['import', 'export'])('offers no export while an %s runs', async (kind) => {
    serve({ running: [kind] });
    renderApp();
    await openMenu();
    for (const name of ['Export as JSON', 'Export as CSV']) {
      await waitFor(async () =>
        expect(await option(name)).toHaveAttribute('aria-disabled', 'true'),
      );
    }
  });
});
