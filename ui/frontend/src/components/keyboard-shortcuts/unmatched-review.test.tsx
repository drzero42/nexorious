import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { API, renderApp, serve } from '@/test/collection-app';
import { heldResponse } from '@/test/held-response';
import { server } from '@/test/mocks/server';
import { configure, fireEvent, screen, waitFor, within } from '@/test/test-utils';

// The real app: the shortcuts, the focus and the list are in different places.
vi.mock('@tanstack/react-router', async () => vi.importActual('@tanstack/react-router'));
vi.mock('@/providers', () => {
  const Children = ({ children }: { children: ReactNode }) => <>{children}</>;
  return {
    useAuth: () => ({
      user: { username: 'abo', isAdmin: false },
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
  sessionStorage.clear();
  user = userEvent.setup();
});

afterEach(() => vi.restoreAllMocks());

type Status = 'unmatched' | 'matched' | 'skipped';

/** A Storefront's entry with the given Editions, whose first is its id. */
function entry(title: string, editionIds: string[], sync_status: Status = 'unmatched') {
  return {
    id: editionIds[0],
    storefront: 'steam',
    external_id: editionIds[0],
    title,
    resolved_igdb_id: null as number | null,
    is_skipped: sync_status === 'skipped',
    is_available: true,
    is_subscription: false,
    has_user_game: false,
    user_game_id: null,
    igdb_title: null,
    user_game_other_platform_count: 0,
    sync_status,
    failed_job_item_id: null,
    platforms: ['pc-windows'],
    store_url: `https://store.example/${editionIds[0]}`,
    editions: editionIds.map((id) => ({
      id,
      external_id: id,
      platforms: ['pc-windows'],
      store_url: null,
      is_available: true,
    })),
  };
}

const three = () => [entry('Abzu', ['a']), entry('Braid', ['b']), entry('Celeste', ['c'])];

/** Opens Steam's sync page, whose server makes the decisions sent to it. */
async function open(entries = three(), { on = true, at = '/sync/steam' } = {}) {
  const app = serve([]);
  app.settings.keyboard_shortcuts = on;
  const state = {
    entries,
    /** The decisions sent, as `skip a`. */
    sent: [] as string[],
    /** Answers a decision instead of making it. */
    answer: undefined as undefined | (() => Promise<Response | undefined>),
    /** Holds back the list. */
    list: undefined as undefined | Promise<void>,
  };
  const decide =
    (kind: 'skip' | 'match') =>
    async ({ params, request }: { params: Record<string, unknown>; request: Request }) => {
      const id = params.id as string;
      const alone = new URL(request.url).searchParams.has('only_this_edition');
      state.sent.push(`${kind} ${id}`);
      const answer = await state.answer?.();
      if (answer) return answer;
      const status: Status = kind === 'skip' ? 'skipped' : 'matched';
      state.entries = state.entries.flatMap((e) => {
        const ids = e.editions.map((edition) => edition.id);
        if (!ids.includes(id)) return [e];
        if (!alone) return [entry(e.title, ids, status)];
        return [
          entry(
            e.title,
            ids.filter((other) => other !== id),
          ),
          entry(e.title, [id], status),
        ];
      });
      return new HttpResponse(null, { status: 204 });
    };
  server.use(
    http.get(`${API}/sync/config/steam`, () =>
      HttpResponse.json({ id: 'c', storefront: 'steam', frequency: 'manual', connected: true }),
    ),
    http.get(`${API}/sync/steam/status`, () =>
      HttpResponse.json({ storefront: 'steam', is_syncing: false, active_job_id: null }),
    ),
    http.get(`${API}/sync/steam/connection`, () =>
      HttpResponse.json({ connected: true, credentials_error: false, account: 'abo' }),
    ),
    http.get(`${API}/jobs/recent`, () => HttpResponse.json({ jobs: [] })),
    http.get(`${API}/platforms/storefronts/:name`, () =>
      HttpResponse.json({ name: 'steam', display_name: 'Steam', icon_url: null }),
    ),
    http.get(`${API}/sync/steam/external-games`, async () => {
      await state.list;
      return HttpResponse.json(state.entries);
    }),
    http.post(`${API}/sync/ignored/:id`, decide('skip')),
    http.post(`${API}/sync/external-games/:id/match`, decide('match')),
    http.post(`${API}/games/search/igdb`, () =>
      HttpResponse.json({
        games: [{ igdb_id: 7, title: 'Found', igdb_game_type: 0, platforms: [] }],
        total: 1,
      }),
    ),
  );
  renderApp(at);
  await screen.findByRole('link', { name: entries[0].title });
  if (on) {
    // The shortcuts are off until the settings are here.
    await waitFor(() => {
      fireEvent.keyDown(document.body, { key: '?' });
      expect(screen.getByRole('dialog', { name: 'Keyboard shortcuts' })).toBeInTheDocument();
    });
    await user.keyboard('{Escape}');
    await noDialog();
  }
  return state;
}

const noDialog = () =>
  waitFor(() => {
    expect(screen.queryByRole('dialog')).not.toBeInTheDocument();
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });
const row = (title: string) => screen.getByRole('link', { name: title }).closest('tr')!;
const button = (title: string, name: 'Find Match' | 'Skip') =>
  within(row(title)).getByRole('button', { name });
const expectFocus = (title: string) =>
  waitFor(() => expect(button(title, 'Find Match')).toHaveFocus());
const gone = (title: string) =>
  waitFor(() => expect(screen.queryByRole('link', { name: title })).not.toBeInTheDocument());
/** Long enough for a key to have had its effect. */
const settle = () => new Promise((resolve) => setTimeout(resolve, 50));
const pickFound = async () => {
  await user.click(await screen.findByRole('option', { name: /Found/ }));
};
const refused = async () => HttpResponse.json({ message: 'no' }, { status: 500 });

describe('moving through the Unmatched games', () => {
  it('J and K go to the next and previous, and Esc drops the focus', async () => {
    await open([...three(), entry('Dredge', ['d'], 'matched')]);
    await user.keyboard('j');
    await expectFocus('Abzu');
    await user.keyboard('jjj');
    await expectFocus('Celeste');
    await user.keyboard('k');
    await expectFocus('Braid');
    await user.keyboard('{Escape}');
    expect(document.body).toHaveFocus();
  });

  it('the arrow keys do too, and scroll the page when no game has the focus', async () => {
    await open();
    vi.spyOn(Element.prototype, 'getBoundingClientRect').mockImplementation(function (
      this: Element,
    ) {
      const at = ['a', 'b', 'c'].indexOf((this as HTMLElement).dataset?.unmatchedIds ?? '');
      return at < 0 ? new DOMRect() : new DOMRect(0, at * 50, 500, 50);
    });
    expect(fireEvent.keyDown(document.body, { key: 'ArrowDown' })).toBe(true);
    expect(document.body).toHaveFocus();
    await user.keyboard('j{ArrowDown}');
    await expectFocus('Braid');
    await user.keyboard('{ArrowUp}');
    await expectFocus('Abzu');
  });
});

describe('deciding', () => {
  it('X skips the focused game, and the next gets the focus; after the last, the one before', async () => {
    const state = await open();
    await user.keyboard('jjx');
    await gone('Braid');
    await expectFocus('Celeste');
    await user.keyboard('x');
    await gone('Celeste');
    await expectFocus('Abzu');
    expect(state.sent).toEqual(['skip b', 'skip c']);
  });

  it.each(['m', '{Enter}'])(
    '%s opens Find match, and the next game gets the focus',
    async (key) => {
      const state = await open();
      await user.keyboard(`j${key}`);
      expect(await screen.findByRole('dialog', { name: /Abzu/ })).toBeInTheDocument();
      // The key is not typed into the search box, which has the focus.
      expect(screen.getByDisplayValue('Abzu')).toHaveFocus();
      await pickFound();
      await waitFor(() => expect(state.sent).toEqual(['match a']));
      await expectFocus('Braid');
    },
  );

  it('M and X do nothing when no Unmatched game has the focus', async () => {
    const state = await open([...three(), entry('Dredge', ['d', 'e'], 'matched')]);
    await user.keyboard('mx');
    await user.click(screen.getByRole('button', { name: /^Matched/ }));
    within(row('Dredge')).getByRole('button', { name: 'Skip' }).focus();
    await user.keyboard('mx');
    await settle();
    expect(state.sent).toEqual([]);
    await noDialog();
  });

  it('works with the mouse and the shortcuts turned off, when the keys do nothing', async () => {
    const state = await open(three(), { on: false });
    await user.click(button('Abzu', 'Skip'));
    await expectFocus('Braid');
    await user.keyboard('jxm');
    await settle();
    await expectFocus('Braid');
    await noDialog();
    expect(state.sent).toEqual(['skip a']);
    await user.keyboard('{Enter}');
    await screen.findByRole('dialog', { name: /Braid/ });
    await pickFound();
    await expectFocus('Celeste');
  });
});

describe('the page', () => {
  it('scrolls to the list once when opened at it, then only to the game that gets the focus', async () => {
    const scrolled: Element[] = [];
    vi.spyOn(Element.prototype, 'scrollIntoView').mockImplementation(function (this: Element) {
      scrolled.push(this);
    });
    await open(three(), { at: '/sync/steam#needs-review' });
    expect(scrolled.map((e) => e.id)).toEqual(['needs-review']);
    await user.keyboard('jj');
    scrolled.length = 0;
    await user.keyboard('x');
    await gone('Braid');
    await expectFocus('Celeste');
    await settle();
    expect(scrolled).toEqual([row('Celeste')]);
  });
});

describe('saving', () => {
  it('keeps the focus, and X held or pressed again skips no second game', async () => {
    const state = await open();
    const { released, release } = heldResponse();
    state.answer = async () => void (await released);
    await user.keyboard('j');
    fireEvent.keyDown(document.activeElement!, { key: 'x' });
    fireEvent.keyDown(document.activeElement!, { key: 'x', repeat: true });
    await waitFor(() => expect(button('Abzu', 'Skip')).toHaveAttribute('aria-disabled', 'true'));
    await user.keyboard('x');
    await user.keyboard('jx');
    await expectFocus('Braid');
    await user.keyboard('k');
    await expectFocus('Abzu');
    release();
    await expectFocus('Braid');
    fireEvent.keyDown(document.activeElement!, { key: 'x', repeat: true });
    await settle();
    expect(state.sent).toEqual(['skip a']);
  });

  it('lasts until the list shows the decision', async () => {
    const state = await open();
    const { released, release } = heldResponse();
    await user.keyboard('j');
    state.list = released;
    await user.keyboard('x');
    await waitFor(() => expect(state.sent).toEqual(['skip a']));
    await settle();
    await user.keyboard('xm');
    await settle();
    await noDialog();
    expect(state.sent).toEqual(['skip a']);
    release();
    await expectFocus('Braid');
  });

  it('that fails, or a dialog that is cancelled, leaves the focus on the game', async () => {
    const state = await open([entry('Abzu', ['a']), entry('Braid', ['b', 'e']), three()[2]]);
    state.answer = refused;
    await user.keyboard('jx');
    await waitFor(() => expect(state.sent).toEqual(['skip a']));
    await waitFor(() => expect(button('Abzu', 'Skip')).toHaveAttribute('aria-disabled', 'false'));
    await expectFocus('Abzu');

    await user.keyboard('m');
    await screen.findByRole('dialog');
    await pickFound();
    await waitFor(() => expect(state.sent).toEqual(['skip a', 'match a']));
    await settle();
    await expectFocus('Abzu');

    await user.keyboard('jm');
    await screen.findByRole('dialog');
    await user.keyboard('{Escape}');
    await noDialog();
    await expectFocus('Braid');

    await user.click(button('Braid', 'Skip'));
    await screen.findByRole('alertdialog');
    await user.keyboard('{Escape}');
    await noDialog();
    await expectFocus('Braid');
  });
});

describe('one Edition decided alone', () => {
  it('leaves the focus on the game, though the rest has another id', async () => {
    const state = await open([entry('Abzu', ['a']), entry('Braid', ['b', 'e', 'f']), three()[2]]);
    await user.keyboard('jjx');
    const dialog = await screen.findByRole('alertdialog');
    // A running sync adds a game before it, which the same refetch shows.
    state.entries = [state.entries[0], entry('Bastion', ['n']), ...state.entries.slice(1)];
    await user.click(within(dialog).getAllByRole('radio')[1]);
    await user.click(within(dialog).getByRole('button', { name: 'Skip' }));
    await waitFor(() => expect(state.sent).toEqual(['skip b']));
    await waitFor(() => expect(row('Braid')).toHaveAttribute('data-unmatched-ids', 'e f'));
    await expectFocus('Braid');

    await user.keyboard('m');
    await user.click(within(await screen.findByRole('dialog')).getAllByRole('radio')[1]);
    await pickFound();
    await waitFor(() => expect(state.sent).toEqual(['skip b', 'match e']));
    await waitFor(() => expect(row('Braid')).toHaveAttribute('data-unmatched-ids', 'f'));
    await expectFocus('Braid');
  });
});

it('the overlay lists the keys', async () => {
  await open();
  await user.keyboard('?');
  const dialog = await screen.findByRole('dialog', { name: 'Keyboard shortcuts' });
  const keys = (label: string) =>
    [...within(dialog).getByText(label).parentElement!.querySelectorAll('kbd')].map(
      (k) => k.textContent,
    );
  expect(keys('Next Unmatched game')).toEqual(['J', '↓']);
  expect(keys('Previous Unmatched game')).toEqual(['K', '↑']);
  expect(keys('Find Match')).toEqual(['M', 'Enter']);
  expect(keys('Skip')).toEqual(['X']);
});
