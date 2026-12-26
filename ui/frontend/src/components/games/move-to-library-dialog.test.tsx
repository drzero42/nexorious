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

/** Answers with the platforms, those named turned off. */
function serveWithout(...off: string[]) {
  server.use(
    http.get(`${API}/platforms`, () =>
      HttpResponse.json({
        platforms: PLATFORMS.map((p) => ({ ...p, enabled: !off.includes(p.name) })),
      }),
    ),
  );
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

  it('leaves out a platform that is off, also when IGDB lists it, and leads to the choice', async () => {
    open('[169,167]');
    serveWithout('xbox-series');

    expect(await checkbox('PlayStation 5')).toBeInTheDocument();
    expect(screen.queryByRole('checkbox', { name: 'Xbox Series X/S' })).not.toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Choose which platforms you see' }),
    ).toBeInTheDocument();
  });

  it('leads to the choice when every platform is off', async () => {
    open('[167]');
    serveWithout('android', 'playstation-5', 'xbox-series');

    expect(await screen.findByText('No platforms available')).toBeInTheDocument();
    expect(
      screen.getByRole('button', { name: 'Choose which platforms you see' }),
    ).toBeInTheDocument();
  });

  it('offers a platform turned on from here, and keeps what is filled in', async () => {
    const user = userEvent.setup();
    const { onOpenChange } = open(null);
    let platforms = PLATFORMS.map((p) => ({
      ...p,
      group: p.name === 'android' ? 'pc_mobile' : 'playstation',
      enabled: p.name !== 'android',
      locked: false,
    }));
    server.use(
      http.get(`${API}/platforms`, () => HttpResponse.json({ platforms })),
      http.patch(`${API}/platforms/choices`, async ({ request }) => {
        const body = (await request.json()) as { platforms: Record<string, boolean> };
        platforms = platforms.map((p) => ({ ...p, enabled: body.platforms[p.name] ?? p.enabled }));
        return HttpResponse.json({ platforms });
      }),
    );
    await user.click(await checkbox('PlayStation 5'));
    await user.click(screen.getByRole('button', { name: /Ownership & playtime/ }));
    fireEvent.change(screen.getByLabelText('Hours'), { target: { value: '12' } });

    await user.click(screen.getByRole('button', { name: 'Choose which platforms you see' }));
    const choices = await screen.findByRole('dialog', { name: 'Platforms' });
    await user.click(within(choices).getByRole('checkbox', { name: 'All of PC & mobile' }));
    // Turned off while it is ticked in the form, which keeps it.
    await user.click(within(choices).getByRole('checkbox', { name: 'All of PlayStation' }));
    await user.click(within(choices).getAllByRole('button', { name: 'Close' })[0]);

    expect(await checkbox('Android')).not.toBeChecked();
    expect(await checkbox('PlayStation 5')).toBeChecked();
    expect(screen.queryByRole('checkbox', { name: 'Xbox Series X/S' })).not.toBeInTheDocument();
    expect(screen.getByLabelText('Hours')).toHaveValue(12);
    expect(onOpenChange).not.toHaveBeenCalled();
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
