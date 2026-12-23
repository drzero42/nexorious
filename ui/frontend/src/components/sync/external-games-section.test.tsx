import { describe, it, expect, vi } from 'vitest';
import { delay, http, HttpResponse } from 'msw';
import { toast } from 'sonner';
import userEvent from '@testing-library/user-event';
import { server } from '@/test/mocks/server';
import { render, screen, waitFor, within } from '@/test/test-utils';
import { ExternalGamesSection } from './external-games-section';
import { SyncStorefront } from '@/types';
import type { ExternalGame } from '@/types';

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    useRouterState: vi.fn((opts?: { select?: (s: unknown) => unknown }) => {
      const state = { location: { hash: '' } };
      return opts?.select ? opts.select(state) : state;
    }),
  };
});

const API_URL = '/api';

function game(overrides: Partial<ExternalGame>): ExternalGame {
  const id = overrides.id ?? 'eg-1';
  return {
    editions: [
      {
        id,
        external_id: overrides.external_id ?? '1',
        platforms: overrides.platforms ?? ['pc-windows'],
        store_url: null,
        is_available: true,
      },
    ],
    id: 'eg-1',
    storefront: 'steam',
    external_id: '1',
    title: 'Game',
    resolved_igdb_id: null,
    is_skipped: false,
    is_available: true,
    is_subscription: false,
    has_user_game: false,
    user_game_id: null,
    igdb_title: null,
    user_game_other_platform_count: 0,
    sync_status: 'unmatched',
    failed_job_item_id: null,
    platforms: ['pc-windows'],
    store_url: null,
    ...overrides,
  };
}

