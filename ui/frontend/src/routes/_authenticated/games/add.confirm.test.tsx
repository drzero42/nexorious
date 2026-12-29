import { describe, it, expect, vi, beforeEach } from 'vitest';
import type { ReactNode } from 'react';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { fireEvent, render, screen, waitFor } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import { Route } from './add.confirm';

const { search } = vi.hoisted(() => ({ search: {} as Record<string, string> }));

vi.mock('@tanstack/react-router', async (importOriginal) => ({
  ...(await importOriginal<typeof import('@tanstack/react-router')>()),
  useNavigate: () => vi.fn(),
  useSearch: () => search,
  Link: ({ children }: { children: ReactNode }) => <a href="#">{children}</a>,
}));

const API = '/api';

const STEAM = { name: 'steam', display_name: 'Steam' };
const PLATFORMS = [
  { name: 'android', display_name: 'Android', igdb_platform_ids: [34], storefronts: [] },
  {
    name: 'pc-windows',
    display_name: 'PC (Windows)',
    igdb_platform_ids: [6],
    default_storefront: 'steam',
    storefronts: [STEAM],
  },
  {
    name: 'xbox-series',
    display_name: 'Xbox Series X/S',
    igdb_platform_ids: [169],
    storefronts: [],
  },
];

/** Opens Add Game's confirm page for a game IGDB lists on some platforms. */
function open(igdb: { platforms: string[]; platform_ids: number[] }) {
  const created: unknown[] = [];
  server.use(
    http.get(`${API}/settings`, () => HttpResponse.json({})),
    http.get(`${API}/platforms`, () => HttpResponse.json({ platforms: PLATFORMS })),
    http.get(`${API}/games/igdb/1942`, () =>
      HttpResponse.json({ games: [{ igdb_id: 1942, title: 'Hades', ...igdb }] }),
    ),
    http.post(`${API}/games/igdb-import`, () => HttpResponse.json({ id: 1942, title: 'Hades' })),
    http.post(`${API}/user-games`, async ({ request }) => {
      created.push(await request.json());
      return HttpResponse.json({ id: 'ug-1' }, { status: 201 });
    }),
  );
  const Page = Route.options.component!;
  render(<Page />);
  return created;
}

// The name alone: a platform without a logo shows its first letter before it.
const checkboxes = () =>
  screen
    .getAllByRole('checkbox')
    .map((c) => c.closest('label')!.querySelector(':scope > span:last-child')!.textContent);

describe('Add Game', () => {
  beforeEach(() => {
    sessionStorage.clear();
    for (const key of Object.keys(search)) delete search[key];
    search.igdb_id = '1942';
  });

  it('shows the platforms IGDB lists, with the others folded away', async () => {
    const user = userEvent.setup();
    open({ platforms: ['Xbox Series X|S', 'PC (Microsoft Windows)'], platform_ids: [169, 6] });

    expect(await screen.findByText('Available on these platforms')).toBeInTheDocument();
    expect(checkboxes()).toEqual(['PC (Windows)', 'Xbox Series X/S']);
    await user.click(screen.getByRole('button', { name: /Other platforms \(1\)/ }));
    expect(checkboxes()).toEqual(['PC (Windows)', 'Xbox Series X/S', 'Android']);
  });

  it('shows the full list when IGDB lists none', async () => {
    open({ platforms: [], platform_ids: [] });

    expect(await screen.findByRole('checkbox', { name: 'Android' })).toBeInTheDocument();
    expect(checkboxes()).toEqual(['Android', 'PC (Windows)', 'Xbox Series X/S']);
    expect(screen.queryByText('Available on these platforms')).not.toBeInTheDocument();
    expect(screen.queryByText(/Other platforms/)).not.toBeInTheDocument();
  });

  it('adds the game with the details of each Copy', async () => {
    const user = userEvent.setup();
    const created = open({
      platforms: ['Xbox Series X|S', 'PC (Microsoft Windows)'],
      platform_ids: [169, 6],
    });

    await user.click(await screen.findByRole('checkbox', { name: 'PC (Windows)' }));
    await user.click(screen.getByRole('checkbox', { name: 'Xbox Series X/S' }));
    await user.click(screen.getByRole('button', { name: /Ownership & playtime/ }));
    fireEvent.change(screen.getAllByLabelText('Hours')[1], { target: { value: '12' } });
    await user.click(screen.getByRole('button', { name: 'Add to Library' }));

    await waitFor(() => expect(created).toHaveLength(1));
    expect(created[0]).toMatchObject({
      platforms: [
        { platform: 'pc-windows', storefront: 'steam' },
        { platform: 'xbox-series', hours_played: 12 },
      ],
    });
  });

  it("starts a DLC with its game's Copy on a platform IGDB lists for the DLC", async () => {
    search.dlc_of = 'ug-parent';
    server.use(
      http.get(`${API}/user-games/ug-parent`, () =>
        HttpResponse.json({
          id: 'ug-parent',
          game: { id: 1, title: 'Base Game' },
          is_wishlisted: false,
          platforms: [
            { id: 'c1', platform: 'android' },
            { id: 'c2', platform: 'pc-windows', storefront: 'steam' },
          ],
        }),
      ),
    );
    open({ platforms: ['PC (Microsoft Windows)'], platform_ids: [6] });

    expect(await screen.findByRole('checkbox', { name: 'PC (Windows)' })).toBeChecked();
    expect(screen.getByText(/Your copies of Base Game are selected/)).toBeInTheDocument();
  });
});
