import { describe, it, expect, vi } from 'vitest';
import { http, HttpResponse } from 'msw';
import userEvent from '@testing-library/user-event';
import { server } from '@/test/mocks/server';
import { render, screen, waitFor } from '@/test/test-utils';
import type { FlaggedItem } from '@/api/library-health';
import { StoreEntriesTable } from './store-entries-table';

const steamEntry: FlaggedItem = {
  user_game_id: 'ug-1',
  game_id: 1,
  title: 'Grid',
  matched_year: 2019,
  external_game_id: 'eg-1',
  storefront: 'steam',
  storefront_name: 'Steam',
  external_title: 'GRID',
  store_igdb_id: 2,
  store_igdb_title: 'Race Driver: Grid',
  store_igdb_year: 2008,
};

interface MatchCall {
  url: URL;
  body: { igdb_id: number; orphan_action: string };
}

// recordMatches answers each Match with the next of responses and records it.
function recordMatches(...responses: (() => Response)[]): MatchCall[] {
  const calls: MatchCall[] = [];
  server.use(
    http.post('/api/sync/external-games/:id/match', async ({ request }) => {
      calls.push({
        url: new URL(request.url),
        body: (await request.json()) as MatchCall['body'],
      });
      const next = responses[calls.length - 1] ?? (() => new HttpResponse(null, { status: 204 }));
      return next();
    }),
  );
  return calls;
}

function renderTable() {
  return render(
    <StoreEntriesTable
      checkID="store-disagrees-with-match"
      items={[steamEntry]}
      onView={vi.fn()}
    />,
  );
}

describe('StoreEntriesTable', () => {
  it('shows the storefront entry and the game its store names, each with its year', () => {
    renderTable();
    expect(screen.getByRole('button', { name: 'Grid' })).toBeInTheDocument();
    expect(screen.getByText('(2019)')).toBeInTheDocument();
    expect(screen.getByText(/Steam/)).toHaveTextContent(
      'Steam: GRID — the store says Race Driver: Grid (2008)',
    );
  });

  it('leaves out a year it does not know', () => {
    render(
      <StoreEntriesTable
        checkID="store-disagrees-with-match"
        items={[{ ...steamEntry, matched_year: undefined, store_igdb_year: undefined }]}
        onView={vi.fn()}
      />,
    );
    expect(screen.queryByText(/\(\d{4}\)/)).not.toBeInTheDocument();
  });

  it("rematches this entry alone to the store's game", async () => {
    const calls = recordMatches();
    renderTable();
    await userEvent.click(screen.getByRole('button', { name: /use the store's game/i }));
    await waitFor(() => expect(calls).toHaveLength(1));
    expect(calls[0].url.pathname).toBe('/api/sync/external-games/eg-1/match');
    expect(calls[0].url.searchParams.get('only_this_edition')).toBe('true');
    expect(calls[0].body).toEqual({ igdb_id: 2, orphan_action: '' });
  });

  it('asks keep or remove when the old game would lose its only storefront, and resends with the choice', async () => {
    const calls = recordMatches(() =>
      HttpResponse.json(
        { message: 'orphan_action required: the game would be left with no storefront' },
        { status: 409 },
      ),
    );
    renderTable();
    await userEvent.click(screen.getByRole('button', { name: /use the store's game/i }));
    const remove = await screen.findByRole('button', { name: /remove it from library/i });
    await userEvent.click(remove);
    await waitFor(() => expect(calls).toHaveLength(2));
    expect(calls[1].url.pathname).toBe('/api/sync/external-games/eg-1/match');
    expect(calls[1].url.searchParams.get('only_this_edition')).toBe('true');
    expect(calls[1].body).toEqual({ igdb_id: 2, orphan_action: 'remove' });
  });

  it('ignores the storefront entry, not the whole game', async () => {
    let body: unknown;
    server.use(
      http.post('/api/library/smells/:check/ignore', async ({ request }) => {
        body = await request.json();
        return HttpResponse.json({ ignored: 1 });
      }),
    );
    renderTable();
    await userEvent.click(screen.getByRole('button', { name: /ignore/i }));
    await waitFor(() => expect(body).toEqual({ external_game_ids: ['eg-1'] }));
  });
});
