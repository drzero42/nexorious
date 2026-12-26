import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import { API, copy, platform, renderApp, serve, tag, userGame } from '@/test/collection-app';
import { configure, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { heldResponse } from '@/test/held-response';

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

/** Steam syncs by itself, so the Edit page locks the hours of Steam Copies. */
function syncSteam() {
  server.use(
    http.get(`${API}/sync/config/steam`, () =>
      HttpResponse.json({ storefront: 'steam', connected: true, frequency: 'daily' }),
    ),
  );
}

/** The items of the group named after the current game. */
async function gameActions(title: string) {
  const group = await screen.findByRole('group', { name: title });
  return within(group)
    .getAllByRole('option')
    .map((o) => o.textContent);
}

const common = ['Set play status…', 'Set rating…', 'Love', 'Pools…', 'Tags…'];
const last = ['Edit', 'Edit notes', 'Remove'];
const actions = [...common, 'Add platform…', ...last];
const wishlistActions = [...common, 'Move to library', ...last];
const copyActions = [
  'Add platform…',
  'Set ownership…',
  'Set hours played…',
  'Set acquired date…',
  'Remove platform…',
];

describe('the current game', () => {
  it("is the open one on a game's page, its actions listed first", async () => {
    serve([userGame('g1', 'Hades')]);
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    expect(await gameActions('Hades')).toEqual(actions);
    expect(optionNames().slice(0, 10)).toEqual([...actions, 'Dashboard']);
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

describe('the actions on Copies', () => {
  it('are all there for a Game with a Copy', async () => {
    serve([userGame('g1', 'Hades', { platforms: [copy('c1', 'pc-windows', 'steam')] })]);
    renderApp('/games');
    await openOn('Hades');
    expect(await gameActions('Hades')).toEqual([...common, ...copyActions, ...last]);
  });

  it('leave out the hours when the Edit page locks them', async () => {
    serve([userGame('g1', 'Hades', { platforms: [copy('c1', 'pc-windows', 'steam')] })]);
    syncSteam();
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await waitFor(async () =>
      expect(await gameActions('Hades')).toEqual([
        ...common,
        ...copyActions.filter((action) => action !== 'Set hours played…'),
        ...last,
      ]),
    );
  });
});

describe('setting the rating', () => {
  it('applies the one picked, and no rating clears it', async () => {
    const state = serve([userGame('g1', 'Hades', { is_wishlisted: true })]);
    renderApp('/wishlist');
    await openOn('Hades');
    await user.click(await option('Set rating…'));
    expect(optionNames()).toEqual([
      '1 star',
      '2 stars',
      '3 stars',
      '4 stars',
      '5 stars',
      'No rating',
    ]);
    await user.type(await box(), '4{Enter}');
    await menuClosed();
    await waitFor(() => expect(state.games[0].personal_rating).toBe(4));

    await openOn('Hades');
    await user.click(await option('Set rating…'));
    await waitFor(async () =>
      expect(await option('4 stars')).toHaveAttribute('aria-checked', 'true'),
    );
    await user.click(await option('No rating'));
    await waitFor(() => expect(state.games[0].personal_rating).toBeNull());
  });
});

describe('adding a platform', () => {
  it('asks for the storefront, and adds an owned Copy', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Add platform…'));
    await user.click(await option('PC (Windows)'));
    await option('GOG');
    expect(optionNames()).toEqual(['Steam', 'GOG', 'No storefront']);
    await user.type(await box(), 'gog{Enter}');
    await menuClosed();
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([
        expect.objectContaining({
          platform: 'pc-windows',
          storefront: 'gog',
          ownership_status: 'owned',
          hours_played: 0,
          acquired_date: null,
        }),
      ]),
    );
  });

  it('asks for no storefront where the platform has none', async () => {
    const state = serve([userGame('g1', 'Hades')]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Add platform…'));
    await user.click(await option('Android'));
    await menuClosed();
    await waitFor(() => expect(state.games[0].platforms).toHaveLength(1));
  });

  it('lists the platforms IGDB lists for the Game first', async () => {
    const hades = userGame('g1', 'Hades');
    Object.assign(hades.game, { igdb_platform_ids: '[167]' });
    serve([hades]);
    server.use(
      http.get(`${API}/platforms`, () =>
        HttpResponse.json({
          platforms: [
            platform(['android', 'Android'], [], { igdb_platform_ids: [34] }),
            platform(['playstation-5', 'PlayStation 5'], [], { igdb_platform_ids: [167] }),
          ],
        }),
      ),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Add platform…'));
    const listed = await screen.findByRole('group', { name: 'Available on these platforms' });
    expect(within(listed).getByRole('option')).toHaveTextContent('PlayStation 5');
    expect(optionNames()).toEqual(['PlayStation 5', 'Android']);
  });

  it('leaves out a platform that is off, and comes back from the choice to the same step', async () => {
    serve([userGame('g1', 'Hades')]);
    server.use(
      http.get(`${API}/platforms`, () =>
        HttpResponse.json({
          platforms: [
            platform(['android', 'Android'], [], { enabled: true }),
            platform(['playstation-5', 'PlayStation 5'], [], { enabled: false }),
          ],
        }),
      ),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Add platform…'));
    await option('Android');
    expect(optionNames()).toEqual(['Android']);
    const choose = screen.getByRole('button', { name: 'Choose which platforms you see' });
    await user.click(choose);
    await screen.findByRole('dialog', { name: 'Platforms' });
    await user.keyboard('{Escape}');
    await waitFor(() =>
      expect(screen.queryByRole('dialog', { name: 'Platforms' })).not.toBeInTheDocument(),
    );
    expect(choose).toHaveFocus();
    expect(optionNames()).toEqual(['Android']);
  });

  it('leaves out what the Game has already, also while that is being saved', async () => {
    serve([userGame('g1', 'Hades', { platforms: [copy('c1', 'android', null)] })]);
    const held = heldResponse();
    server.use(
      http.post(
        `${API}/user-games/:id/platforms`,
        async () => {
          await held.released;
        },
        { once: true },
      ),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Add platform…'));
    await option('PC (Windows)');
    expect(optionNames()).toEqual(['PC (Windows)', 'PlayStation 5']);
    await user.click(await option('PC (Windows)'));
    await user.click(await option('Steam'));
    await menuClosed();

    await openOn('Hades');
    await user.click(await option('Add platform…'));
    await user.click(await option('PC (Windows)'));
    await option('GOG');
    expect(optionNames()).toEqual(['GOG', 'No storefront']);
    held.release();
  });
});

describe('changing a Copy', () => {
  const steam = () =>
    copy('c1', 'pc-windows', 'steam', {
      hours_played: 12.5,
      is_available: false,
      acquired_date: '2024-05-06T00:00:00Z',
    });
  const input = (name: string) => screen.findByLabelText(name, { selector: 'input' });

  it('sets the ownership of the only one without asking which, and keeps the rest', async () => {
    const state = serve([userGame('g1', 'Hades', { platforms: [steam()] })]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set ownership…'));
    expect(await option('Owned')).toHaveAttribute('aria-checked', 'true');
    await user.click(await option('Borrowed'));
    await menuClosed();
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([{ ...steam(), ownership_status: 'borrowed' }]),
    );
  });

  it('asks which one of several, and goes back one step at a time with Esc', async () => {
    const other = copy('c2', 'playstation-5', 'psn', { hours_played: 3 });
    const state = serve([userGame('g1', 'Hades', { platforms: [steam(), other] })]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set ownership…'));
    await option(/PlayStation 5/);
    expect(optionNames()).toEqual(['PC (Windows) (Steam)', 'PlayStation 5 (PlayStation Store)']);
    await user.click(await option(/PlayStation 5/));
    await option('Rented');
    await user.keyboard('{Escape}');
    await option(/PlayStation 5/);
    expect(selected()).toBe('PlayStation 5 (PlayStation Store)');
    await user.keyboard('{Escape}');
    await option('Dashboard');
    expect(selected()).toBe('Set ownership…');

    await user.keyboard('{Enter}');
    await user.click(await option(/PlayStation 5/));
    await user.click(await option('Rented'));
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([steam(), { ...other, ownership_status: 'rented' }]),
    );
  });

  it('sets the hours, which Enter applies', async () => {
    const state = serve([userGame('g1', 'Hades', { platforms: [steam()] })]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set hours played…'));
    const hours = await input('Set hours played');
    expect(hours).toHaveFocus();
    expect(hours).toHaveValue(12.5);
    await user.clear(hours);
    await user.keyboard('{Enter}');
    expect(state.writes).toEqual([]);
    await user.type(hours, '20.25{Enter}');
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([{ ...steam(), hours_played: 20.25 }]),
    );
    await waitFor(() => expect(screen.getByRole('link', { name: 'Hades' })).toHaveFocus());
  });

  it('offers only the Copies whose hours are not synced', async () => {
    serve([
      userGame('g1', 'Hades', {
        platforms: [steam(), copy('c2', 'pc-windows', 'gog'), copy('c3', 'android', null)],
      }),
    ]);
    syncSteam();
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set hours played…'));
    await waitFor(() => expect(optionNames()).toEqual(['PC (Windows) (GOG)', 'Android']));
  });

  it('sets the acquired date, or clears it, and keeps the hours', async () => {
    const state = serve([userGame('g1', 'Hades', { platforms: [steam()] })]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set acquired date…'));
    const date = await input('Set acquired date');
    expect(date).toHaveFocus();
    expect(date).toHaveValue('2024-05-06');
    await user.clear(date);
    await user.type(date, '2026-01-31{Enter}');
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([{ ...steam(), acquired_date: '2026-01-31' }]),
    );

    await openOn('Hades');
    await user.click(await option('Set acquired date…'));
    await user.click(await screen.findByRole('button', { name: 'Clear' }));
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([{ ...steam(), acquired_date: null }]),
    );
  });

  it.each(['Set ownership…', 'Remove platform…'])(
    'waits for a Copy still being added before %s asks which one',
    async (action) => {
      serve([userGame('g1', 'Hades', { platforms: [copy('c1', 'pc-windows', 'steam')] })]);
      const held = heldResponse();
      server.use(
        http.post(
          `${API}/user-games/:id/platforms`,
          async () => {
            await held.released;
          },
          { once: true },
        ),
      );
      renderApp('/games');
      await openOn('Hades');
      await user.click(await option('Add platform…'));
      await user.click(await option('Android'));
      await openOn('Hades');
      await user.click(await option(action));
      expect(await screen.findByText('Loading...')).toBeInTheDocument();
      expect(optionNames()).toEqual([]);
      held.release();
      await option('Android');
      expect(optionNames()).toEqual(['PC (Windows) (Steam)', 'Android']);
    },
  );

  it('takes no hours for the only Copy once they turn out to be synced', async () => {
    serve([userGame('g1', 'Hades', { platforms: [steam()] })]);
    const held = heldResponse();
    server.use(
      http.get(`${API}/sync/config/steam`, async () => {
        await held.released;
        return HttpResponse.json({ storefront: 'steam', connected: true, frequency: 'daily' });
      }),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set hours played…'));
    const hours = await input('Set hours played');
    held.release();
    await waitFor(() => expect(hours).not.toBeInTheDocument());
  });

  it('keeps every one of several quick changes', async () => {
    const state = serve([userGame('g1', 'Hades', { platforms: [steam()] })]);
    const held = heldResponse();
    server.use(
      http.put(
        `${API}/user-games/:id/platforms/:copy`,
        async () => {
          await held.released;
        },
        { once: true },
      ),
    );
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set ownership…'));
    await user.click(await option('Borrowed'));
    await openOn('Hades');
    await user.click(await option('Set hours played…'));
    const hours = await input('Set hours played');
    await user.clear(hours);
    await user.type(hours, '40{Enter}');
    held.release();
    await waitFor(() =>
      expect(state.games[0].platforms).toEqual([
        { ...steam(), ownership_status: 'borrowed', hours_played: 40 },
      ]),
    );
  });

  it('shows an error when it fails, and what the Copy has', async () => {
    serve([userGame('g1', 'Hades', { platforms: [steam()] })]);
    server.use(
      http.put(`${API}/user-games/:id/platforms/:copy`, () =>
        HttpResponse.json({ message: 'the server is on fire' }, { status: 500 }),
      ),
    );
    renderApp('/games/g1');
    await screen.findByRole('heading', { name: 'Hades' });
    await pressShortcut();
    await user.click(await option('Set ownership…'));
    await user.click(await option('Rented'));
    await waitFor(() => expect(toast.error).toHaveBeenCalledWith('the server is on fire'));
    await pressShortcut();
    await user.click(await option('Set ownership…'));
    expect(await option('Owned')).toHaveAttribute('aria-checked', 'true');
    expect(await option('Rented')).toHaveAttribute('aria-checked', 'false');
  });
});

describe('removing a platform', () => {
  it('asks first, and keeps the Game in the Library without its last Copy', async () => {
    const state = serve([
      userGame('g1', 'Hades', { platforms: [copy('c1', 'pc-windows', 'steam')] }),
    ]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Remove platform…'));
    const dialog = await screen.findByRole('alertdialog');
    expect(dialog).toHaveTextContent('PC (Windows) (Steam)');
    expect(state.writes).toEqual([]);
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(state.games[0].platforms).toEqual([]));
    await waitFor(() => expect(screen.getByRole('link', { name: 'Hades' })).toHaveFocus());
    await openOn('Hades');
    await waitFor(async () => expect(await gameActions('Hades')).toEqual(actions));
  });

  it('asks which one of several', async () => {
    const state = serve([
      userGame('g1', 'Hades', {
        platforms: [copy('c1', 'pc-windows', 'steam'), copy('c2', 'android', null)],
      }),
    ]);
    renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Remove platform…'));
    await user.click(await option('Android'));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
    await waitFor(() => expect(state.games[0].platforms.map((c) => c.id)).toEqual(['c1']));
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
            { name: 'android', display_name: 'Android', igdb_platform_ids: [34] },
            { name: 'playstation-5', display_name: 'PlayStation 5', igdb_platform_ids: [167] },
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

  it('waits for a Copy change and what the server changed with it', async () => {
    const state = serve([
      userGame('g1', 'Hades', { platforms: [copy('c1', 'pc-windows', 'gog')] }),
    ]);
    const held = heldResponse();
    server.use(
      http.put(
        `${API}/user-games/:id/platforms/:copy`,
        async () => {
          await held.released;
        },
        { once: true },
      ),
    );
    const router = renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Set hours played…'));
    const hours = await screen.findByLabelText('Set hours played', { selector: 'input' });
    await user.clear(hours);
    await user.type(hours, '5{Enter}');
    await openOn('Hades');
    await user.click(await option('Edit'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1/edit'));
    await menuClosed();
    expect(screen.queryByRole('button', { name: 'Save Changes' })).not.toBeInTheDocument();

    held.release();
    await user.click((await screen.findAllByRole('button', { name: 'Save Changes' }))[0]);
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1'));
    expect(state.games[0].platforms[0].hours_played).toBe(5);
    expect(state.games[0].play_status).toBe('in_progress');
  });

  it('puts the cursor in the notes with Edit notes, and not with Edit', async () => {
    serve([userGame('g1', 'Hades', { personal_notes: '<p>Pet Cerberus</p>' })]);
    const router = renderApp('/games');
    await openOn('Hades');
    await user.click(await option('Edit notes'));
    await waitFor(() => expect(router.state.location.pathname).toBe('/games/g1/edit'));
    await waitFor(() => expect(document.querySelector('.ProseMirror')).toHaveFocus());
    await user.click((await screen.findAllByRole('button', { name: 'Cancel' }))[0]);
    await user.click(await screen.findByRole('button', { name: 'Back to Games' }));

    await openOn('Hades');
    await user.click(await option('Edit'));
    await screen.findAllByRole('button', { name: 'Save Changes' });
    await waitFor(() => expect(document.querySelector('.ProseMirror')).toBeInTheDocument());
    await menuClosed();
    expect(document.querySelector('.ProseMirror')).not.toHaveFocus();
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
