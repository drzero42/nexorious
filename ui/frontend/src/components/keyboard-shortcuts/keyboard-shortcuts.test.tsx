import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { API, renderApp, serve, userGame } from '@/test/collection-app';
import { heldResponse } from '@/test/held-response';
import { server } from '@/test/mocks/server';
import { configure, fireEvent, screen, waitFor, within } from '@/test/test-utils';

// The real app: what a key does depends on the page and on what has the focus.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));
const { auth } = vi.hoisted(() => ({ auth: { isAdmin: false } }));
vi.mock('@/providers', () => {
  const Children = ({ children }: { children: ReactNode }) => <>{children}</>;
  return {
    useAuth: () => ({
      user: { username: 'abo', isAdmin: auth.isAdmin },
      isAuthenticated: true,
      isLoading: false,
    }),
    QueryProvider: Children,
    AuthProvider: Children,
  };
});

configure({ asyncUtilTimeout: 3000 });

let user: ReturnType<typeof userEvent.setup>;

beforeEach(() => {
  auth.isAdmin = false;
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

afterEach(() => vi.restoreAllMocks());

const titles = ['Abzu', 'Braid', 'Celeste', 'Dredge', 'Eastward', 'Firewatch', 'Gris'];

/** A Library of g1 Abzu, g2 Braid and so on. */
const library = (count = 3) => titles.slice(0, count).map((t, i) => userGame(`g${i + 1}`, t));

/** Opens the app with the shortcuts on, or off, and waits until that is known. */
async function open(at: string, games = library(), { on = true } = {}) {
  const state = serve(games);
  state.settings.keyboard_shortcuts = on;
  const router = renderApp(at);
  await waitFor(() => expect(router.state.status).toBe('idle'));
  // The shortcuts are off until the settings are here.
  if (on) {
    await waitFor(() => {
      fireEvent.keyDown(document.body, { key: '?' });
      expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument();
    });
    await user.keyboard('{Escape}');
    await noDialog();
  }
  return { state, router, path: () => router.state.location.pathname };
}

const noDialog = () => waitFor(() => expect(screen.queryByRole('dialog')).not.toBeInTheDocument());
const game = (title: string) => screen.findByRole('link', { name: title });
const focusOn = async (title: string) => (await game(title)).focus();
const expectFocus = (title: string) =>
  waitFor(() => expect(screen.getByRole('link', { name: title })).toHaveFocus());
/** Long enough for a key to have had its effect. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 50));

/**
 * Lays the games out in rows of columns, each 100 by 150, which jsdom does not
 * do. The rows of a section start at its first game.
 */
function layOut(columns: number, sections: string[][]) {
  vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (this: Element) {
    const { userGameId, poolId } = (this as HTMLElement).dataset ?? {};
    const id = userGameId ?? poolId;
    let row = 0;
    for (const section of sections) {
      const at = id ? section.indexOf(id) : -1;
      if (at >= 0) {
        return new DOMRect((at % columns) * 110, (row + Math.floor(at / columns)) * 160, 100, 150);
      }
      row += Math.ceil(section.length / columns);
    }
    return new DOMRect(0, 0, 0, 0);
  });
}

describe('going to a page', () => {
  it.each([
    ['d', '/dashboard'],
    ['l', '/games'],
    ['w', '/wishlist'],
    ['a', '/games/add'],
    ['s', '/sync'],
    ['t', '/tags'],
    ['p', '/pools'],
    ['h', '/library-health'],
    ['i', '/import-export'],
  ])('G then %s opens %s', async (key, page) => {
    const { path } = await open('/profile');
    await user.keyboard(`g${key}`);
    await waitFor(() => expect(path()).toBe(page));
  });

  it('G then P opens Planning, not the Pools step, with a game open', async () => {
    const { path } = await open('/games/g1');
    await screen.findByRole('heading', { name: 'Abzu' });
    await user.keyboard('gp');
    await waitFor(() => expect(path()).toBe('/pools'));
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('G then a key of no page does nothing, and the key after it works as usual', async () => {
    const { state } = await open('/games/g1');
    await screen.findByRole('heading', { name: 'Abzu' });
    await user.keyboard('ge?');
    await settle();
    expect(state.writes).toEqual([]);
    expect(await screen.findByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument();
  });
});

describe('where the shortcuts do not act', () => {
  it('while typing in a text field', async () => {
    const { path } = await open('/games');
    await focusOn('Abzu');
    const search = screen.getByRole('searchbox');
    await user.click(search);
    await user.keyboard('gdj?/');
    expect(search).toHaveValue('gdj?/');
    expect(search).toHaveFocus();
    expect(path()).toBe('/games');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('while typing in the notes editor', async () => {
    const { path } = await open('/games/g1/edit');
    const editor = await waitFor(() => {
      const el = document.querySelector<HTMLElement>('.ProseMirror');
      expect(el).not.toBeNull();
      return el!;
    });
    editor.focus();
    for (const key of ['g', 'd', '?', '/']) fireEvent.keyDown(editor, { key });
    await settle();
    expect(path()).toBe('/games/g1/edit');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('while a dialog is open', async () => {
    const { path } = await open('/games/g1');
    await screen.findByRole('heading', { name: 'Abzu' });
    await user.click(screen.getByRole('button', { name: 'Remove' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.keyboard('gds?');
    await settle();
    expect(path()).toBe('/games/g1');
    expect(dialog).toBeInTheDocument();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('on a focused dropdown or in an open menu', async () => {
    const { path } = await open('/profile');
    const dropdown = await screen.findByRole('combobox', { name: 'Theme' });
    dropdown.focus();
    await user.keyboard('gd?');
    await user.click(screen.getByRole('button', { name: 'abo' }));
    await screen.findByRole('menu');
    await user.keyboard('gd?');
    await settle();
    expect(path()).toBe('/profile');
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });

  it('on the star rating, for the keys it uses itself', async () => {
    await open('/games/g1/edit');
    const rating = await screen.findByRole('radiogroup', { name: /^Rate from 1 to 5/ });
    rating.focus();
    const chosen = (stars: string) =>
      expect(within(rating).getByRole('button', { name: stars })).toHaveAttribute(
        'aria-pressed',
        'true',
      );
    await user.keyboard('{ArrowRight}{ArrowRight}{Enter}');
    chosen('3 stars');
    await user.keyboard('5');
    chosen('5 stars');
    expect(rating).toHaveFocus();
  });

  it('with Ctrl, Alt or ⌘', async () => {
    const { path } = await open('/games');
    await focusOn('Abzu');
    await user.keyboard('{Control>}j{/Control}{Alt>}j{/Alt}{Meta>}j{/Meta}');
    await user.keyboard('{Control>}g{/Control}d');
    await settle();
    await expectFocus('Abzu');
    expect(path()).toBe('/games');
  });

  it('when they are turned off, Enter and Ctrl K aside', async () => {
    const { path, state } = await open('/games', library(), { on: false });
    await focusOn('Abzu');
    await settle();
    await user.keyboard('j{ArrowDown}{ArrowRight}{Escape}lspt/?');
    await user.keyboard('gd');
    await settle();
    await expectFocus('Abzu');
    expect(state.writes).toEqual([]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await user.keyboard('{Control>}k{/Control}');
    await screen.findByRole('option', { name: 'Dashboard' });
    expect(screen.getByRole('listbox').querySelector('kbd')).toBeNull();
    await user.keyboard('{Escape}');
    await noDialog();
    await expectFocus('Abzu');
    await user.keyboard('{Enter}');
    await waitFor(() => expect(path()).toBe('/games/g1'));
  });
});

describe('the current game', () => {
  it.each([
    ['s', 'Set play status'],
    ['p', 'Pools'],
    ['t', 'Tags'],
  ])('%s opens its step of the Command menu', async (key, step) => {
    await open('/games');
    await focusOn('Braid');
    await user.keyboard(key);
    const dialog = await screen.findByRole('dialog', { name: step });
    expect(dialog).toHaveAccessibleDescription('Braid');
    expect(within(dialog).getByRole('combobox')).toHaveValue('');
  });

  it('Esc closes a step opened with its key, and goes back to the menu from any other', async () => {
    await open('/games');
    await focusOn('Braid');
    await user.keyboard('t');
    await screen.findByRole('dialog', { name: 'Tags' });
    await user.keyboard('{Escape}');
    await noDialog();
    await expectFocus('Braid');

    await user.keyboard('t');
    await user.click(await screen.findByRole('button', { name: 'Back to the menu' }));
    await user.click(await screen.findByRole('option', { name: /^Pools…/ }));
    await screen.findByRole('dialog', { name: 'Pools' });
    await user.keyboard('{Escape}');
    expect(await screen.findByRole('option', { name: /^Dashboard/ })).toBeInTheDocument();
  });

  it('L loves it, and unloves it when pressed again at once', async () => {
    const { state } = await open('/games');
    const held = heldResponse();
    const sent: unknown[] = [];
    server.use(
      http.put(`${API}/user-games/:id`, async ({ request }) => {
        const body = (await request.json()) as { is_loved: boolean };
        sent.push(body.is_loved);
        await held.released;
        Object.assign(state.games[0], body);
        return HttpResponse.json(state.games[0]);
      }),
    );
    await focusOn('Abzu');
    await user.keyboard('ll');
    held.release();
    await waitFor(() => expect(sent).toEqual([true, false]));
    await user.keyboard('l');
    await waitFor(() => expect(state.games[0].is_loved).toBe(true));
  });

  it("E edits it, and the game's page then leads back to the list", async () => {
    const { path } = await open('/games?view=list');
    await focusOn('Braid');
    await user.keyboard('e');
    await waitFor(() => expect(path()).toBe('/games/g2/edit'));
    await user.click((await screen.findAllByRole('button', { name: 'Cancel' }))[0]);
    await user.click(await screen.findByRole('button', { name: 'Back to Games' }));
    await expectFocus('Braid');
  });

  it('is none without a focused game: its keys do nothing', async () => {
    const { path, state } = await open('/games');
    await game('Abzu');
    await user.keyboard('sptle');
    await settle();
    expect(path()).toBe('/games');
    expect(state.writes).toEqual([]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});

describe('moving through a list', () => {
  it('J and K focus the first game, then the next and previous, and stop at the ends', async () => {
    await open('/games');
    await game('Abzu');
    await user.keyboard('k');
    await expectFocus('Abzu');
    await user.keyboard('jj');
    await expectFocus('Celeste');
    await user.keyboard('j');
    await expectFocus('Celeste');
    await user.keyboard('kkk');
    await expectFocus('Abzu');
    await user.keyboard('{Escape}');
    expect(document.body).toHaveFocus();
  });

  it('J and K work in the table and on the Wishlist, and nowhere else', async () => {
    const { router } = await open(
      '/games?view=list',
      library(4).map((g, i) => ({ ...g, is_wishlisted: i > 1 })),
    );
    await game('Abzu');
    await user.keyboard('jj');
    await expectFocus('Braid');
    await router.navigate({ to: '/wishlist' });
    await game('Celeste');
    await user.keyboard('jj');
    await expectFocus('Dredge');
  });

  it('the arrow keys move by row and column in a grid, and stop at its edges', async () => {
    layOut(3, [['g1', 'g2', 'g3', 'g4', 'g5', 'g6', 'g7']]);
    await open('/games', library(7));
    await focusOn('Abzu');
    await user.keyboard('{ArrowRight}');
    await expectFocus('Braid');
    await user.keyboard('{ArrowDown}');
    await expectFocus('Eastward');
    // The last row is shorter: its nearest game.
    await user.keyboard('{ArrowDown}');
    await expectFocus('Gris');
    await user.keyboard('{ArrowDown}{ArrowRight}{ArrowLeft}');
    await expectFocus('Gris');
    await user.keyboard('{ArrowUp}{ArrowRight}{ArrowRight}{ArrowRight}');
    await expectFocus('Firewatch');
  });

  it('the arrow keys scroll the page when no game has the focus', async () => {
    await open('/games');
    await game('Abzu');
    expect(fireEvent.keyDown(document.body, { key: 'ArrowDown' })).toBe(true);
    expect(document.body).toHaveFocus();
  });

  it("runs through a Pool's queue, candidates and suggestions", async () => {
    layOut(2, [['g3'], ['g1', 'g2'], ['g4', 'g5']]);
    const state = serve(library(5));
    state.settings.keyboard_shortcuts = true;
    state.members.p1 = ['g1', 'g2', 'g3'];
    state.queued = ['g3'];
    renderApp('/pools/p1');
    await game('Dredge');
    await waitFor(async () => {
      await user.keyboard('j');
      expect(screen.getByRole('link', { name: 'Celeste' })).toHaveFocus();
    });
    await user.keyboard('j');
    await expectFocus('Abzu');
    await user.keyboard('jj');
    await expectFocus('Dredge');
    await user.keyboard('{ArrowUp}{ArrowUp}');
    await expectFocus('Celeste');
  });

  it("leaves the keys to a Pool's game being dragged", async () => {
    const state = serve(library(3));
    state.settings.keyboard_shortcuts = true;
    state.members.p1 = ['g1', 'g2', 'g3'];
    renderApp('/pools/p1');
    await game('Abzu');
    await waitFor(async () => {
      await user.keyboard('j');
      expect(screen.getByRole('link', { name: 'Abzu' })).toHaveFocus();
    });
    const handle = screen.getByRole('button', { name: 'Move Abzu' });
    handle.focus();
    await user.keyboard(' ');
    await waitFor(() => expect(handle).toHaveAttribute('aria-pressed', 'true'));
    await settle();
    await user.keyboard('{ArrowRight}jl?');
    await settle();
    expect(handle).toHaveFocus();
    expect(state.writes).toEqual([]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});

describe('the pools on the Planning page', () => {
  const pool = (name: string) => screen.findByRole('button', { name: new RegExp(`^${name}`) });
  const expectPool = async (name: string) => {
    const button = await pool(name);
    await waitFor(() => expect(button).toHaveFocus());
  };

  it('are moved through, opened, and returned to with Back', async () => {
    layOut(1, [['p1', 'p2']]);
    const { path } = await open('/pools');
    await pool('Weekend');
    await user.keyboard('j');
    await expectPool('Up next');
    await user.keyboard('j');
    await expectPool('Weekend');
    await user.keyboard('{ArrowUp}');
    await expectPool('Up next');
    await user.keyboard('{ArrowDown}{Enter}');
    await waitFor(() => expect(path()).toBe('/pools/p2'));
    await user.click(await screen.findByRole('button', { name: /^Back/ }));
    await expectPool('Weekend');
    await user.keyboard('{Escape}');
    expect(document.body).toHaveFocus();
  });

  it('are reordered from the handle, which keeps the keys until the pool is dropped', async () => {
    layOut(1, [['p1', 'p2']]);
    await open('/pools');
    let order: unknown;
    server.use(
      http.post(`${API}/pools/reorder`, async ({ request }) => {
        order = await request.json();
        return new HttpResponse(null, { status: 204 });
      }),
    );
    await pool('Weekend');
    const handle = screen.getAllByRole('button', { name: 'Drag to reorder' })[0];
    handle.focus();
    await user.keyboard(' ');
    await waitFor(() => expect(handle).toHaveAttribute('aria-pressed', 'true'));
    await settle();
    await user.keyboard('j{ArrowDown}');
    await settle();
    expect(handle).toHaveFocus();
    expect(order).toBeUndefined();
    await user.keyboard(' ');
    await waitFor(() => expect(order).toEqual({ ids: ['p2', 'p1'] }));
  });

  it('are no current game: its keys do nothing', async () => {
    const { path, state } = await open('/pools');
    await pool('Weekend');
    await user.keyboard('jsptle');
    await settle();
    await expectPool('Up next');
    expect(path()).toBe('/pools');
    expect(state.writes).toEqual([]);
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
  });
});

describe('the focus', () => {
  const remove = async () => {
    await user.keyboard('{Control>}k{/Control}');
    await user.click(await screen.findByRole('option', { name: 'Remove' }));
    const dialog = await screen.findByRole('alertdialog');
    await user.click(within(dialog).getByRole('button', { name: 'Remove' }));
  };

  it('goes to the next game when an action takes the focused one out of the list', async () => {
    await open('/games');
    await focusOn('Braid');
    await remove();
    await expectFocus('Celeste');
    // The last one: to the one before it.
    await remove();
    await expectFocus('Abzu');
  });

  it('goes to the next game when a play status takes it off the list', async () => {
    const { state } = await open('/games');
    server.use(
      http.get(`${API}/user-games`, () => {
        const games = state.games.filter((g) => g.play_status === 'not_started');
        return HttpResponse.json({
          user_games: games,
          total: games.length,
          page: 1,
          per_page: 50,
          pages: 1,
        });
      }),
    );
    await focusOn('Abzu');
    await user.keyboard('s');
    await user.click(await screen.findByRole('option', { name: 'Completed' }));
    await expectFocus('Braid');
  });

  it('stays where the user moved it when a game leaves the list', async () => {
    const { state } = await open('/games');
    await focusOn('Abzu');
    const held = heldResponse();
    server.use(
      http.put(`${API}/user-games/:id`, async () => {
        await held.released;
        const [gone] = state.games.splice(0, 1);
        return HttpResponse.json(gone);
      }),
    );
    await user.keyboard('l/');
    held.release();
    await waitFor(() =>
      expect(screen.queryByRole('link', { name: 'Abzu' })).not.toBeInTheDocument(),
    );
    expect(screen.getByRole('searchbox')).toHaveFocus();
  });

  it.each([
    ['/games?view=list', 'Back to Games'],
    ['/pools/p1', 'Back to Pool'],
  ])('returns to the game of the page left with Back, in %s', async (at, back) => {
    const { path } = await open(at);
    await focusOn('Braid');
    await user.keyboard('{Enter}');
    await waitFor(() => expect(path()).toBe('/games/g2'));
    await user.click(await screen.findByRole('button', { name: back }));
    await expectFocus('Braid');
  });
});

describe('the search box', () => {
  it.each([
    ['/games', 'searchbox'],
    ['/tags', 'searchbox'],
    ['/games/add', 'combobox'],
    ['/admin/users', 'searchbox'],
  ])('/ focuses it on %s', async (at, role) => {
    auth.isAdmin = true;
    server.use(http.get(`${API}/auth/admin/users`, () => HttpResponse.json([])));
    await open(at);
    const search = await screen.findByRole(role);
    search.blur();
    // Shift, as some keyboard layouts need for it.
    await user.keyboard('{Shift>}/{/Shift}');
    expect(search).toHaveFocus();
    expect(search).toHaveValue('');
  });
});

describe('the overlay', () => {
  it('lists every shortcut and gives the focus back', async () => {
    await open('/games');
    await focusOn('Abzu');
    await user.keyboard('{Shift>}?{/Shift}');
    const dialog = await screen.findByRole('dialog', { name: 'Keyboard shortcuts' });
    for (const what of [
      'Dashboard',
      'Import / Export',
      'Next game or pool',
      'Pick up or drop, on a drag handle',
      'Love or unlove',
    ]) {
      expect(within(dialog).getByText(what)).toBeInTheDocument();
    }
    await user.keyboard('{Escape}');
    await noDialog();
    await expectFocus('Abzu');
  });

  it('opens from the Command menu, whose items show their shortcuts', async () => {
    await open('/games/g1');
    await screen.findByRole('heading', { name: 'Abzu' });
    await user.keyboard('{Control>}k{/Control}');
    const keys = async (name: string) =>
      [...(await screen.findByRole('option', { name })).querySelectorAll('kbd')].map(
        (k) => k.textContent,
      );
    expect(await keys('Set play status…')).toEqual(['S']);
    expect(await keys('Pools…')).toEqual(['P']);
    expect(await keys('Tags…')).toEqual(['T']);
    expect(await keys('Love')).toEqual(['L']);
    expect(await keys('Edit')).toEqual(['E']);
    expect(await keys('Remove')).toEqual([]);
    expect(await keys('Library Health')).toEqual(['G', 'H']);
    expect(await keys('Add Game')).toEqual(['G', 'A']);
    expect(await keys('Keyboard shortcuts')).toEqual(['?']);
    await user.click(await screen.findByRole('option', { name: 'Keyboard shortcuts' }));
    expect(await screen.findByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument();
  });
});

describe('saving on the Edit page', () => {
  it('works from the notes, without adding a line, with the shortcuts turned off too', async () => {
    const { path, state } = await open(
      '/games/g1/edit',
      [userGame('g1', 'Abzu', { personal_notes: '<p>Lovely fish</p>' })],
      { on: false },
    );
    await screen.findByText('Lovely fish');
    const editor = document.querySelector<HTMLElement>('.ProseMirror')!;
    editor.focus();
    fireEvent.keyDown(editor, { key: 'Enter', code: 'Enter', keyCode: 13, ctrlKey: true });
    await waitFor(() => expect(path()).toBe('/games/g1'));
    expect(state.writes).toEqual(['PUT /api/user-games/g1', 'PUT /api/user-games/g1/tags']);
    expect(state.games[0].personal_notes).toBe('<p>Lovely fish</p>');
  });

  it('waits for an open dropdown, and saves once', async () => {
    const { path, state } = await open('/games/g1/edit');
    const held = heldResponse();
    server.use(
      http.put(
        `${API}/user-games/:id`,
        async () => {
          await held.released;
        },
        { once: true },
      ),
    );
    const dropdown = (await screen.findAllByRole('combobox'))[0];
    dropdown.focus();
    await user.keyboard('{Enter}');
    await screen.findByRole('listbox');
    await user.keyboard('{Control>}{Enter}{/Control}');
    await settle();
    expect(state.writes).toEqual([]);
    await user.keyboard('{Escape}');
    await waitFor(() => expect(screen.queryByRole('listbox')).not.toBeInTheDocument());

    await user.keyboard('{Control>}{Enter}{/Control}');
    await waitFor(() => expect(state.writes).toHaveLength(1));
    await user.keyboard('{Control>}{Enter}{/Control}');
    held.release();
    await waitFor(() => expect(path()).toBe('/games/g1'));
    expect(state.writes).toEqual(['PUT /api/user-games/g1', 'PUT /api/user-games/g1/tags']);
  });
});

describe('submitting a dialog', () => {
  const created = (state: { writes: string[] }, write: string) =>
    waitFor(() => expect(state.writes).toEqual([write]));

  it('creates a pool with Enter in its name', async () => {
    const { state } = await open('/pools');
    await user.click(await screen.findByRole('button', { name: 'Create Pool' }));
    // Nothing to create yet.
    await user.type(await screen.findByLabelText('Name *'), '{Enter}');
    expect(state.writes).toEqual([]);
    await user.keyboard('Holidays{Enter}');
    await created(state, 'POST /api/pools');
    await noDialog();
    expect(state.pools.at(-1)?.name).toBe('Holidays');
  });

  it('creates a pool with Ctrl Enter from any control in it', async () => {
    const { state } = await open('/pools');
    await user.click(await screen.findByRole('button', { name: 'Create Pool' }));
    await user.type(await screen.findByLabelText('Name *'), 'Holidays');
    screen.getByRole('button', { name: 'Cancel' }).focus();
    await user.keyboard('{Control>}{Enter}{/Control}');
    await created(state, 'POST /api/pools');
    expect(state.pools.at(-1)?.name).toBe('Holidays');
  });

  it('creates a tag with Enter in its name', async () => {
    const { state } = await open('/tags');
    await user.click((await screen.findAllByRole('button', { name: 'Create Tag' }))[0]);
    await user.type(await screen.findByLabelText('Name *'), 'Cozy{Enter}');
    await created(state, 'POST /api/tags');
  });

  it("creates a pool with Enter from a game's page, once", async () => {
    const { state } = await open('/games/g1');
    await user.click(await screen.findByRole('button', { name: 'Add to pool' }));
    const dialog = await screen.findByRole('dialog');
    await user.type(within(dialog).getByRole('textbox'), 'Holidays{Enter}{Enter}');
    await waitFor(() => expect(state.members.p3).toEqual(['g1']));
    expect(state.writes).toEqual(['POST /api/pools', 'POST /api/pools/p3/games']);
  });
});

describe('the setting', () => {
  it('turns the shortcuts off and on, on the profile page', async () => {
    const { state } = await open('/profile');
    const toggle = await screen.findByRole('switch', { name: 'Keyboard shortcuts' });
    expect(toggle).toBeChecked();
    await user.click(toggle);
    await waitFor(() => expect(toggle).not.toBeChecked());
    expect(state.settings.keyboard_shortcuts).toBe(false);
    await user.keyboard('?');
    await settle();
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    await user.click(toggle);
    await waitFor(() => expect(toggle).toBeChecked());
    await user.keyboard('?');
    expect(await screen.findByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument();
  });
});