describe('ExternalGamesSection', () => {
  it('lists the Unmatched games in one list at the review anchor, where they can be skipped', async () => {
    let skipped: string | undefined;
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          game({ id: 'eg-unmatched', title: 'Lost Game' }),
          game({
            id: 'eg-matched',
            title: 'Found Game',
            sync_status: 'matched',
            resolved_igdb_id: 7,
            igdb_title: 'Found Game',
          }),
        ]),
      ),
      http.post(`${API_URL}/sync/ignored/:id`, ({ params }) => {
        skipped = params.id as string;
        return new HttpResponse(null, { status: 204 });
      }),
    );

    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    const heading = await screen.findByText('Unmatched (1)');
    const card = heading.closest('#needs-review') as HTMLElement;
    expect(card).not.toBeNull();
    expect(within(card).getByText(/because the sync could not choose a match/)).toBeInTheDocument();
    expect(within(card).getByText(/The next sync tries to match them/)).toBeInTheDocument();
    expect(within(card).getByRole('button', { name: 'Skip the rest' })).toBeInTheDocument();
    expect(within(card).getByText('Lost Game')).toBeInTheDocument();
    expect(within(card).queryByText('Found Game')).not.toBeInTheDocument();
    expect(within(card).getByRole('button', { name: 'Find Match' })).toBeInTheDocument();

    await userEvent.click(within(card).getByRole('button', { name: 'Skip' }));
    await waitFor(() => expect(skipped).toBe('eg-unmatched'));
  });

  // An entry of two editions of one storefront package.
  const twoEditions = (overrides: Partial<ExternalGame>) =>
    game({
      id: 'eg-rep',
      title: 'Spider-Man',
      external_id: '100',
      platforms: ['pc-linux', 'pc-windows'],
      ...overrides,
      editions: [
        {
          id: 'eg-rep',
          external_id: '100',
          platforms: ['pc-windows'],
          store_url: null,
          is_available: true,
        },
        {
          id: 'eg-ed',
          external_id: '200',
          platforms: ['pc-linux'],
          store_url: null,
          is_available: true,
        },
      ],
    });

  function recordDecisions() {
    const requests: string[] = [];
    const record = ({ request }: { request: Request }) => {
      const url = new URL(request.url);
      requests.push(`${request.method} ${url.pathname}${url.search}`);
      return new HttpResponse(null, { status: 204 });
    };
    server.use(
      http.post(`${API_URL}/sync/ignored/:id`, record),
      http.delete(`${API_URL}/sync/ignored/:id`, record),
    );
    return requests;
  }

  it('skips an entry of one edition at once, with no choice', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([game({ id: 'eg-1', title: 'Solo' })]),
      ),
    );
    const requests = recordDecisions();
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByRole('button', { name: 'Skip' }));
    await waitFor(() => expect(requests).toEqual(['POST /api/sync/ignored/eg-1']));
    expect(screen.queryByText('All editions')).not.toBeInTheDocument();
  });

  it('asks which editions to skip, and sends one edition with the option', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([twoEditions({ sync_status: 'unmatched' })]),
      ),
    );
    const requests = recordDecisions();
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByRole('button', { name: 'Skip' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).getByLabelText('All editions')).toBeChecked();
    await userEvent.click(within(dialog).getByLabelText(/Only pc-linux · ID 200/));
    // An unmatched edition skipped alone may not stay apart: the dialog says so.
    expect(within(dialog).getByText(/they take this skip too/)).toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Skip' }));

    await waitFor(() =>
      expect(requests).toEqual(['POST /api/sync/ignored/eg-ed?only_this_edition=true']),
    );
  });

  it('unskips all editions by default', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          twoEditions({ sync_status: 'skipped', is_skipped: true, resolved_igdb_id: 7 }),
        ]),
      ),
    );
    const requests = recordDecisions();
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Skipped (1)'));
    await userEvent.click(await screen.findByRole('button', { name: 'Unskip' }));
    const dialog = await screen.findByRole('alertdialog');
    await userEvent.click(within(dialog).getByRole('button', { name: 'Unskip' }));

    await waitFor(() => expect(requests).toEqual(['DELETE /api/sync/ignored/eg-rep']));
  });

  it('unskips one chosen edition with the option', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          twoEditions({ sync_status: 'skipped', is_skipped: true, resolved_igdb_id: 7 }),
        ]),
      ),
    );
    const requests = recordDecisions();
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Skipped (1)'));
    await userEvent.click(await screen.findByRole('button', { name: 'Unskip' }));
    const dialog = await screen.findByRole('alertdialog');
    await userEvent.click(within(dialog).getByLabelText(/Only pc-linux · ID 200/));
    // A matched edition unskipped alone stays apart: no warning.
    expect(within(dialog).queryByText(/skips it again/)).not.toBeInTheDocument();
    await userEvent.click(within(dialog).getByRole('button', { name: 'Unskip' }));

    await waitFor(() =>
      expect(requests).toEqual(['DELETE /api/sync/ignored/eg-ed?only_this_edition=true']),
    );
  });

  it('warns that an unmatched edition unskipped alone is skipped again at the next sync', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([twoEditions({ sync_status: 'skipped', is_skipped: true })]),
      ),
    );
    recordDecisions();
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Skipped (1)'));
    await userEvent.click(await screen.findByRole('button', { name: 'Unskip' }));
    const dialog = await screen.findByRole('alertdialog');
    expect(within(dialog).queryByText(/skips it again/)).not.toBeInTheDocument();
    await userEvent.click(within(dialog).getByLabelText(/Only pc-linux · ID 200/));
    expect(within(dialog).getByText(/skips it again/)).toBeInTheDocument();
  });

  it('unskips an entry of one edition at once, with no choice', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          game({ id: 'eg-1', title: 'Solo', sync_status: 'skipped', is_skipped: true }),
        ]),
      ),
    );
    const requests = recordDecisions();
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Skipped (1)'));
    await userEvent.click(await screen.findByRole('button', { name: 'Unskip' }));
    await waitFor(() => expect(requests).toEqual(['DELETE /api/sync/ignored/eg-1']));
    expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
  });

  it('gives matched entries of more than one edition a Skip button, and only those', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          twoEditions({ sync_status: 'matched', resolved_igdb_id: 7, igdb_title: 'IGDB Package' }),
          game({
            id: 'eg-solo',
            title: 'Solo',
            sync_status: 'matched',
            resolved_igdb_id: 8,
            igdb_title: 'IGDB Solo',
          }),
        ]),
      ),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Matched (2)'));
    const rows = await screen.findAllByRole('row');
    const pkg = rows.find((r) => within(r).queryByText('IGDB Package'));
    const solo = rows.find((r) => within(r).queryByText('IGDB Solo'));
    expect(pkg && within(pkg).getByRole('button', { name: 'Skip' })).toBeTruthy();
    expect(solo && within(solo).queryByRole('button', { name: 'Skip' })).toBeNull();
  });

  it('tells same-title entries apart by platforms and storefront id', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          game({
            id: 'eg-a',
            title: 'Alone in the Dark',
            external_id: '11',
            platforms: ['pc-dos'],
          }),
          game({
            id: 'eg-b',
            title: 'Alone in the Dark',
            external_id: '22',
            platforms: ['pc-windows'],
            sync_status: 'unmatched',
          }),
          game({ id: 'eg-c', title: 'Unique', external_id: '33' }),
        ]),
      ),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    expect(await screen.findByText('pc-dos · ID 11')).toBeInTheDocument();
    expect(screen.getByText('pc-windows · ID 22')).toBeInTheDocument();
    expect(screen.queryByText(/ID 33/)).not.toBeInTheDocument();
  });

  it('matches one edition with the option, and asks keep or remove on the orphan 409', async () => {
    const matches: string[] = [];
    const searchedFor: string[] = [];
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          twoEditions({
            sync_status: 'matched',
            resolved_igdb_id: 7,
            igdb_title: 'Spider-Man',
            has_user_game: true,
            user_game_other_platform_count: 0,
          }),
        ]),
      ),
      http.post(`${API_URL}/games/search/igdb`, async ({ request }) => {
        const body = (await request.json()) as { external_game_id?: string };
        searchedFor.push(body.external_game_id ?? '');
        return HttpResponse.json({
          games: [{ igdb_id: 99, title: 'Spider-Man 2', platforms: [] }],
        });
      }),
      http.post(`${API_URL}/sync/external-games/:id/match`, async ({ request, params }) => {
        const url = new URL(request.url);
        const body = (await request.json()) as { orphan_action: string };
        matches.push(`${params.id as string}${url.search} ${body.orphan_action}`);
        if (body.orphan_action === '') {
          return HttpResponse.json(
            { message: 'orphan_action required: game would lose its only storefront link' },
            { status: 409 },
          );
        }
        return new HttpResponse(null, { status: 204 });
      }),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Matched (1)'));
    await userEvent.click(await screen.findByRole('button', { name: 'Change Match' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).getByLabelText('All editions')).toBeChecked();
    await userEvent.click(within(dialog).getByLabelText(/Only pc-linux · ID 200/));
    await userEvent.click(await within(dialog).findByText('Spider-Man 2'));
    // The search is scoped by the chosen edition's id.
    expect(searchedFor.at(-1)).toBe('eg-ed');

    // Sent without orphan_action: the entry's orphan fields are for the set.
    await waitFor(() => expect(matches).toEqual(['eg-ed?only_this_edition=true ']));
    const question = await screen.findByRole('alertdialog');
    // The question names the edition, the library game left without copies
    // and the game matched instead.
    expect(within(question).getByText('Keep Spider-Man in your library?')).toBeInTheDocument();
    expect(
      within(question).getByText(
        /^Spider-Man \(pc-linux · ID 200\) will be matched to Spider-Man 2 instead\. Spider-Man then has no copies left/,
      ),
    ).toBeInTheDocument();
    await userEvent.click(
      within(question).getByRole('button', { name: 'Keep it, without copies' }),
    );
    await waitFor(() =>
      expect(matches).toEqual([
        'eg-ed?only_this_edition=true ',
        'eg-ed?only_this_edition=true keep',
      ]),
    );
  });

  // The library game's only link is this set's, but the server decides: a
  // rematch onto the game already matched unlinks nothing, so it asks nothing.
  it.each([
    { name: 'onto the game already matched, asks nothing', orphan: false, want: [' '] },
    { name: 'the server asks, opens keep or remove', orphan: true, want: [' ', ' remove'] },
  ])('matches all editions $name', async ({ orphan, want }) => {
    const matches: string[] = [];
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          game({
            id: 'eg-1',
            title: 'Solo',
            sync_status: 'matched',
            resolved_igdb_id: 7,
            igdb_title: 'Solo IGDB',
            has_user_game: true,
            user_game_other_platform_count: 0,
          }),
        ]),
      ),
      http.post(`${API_URL}/games/search/igdb`, () =>
        HttpResponse.json({ games: [{ igdb_id: 7, title: 'Solo Again', platforms: [] }] }),
      ),
      http.post(`${API_URL}/sync/external-games/:id/match`, async ({ request }) => {
        const url = new URL(request.url);
        const body = (await request.json()) as { orphan_action: string };
        matches.push(`${url.search} ${body.orphan_action}`);
        if (orphan && body.orphan_action === '') {
          return HttpResponse.json(
            { message: 'orphan_action required: game would lose its only storefront link' },
            { status: 409 },
          );
        }
        return new HttpResponse(null, { status: 204 });
      }),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByText('Matched (1)'));
    await userEvent.click(await screen.findByRole('button', { name: 'Change Match' }));
    await userEvent.click(await within(await screen.findByRole('dialog')).findByText('Solo Again'));

    await waitFor(() => expect(matches).toEqual([' ']));
    if (orphan) {
      const question = await screen.findByRole('alertdialog');
      expect(within(question).getByText('Keep Solo IGDB in your library?')).toBeInTheDocument();
      expect(
        within(question).getByText(/^Solo will be matched to Solo Again instead\./),
      ).toBeInTheDocument();
      await userEvent.click(
        within(question).getByRole('button', { name: 'Remove it from library' }),
      );
    } else {
      expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument();
    }
    await waitFor(() => expect(matches).toEqual(want));
  });

  it('offers no edition choice when matching an entry of one edition', async () => {
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([game({ id: 'eg-1', title: 'Solo', sync_status: 'unmatched' })]),
      ),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    await userEvent.click(await screen.findByRole('button', { name: 'Find Match' }));
    const dialog = await screen.findByRole('dialog');
    expect(within(dialog).queryByText('All editions')).not.toBeInTheDocument();
  });

  // An Epic game with no Store link gets a Store search link (#2009).
  it('links an Unmatched title to the store search, or to its store page when it has one', async () => {
    server.use(
      http.get(`${API_URL}/platforms/storefronts/:name`, ({ params }) =>
        HttpResponse.json({
          name: params.name,
          display_name: 'Epic Games Store',
          icon_url: null,
        }),
      ),
      http.get(`${API_URL}/sync/epic-games-store/external-games`, () =>
        HttpResponse.json([
          game({
            id: 'eg-search',
            storefront: 'epic-games-store',
            title: 'Tom & Jerry',
            sync_status: 'unmatched',
            store_search_url: 'https://store.epicgames.com/en-US/browse?q=Tom%20%26%20Jerry',
          }),
          game({
            id: 'eg-page',
            storefront: 'epic-games-store',
            title: 'Art of Rally',
            sync_status: 'unmatched',
            store_url: 'https://store.epicgames.com/en-US/p/art-of-rally',
          }),
        ]),
      ),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.EPIC_GAMES_STORE} />);

    const search = await screen.findByRole('link', {
      name: 'Search Epic Games Store for Tom & Jerry',
    });
    expect(search).toHaveAttribute(
      'href',
      'https://store.epicgames.com/en-US/browse?q=Tom%20%26%20Jerry',
    );
    expect(search).toHaveAttribute('target', '_blank');
    expect(search).toHaveAttribute('rel', 'noopener noreferrer');
    expect(search.querySelector('svg.lucide-search')).toBeInTheDocument();

    const page = screen.getByRole('link', { name: 'Art of Rally' });
    expect(page).toHaveAttribute('href', 'https://store.epicgames.com/en-US/p/art-of-rally');
    expect(page.querySelector('svg.lucide-external-link')).toBeInTheDocument();
    expect(page.querySelector('svg.lucide-search')).not.toBeInTheDocument();
  });

  // Until the storefront's name loads, the search link's label names no store.
  it("labels a store search without the store's name while that name loads", async () => {
    server.use(
      http.get(`${API_URL}/platforms/storefronts/:name`, () => delay('infinite')),
      http.get(`${API_URL}/sync/epic-games-store/external-games`, () =>
        HttpResponse.json([
          game({
            id: 'eg-search',
            storefront: 'epic-games-store',
            title: 'Tom & Jerry',
            sync_status: 'unmatched',
            store_search_url: 'https://store.epicgames.com/en-US/browse?q=Tom%20%26%20Jerry',
          }),
        ]),
      ),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.EPIC_GAMES_STORE} />);

    expect(
      await screen.findByRole('link', { name: 'Search the store for Tom & Jerry' }),
    ).toBeInTheDocument();
  });

  // A failed retry used to stop the spinner and say nothing (#1677).
  it('shows the translated error when retrying one failed game fails', async () => {
    let retried: string | undefined;
    server.use(
      http.get(`${API_URL}/sync/steam/external-games`, () =>
        HttpResponse.json([
          game({
            id: 'eg-failed',
            title: 'Broken Game',
            sync_status: 'failed',
            failed_job_item_id: 'item-1',
          }),
        ]),
      ),
      http.post(`${API_URL}/job-items/:id/retry`, ({ params }) => {
        retried = params.id as string;
        return HttpResponse.json(
          { code: 'item_not_retryable', message: 'item is not retryable' },
          { status: 409 },
        );
      }),
    );
    render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

    const retry = await screen.findByRole('button', { name: 'Retry' });
    await userEvent.click(retry);

    await waitFor(() =>
      expect(toast.error).toHaveBeenCalledWith(
        'This item cannot be retried: it has not failed, or its job failed or was cancelled.',
      ),
    );
    expect(retried).toBe('item-1');
    expect(retry).toBeEnabled();
  });

  describe('Skip the rest', () => {
    function unmatched() {
      let requests = 0;
      let body: unknown;
      server.use(
        http.get(`${API_URL}/sync/steam/external-games`, () =>
          HttpResponse.json([
            game({ id: 'eg-a', title: 'Alpha', sync_status: 'unmatched' }),
            game({ id: 'eg-b', title: 'Beta', sync_status: 'unmatched' }),
            game({ id: 'eg-c', title: 'Gamma', sync_status: 'matched', resolved_igdb_id: 7 }),
          ]),
        ),
        http.post(`${API_URL}/sync/ignored`, async ({ request }) => {
          requests++;
          body = await request.json();
          return HttpResponse.json({ not_skipped: [{ id: 'eg-b', code: 'not_found' }] });
        }),
      );
      return { requests: () => requests, body: () => body };
    }

    it('names the count, skips nothing on cancel, and sends the ids shown', async () => {
      const sent = unmatched();
      render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

      await userEvent.click(await screen.findByRole('button', { name: 'Skip the rest' }));
      let dialog = await screen.findByRole('alertdialog');
      expect(within(dialog).getByText('Skip 2 games?')).toBeInTheDocument();
      await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
      await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
      expect(sent.requests()).toBe(0);

      await userEvent.click(screen.getByRole('button', { name: 'Skip the rest' }));
      dialog = await screen.findByRole('alertdialog');
      await userEvent.click(within(dialog).getByRole('button', { name: 'Skip 2 games' }));

      await waitFor(() => expect(sent.body()).toEqual({ ids: ['eg-a', 'eg-b'] }));
      expect(sent.requests()).toBe(1);
      await waitFor(() => expect(toast.error).toHaveBeenCalledWith('1 game could not be skipped.'));
    });
    // n Unmatched games, ids eg-0 … eg-(n-1).
    function manyUnmatched(n: number) {
      return Array.from({ length: n }, (_, i) =>
        game({ id: `eg-${i}`, title: `Game ${i}`, sync_status: 'unmatched' }),
      );
    }

    async function confirmSkipRest(count: number) {
      await userEvent.click(await screen.findByRole('button', { name: 'Skip the rest' }));
      const dialog = await screen.findByRole('alertdialog');
      await userEvent.click(within(dialog).getByRole('button', { name: `Skip ${count} games` }));
    }

    it('sends more than 200 games in requests of at most 200, and adds up the games not skipped', async () => {
      const bodies: string[][] = [];
      server.use(
        http.get(`${API_URL}/sync/steam/external-games`, () =>
          HttpResponse.json(manyUnmatched(201)),
        ),
        http.post(`${API_URL}/sync/ignored`, async ({ request }) => {
          const { ids } = (await request.json()) as { ids: string[] };
          bodies.push(ids);
          return HttpResponse.json({ not_skipped: [{ id: ids[0], code: 'game_changed' }] });
        }),
      );
      render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

      await confirmSkipRest(201);

      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith('2 games could not be skipped.'),
      );
      expect(bodies.map((ids) => ids.length)).toEqual([200, 1]);
      expect(bodies.flat()).toEqual(manyUnmatched(201).map((g) => g.id));
    });

    it('sends no more requests after one fails, and shows its error', async () => {
      let requests = 0;
      server.use(
        http.get(`${API_URL}/sync/steam/external-games`, () =>
          HttpResponse.json(manyUnmatched(401)),
        ),
        http.post(`${API_URL}/sync/ignored`, () => {
          requests++;
          if (requests === 1) return HttpResponse.json({ not_skipped: [] });
          return HttpResponse.json(
            { code: 'internal_error', message: 'internal server error' },
            { status: 500 },
          );
        }),
      );
      render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

      await confirmSkipRest(401);

      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith(
          'Something went wrong on the server. Try again later.',
        ),
      );
      expect(requests).toBe(2);
    });
  });

  describe('Unskip all', () => {
    // n skipped games, ids eg-0 … eg-(n-1).
    function manySkipped(n: number) {
      return Array.from({ length: n }, (_, i) =>
        game({ id: `eg-${i}`, title: `Game ${i}`, sync_status: 'skipped', is_skipped: true }),
      );
    }

    async function confirmUnskipAll(count: number) {
      await userEvent.click(await screen.findByRole('button', { name: 'Unskip all' }));
      const dialog = await screen.findByRole('alertdialog');
      await userEvent.click(within(dialog).getByRole('button', { name: `Unskip ${count} games` }));
    }

    it('names the count and the matched split, unskips nothing on cancel, and sends the ids shown', async () => {
      let requests = 0;
      let body: unknown;
      server.use(
        http.get(`${API_URL}/sync/steam/external-games`, () =>
          HttpResponse.json([
            game({ id: 'eg-a', title: 'Alpha', sync_status: 'skipped', resolved_igdb_id: 7 }),
            game({ id: 'eg-b', title: 'Beta', sync_status: 'skipped' }),
            game({ id: 'eg-c', title: 'Gamma', sync_status: 'skipped' }),
            game({ id: 'eg-d', title: 'Delta', sync_status: 'unmatched' }),
          ]),
        ),
        http.delete(`${API_URL}/sync/ignored`, async ({ request }) => {
          requests++;
          body = await request.json();
          return HttpResponse.json({ not_unskipped: [{ id: 'eg-b', code: 'not_found' }] });
        }),
      );
      render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

      await userEvent.click(await screen.findByRole('button', { name: 'Unskip all' }));
      let dialog = await screen.findByRole('alertdialog');
      expect(within(dialog).getByText('Unskip 3 games?')).toBeInTheDocument();
      expect(within(dialog).getByText(/1 game is added to your library now\./)).toBeInTheDocument();
      expect(within(dialog).getByText(/2 games have no match yet/)).toBeInTheDocument();
      await userEvent.click(within(dialog).getByRole('button', { name: 'Cancel' }));
      await waitFor(() => expect(screen.queryByRole('alertdialog')).not.toBeInTheDocument());
      expect(requests).toBe(0);

      await userEvent.click(screen.getByRole('button', { name: 'Unskip all' }));
      dialog = await screen.findByRole('alertdialog');
      await userEvent.click(within(dialog).getByRole('button', { name: 'Unskip 3 games' }));

      await waitFor(() => expect(body).toEqual({ ids: ['eg-a', 'eg-b', 'eg-c'] }));
      expect(requests).toBe(1);
      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith('1 game could not be unskipped.'),
      );
    });

    it('sends more than 200 games in requests of at most 200, and adds up the games not unskipped', async () => {
      const bodies: string[][] = [];
      server.use(
        http.get(`${API_URL}/sync/steam/external-games`, () => HttpResponse.json(manySkipped(201))),
        http.delete(`${API_URL}/sync/ignored`, async ({ request }) => {
          const { ids } = (await request.json()) as { ids: string[] };
          bodies.push(ids);
          return HttpResponse.json({ not_unskipped: [{ id: ids[0], code: 'game_changed' }] });
        }),
      );
      render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

      await confirmUnskipAll(201);

      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith('2 games could not be unskipped.'),
      );
      expect(bodies.map((ids) => ids.length)).toEqual([200, 1]);
      expect(bodies.flat()).toEqual(manySkipped(201).map((g) => g.id));
    });

    it('sends no more requests after one fails, and shows its error', async () => {
      let requests = 0;
      server.use(
        http.get(`${API_URL}/sync/steam/external-games`, () => HttpResponse.json(manySkipped(401))),
        http.delete(`${API_URL}/sync/ignored`, () => {
          requests++;
          if (requests === 1) return HttpResponse.json({ not_unskipped: [] });
          return HttpResponse.json(
            { code: 'internal_error', message: 'internal server error' },
            { status: 500 },
          );
        }),
      );
      render(<ExternalGamesSection storefront={SyncStorefront.STEAM} />);

      await confirmUnskipAll(401);

      await waitFor(() =>
        expect(toast.error).toHaveBeenCalledWith(
          'Something went wrong on the server. Try again later.',
        ),
      );
      expect(requests).toBe(2);
    });
  });
});
