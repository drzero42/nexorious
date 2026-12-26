import { describe, it, expect, vi } from 'vitest';
import userEvent from '@testing-library/user-event';
import { http, HttpResponse } from 'msw';
import { fireEvent, render, screen, waitFor, within } from '@/test/test-utils';
import { server } from '@/test/mocks/server';
import type { UserGame } from '@/types';
import { MoveToLibraryDialog } from './move-to-library-dialog';

const API = '/api';

const PLATFORMS = [
  { name: 'android', display_name: 'Android', igdb_platform_ids: [34], storefronts: [] },
  {
    name: 'playstation-5',
    display_name: 'PlayStation 5',
    igdb_platform_ids: [167],
    storefronts: [],
  },
  {
    name: 'xbox-series',
    display_name: 'Xbox Series X/S',
    igdb_platform_ids: [169],
    storefronts: [],
  },
];

/** Opens the dialog for a game with the given stored IGDB platforms. */
function open(igdb_platform_ids: string | null) {
  const moved: unknown[] = [];
  server.use(
    http.get(`${API}/platforms`, () => HttpResponse.json({ platforms: PLATFORMS })),
    http.post(`${API}/user-games/ug-1/move-to-library`, async ({ request }) => {
      moved.push(await request.json());
      return HttpResponse.json({ id: 'ug-1' });
    }),
  );
  const onOpenChange = vi.fn();
  const game = { id: 'ug-1', game: { id: 1, title: 'GTA VI', igdb_platform_ids } };
  render(
    <MoveToLibraryDialog game={game as unknown as UserGame} open onOpenChange={onOpenChange} />,
  );
  return { moved, onOpenChange };
}

const checkbox = (name: string) => screen.findByRole('checkbox', { name });
const confirm = () => screen.getByRole('button', { name: 'Move to library' });

describe('MoveToLibraryDialog', () => {
  it('offers the platforms IGDB lists, none checked, with the others folded away', async () => {
    const user = userEvent.setup();
    open('[169,167]');

    expect(await checkbox('PlayStation 5')).not.toBeChecked();
    expect(await checkbox('Xbox Series X/S')).not.toBeChecked();
    expect(screen.queryByRole('checkbox', { name: 'Android' })).not.toBeInTheDocument();
    expect(confirm()).toBeDisabled();

    await user.click(screen.getByRole('button', { name: /Other platforms \(1\)/ }));
    await user.click(await checkbox('Android'));
    expect(confirm()).toBeEnabled();
  });

  it('offers every platform for a game without stored IGDB platforms', async () => {
    open(null);

    expect(await checkbox('Android')).toBeInTheDocument();
    expect(screen.getAllByRole('checkbox')).toHaveLength(3);
    expect(screen.queryByText('Available on these platforms')).not.toBeInTheDocument();
  });

  it('moves two Copies, each with its own ownership status, date and hours', async () => {
    const user = userEvent.setup();
    const { moved, onOpenChange } = open('[169,167]');

    await user.click(await checkbox('PlayStation 5'));
    await user.click(await checkbox('Xbox Series X/S'));
    await user.click(screen.getByRole('button', { name: /Ownership & playtime/ }));
    fireEvent.change(screen.getAllByLabelText('Acquired')[0], { target: { value: '2026-11-19' } });
    fireEvent.change(screen.getAllByLabelText('Hours')[0], { target: { value: '12' } });
    await user.click(screen.getAllByRole('combobox', { name: 'Ownership' })[1]);
    await user.click(await screen.findByRole('option', { name: 'Borrowed' }));
    await user.click(confirm());

    await waitFor(() => expect(onOpenChange).toHaveBeenCalledWith(false));
    expect(moved).toEqual([
      {
        platforms: [
          {
            platform: 'playstation-5',
            is_available: true,
            ownership_status: 'owned',
            acquired_date: '2026-11-19',
            hours_played: 12,
          },
          { platform: 'xbox-series', is_available: true, ownership_status: 'borrowed' },
        ],
      },
    ]);
  });

  it('shows why the move failed', async () => {
    const user = userEvent.setup();
    open('[167]');
    server.use(
      http.post(`${API}/user-games/ug-1/move-to-library`, () =>
        HttpResponse.json({ message: 'the server is on fire' }, { status: 500 }),
      ),
    );

    await user.click(await checkbox('PlayStation 5'));
    await user.click(confirm());
    const error = await within(screen.getByRole('dialog')).findByText('the server is on fire');
    expect(error).toBeInTheDocument();
  });
});
