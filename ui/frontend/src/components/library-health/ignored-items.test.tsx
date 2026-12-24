import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { IgnoredItems } from './ignored-items';

vi.mock('@/hooks', () => ({
  useIgnoredItems: vi.fn(),
  useRestoreSmell: vi.fn(),
}));

const mkMutation = (over = {}) => ({
  mutateAsync: vi.fn().mockResolvedValue({}),
  isPending: false,
  ...over,
});

describe('IgnoredItems', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    const { useIgnoredItems, useRestoreSmell } = vi.mocked(await import('@/hooks'));
    useIgnoredItems.mockReturnValue({
      data: {
        items: [{ user_game_id: 'ug-1', title: 'Hades', created_at: '2026-06-01' }],
        total: 1,
        page: 1,
        per_page: 200,
        pages: 1,
      },
      isLoading: false,
    } as unknown as ReturnType<typeof useIgnoredItems>);
    useRestoreSmell.mockReturnValue(mkMutation() as unknown as ReturnType<typeof useRestoreSmell>);
  });

  it('lists ignored games', () => {
    render(<IgnoredItems checkID="orphan-game" />);
    expect(screen.getByText('Hades')).toBeInTheDocument();
  });

  it('calls restore with the check id and game id', async () => {
    const user = userEvent.setup();
    const mutateAsync = vi.fn().mockResolvedValue({ restored: 1 });
    const { useRestoreSmell } = vi.mocked(await import('@/hooks'));
    useRestoreSmell.mockReturnValue(
      mkMutation({ mutateAsync }) as unknown as ReturnType<typeof useRestoreSmell>,
    );
    render(<IgnoredItems checkID="orphan-game" />);
    await user.click(screen.getByRole('button', { name: /restore/i }));
    await waitFor(() =>
      expect(mutateAsync).toHaveBeenCalledWith({ checkID: 'orphan-game', userGameIds: ['ug-1'] }),
    );
  });

  it("shows an ignored storefront entry with its store's game and restores the entry", async () => {
    const user = userEvent.setup();
    const mutateAsync = vi.fn().mockResolvedValue({ restored: 1 });
    const { useIgnoredItems, useRestoreSmell } = vi.mocked(await import('@/hooks'));
    useIgnoredItems.mockReturnValue({
      data: {
        items: [
          {
            user_game_id: 'ug-1',
            title: 'GRID (2019)',
            created_at: '2026-12-24',
            external_game_id: 'eg-1',
            storefront_name: 'Steam',
            external_title: 'GRID',
            store_igdb_id: 2,
            store_igdb_title: 'GRID (2008)',
          },
        ],
        total: 1,
        page: 1,
        per_page: 200,
        pages: 1,
      },
      isLoading: false,
    } as unknown as ReturnType<typeof useIgnoredItems>);
    useRestoreSmell.mockReturnValue(
      mkMutation({ mutateAsync }) as unknown as ReturnType<typeof useRestoreSmell>,
    );
    render(<IgnoredItems checkID="store-disagrees-with-match" />);
    expect(screen.getByText(/the store says GRID \(2008\)/)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: /restore/i }));
    await waitFor(() =>
      expect(mutateAsync).toHaveBeenCalledWith({
        checkID: 'store-disagrees-with-match',
        externalGameIds: ['eg-1'],
      }),
    );
  });

  it('shows an empty message when there are no ignored games', async () => {
    const { useIgnoredItems } = vi.mocked(await import('@/hooks'));
    useIgnoredItems.mockReturnValue({
      data: { items: [], total: 0, page: 1, per_page: 200, pages: 0 },
      isLoading: false,
    } as unknown as ReturnType<typeof useIgnoredItems>);
    render(<IgnoredItems checkID="orphan-game" />);
    expect(screen.getByText(/no ignored games/i)).toBeInTheDocument();
  });

  const mkPage = (
    page: number,
    pages: number,
    items = [{ user_game_id: `ug-p${page}`, title: `Game ${page}`, created_at: '2026-06-01' }],
  ) => ({
    data: { items, total: pages * 25, page, per_page: 25, pages },
    isLoading: false,
    isFetching: false,
  });

  it('hides pagination controls for a single page', () => {
    render(<IgnoredItems checkID="orphan-game" />);
    expect(screen.queryByRole('button', { name: /next/i })).not.toBeInTheDocument();
  });

  it('pages through ignored games beyond the first page', async () => {
    const user = userEvent.setup();
    const { useIgnoredItems } = vi.mocked(await import('@/hooks'));
    useIgnoredItems.mockImplementation(
      (_checkID: string, page: number) =>
        mkPage(page, 3) as unknown as ReturnType<typeof useIgnoredItems>,
    );
    render(<IgnoredItems checkID="orphan-game" />);
    expect(screen.getByText('Page 1 of 3')).toBeInTheDocument();
    expect(screen.getByText('75 ignored')).toBeInTheDocument();
    expect(screen.getByRole('button', { name: /previous/i })).toBeDisabled();

    await user.click(screen.getByRole('button', { name: /next/i }));
    expect(useIgnoredItems).toHaveBeenLastCalledWith('orphan-game', 2, true);
    expect(screen.getByText('Page 2 of 3')).toBeInTheDocument();
    expect(screen.getByText('Game 2')).toBeInTheDocument();
  });

  it('steps back a page after restoring the last item on a later page', async () => {
    const user = userEvent.setup();
    const { useIgnoredItems } = vi.mocked(await import('@/hooks'));
    useIgnoredItems.mockImplementation(
      (_checkID: string, page: number) =>
        mkPage(page, 2) as unknown as ReturnType<typeof useIgnoredItems>,
    );
    render(<IgnoredItems checkID="orphan-game" />);
    await user.click(screen.getByRole('button', { name: /next/i }));
    expect(screen.getByText('Page 2 of 2')).toBeInTheDocument();

    await user.click(screen.getByRole('button', { name: /restore/i }));
    await waitFor(() => expect(screen.getByText('Page 1 of 2')).toBeInTheDocument());
    expect(useIgnoredItems).toHaveBeenLastCalledWith('orphan-game', 1, true);
  });
});
