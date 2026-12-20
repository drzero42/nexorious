import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { Route } from './$id.index';

// vi.hoisted ensures mockNavigate is captured by the vi.mock factory below
const { mockNavigate } = vi.hoisted(() => ({
  mockNavigate: vi.fn(),
}));

// Override the global setup.ts mock for this test file only
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    useNavigate: () => mockNavigate,
    useSearch: () => ({}),
    Link: ({ children }: { children: React.ReactNode }) => <a href="#">{children}</a>,
  };
});

vi.mock('@/hooks', () => ({
  useUserGame: vi.fn(),
  useUserGameDlc: vi.fn(() => ({ data: undefined })),
  useUserGameVersions: vi.fn(() => ({ data: undefined })),
  useIGDBDlc: vi.fn(() => ({ data: [], isLoading: false, error: null })),
  useDeleteUserGame: vi.fn(),
  useSettings: vi.fn(),
  useMoveToLibrary: vi.fn(),
  useAllPlatforms: vi.fn(),
  // Pool hooks consumed by the always-mounted AddToPoolDialog. Inline default
  // implementations (survive vi.clearAllMocks, which only clears call history).
  usePools: vi.fn(() => ({ data: [] })),
  useGamePoolMemberships: vi.fn(() => ({ data: [] })),
  useAddPoolGame: vi.fn(() => ({ mutate: vi.fn() })),
  useRemovePoolGame: vi.fn(() => ({ mutate: vi.fn() })),
  useCreatePool: vi.fn(() => ({ mutateAsync: vi.fn() })),
  useDateFormat: vi.fn(() => ({
    formatDate: (v: string | null | undefined) => (v ? new Date(v).toLocaleDateString() : '-'),
    formatDateTime: (v: string | null | undefined) => (v ? new Date(v).toLocaleString() : '-'),
    formatRelativeTime: (v: string | null | undefined, fallback = '-') =>
      v ? new Date(v).toLocaleString() : fallback,
  })),
}));

// Minimal mock game — only the fields the component null-checks against
const mockGame = {
  id: 'game-123',
  play_status: 'not_started' as const,
  personal_rating: null,
  is_loved: false,
  hours_played: 0,
  personal_notes: null,
  platforms: [],
  game: {
    id: 1,
    title: 'Test Game',
    cover_art_url: null,
    developer: null,
    publisher: null,
    genre: null,
    release_date: null,
    game_modes: null,
    themes: null,
    player_perspectives: null,
    igdb_slug: null,
    description: null,
    howlongtobeat_main: null,
    howlongtobeat_extra: null,
    howlongtobeat_completionist: null,
  },
};

describe('GameDetailPage — Back to Games navigation', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    sessionStorage.clear();

    // Mock Route.useParams so the component doesn't need a router context
    vi.spyOn(Route, 'useParams').mockReturnValue({ id: 'game-123' });

    const { useUserGame, useDeleteUserGame, useSettings, useMoveToLibrary, useAllPlatforms } =
      vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: mockGame,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useUserGame>);
    useDeleteUserGame.mockReturnValue({
      mutateAsync: vi.fn().mockResolvedValue(undefined),
    } as unknown as ReturnType<typeof useDeleteUserGame>);
    useSettings.mockReturnValue({
      data: { dealRegion: 'us', dateFormat: 'auto' },
    } as unknown as ReturnType<typeof useSettings>);
    useMoveToLibrary.mockReturnValue({
      mutateAsync: vi.fn().mockResolvedValue(undefined),
      isPending: false,
      error: null,
    } as unknown as ReturnType<typeof useMoveToLibrary>);
    useAllPlatforms.mockReturnValue({
      data: [],
    } as unknown as ReturnType<typeof useAllPlatforms>);
  });

  it('navigates to the stored referrer (with filters) when Back is clicked', async () => {
    const user = userEvent.setup();
    sessionStorage.setItem(
      'game_return',
      JSON.stringify({ to: '/games', label: 'games', search: { q: 'foo', status: 'completed' } }),
    );

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /back to games/i }));

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/games',
      search: { q: 'foo', status: 'completed' },
    });
  });

  it('reflects the referrer label and target (Library Health)', async () => {
    const user = userEvent.setup();
    sessionStorage.setItem(
      'game_return',
      JSON.stringify({ to: '/library-health', label: 'libraryHealth' }),
    );

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /back to library health/i }));

    expect(mockNavigate).toHaveBeenCalledWith({ to: '/library-health' });
  });

  it('navigates to bare /games when no referrer is stored', async () => {
    const user = userEvent.setup();
    // sessionStorage is empty (cleared in beforeEach)

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /back to games/i }));

    expect(mockNavigate).toHaveBeenCalledWith({ to: '/games' });
  });

  it('error state Back uses the stored referrer', async () => {
    const user = userEvent.setup();
    sessionStorage.setItem(
      'game_return',
      JSON.stringify({ to: '/games', label: 'games', search: { status: 'in_progress' } }),
    );

    const { useUserGame } = vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('Not found'),
    } as ReturnType<typeof useUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /back to games/i }));

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/games',
      search: { status: 'in_progress' },
    });
  });

  it('error state Back falls back to /games when no referrer stored', async () => {
    const user = userEvent.setup();

    const { useUserGame } = vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: undefined,
      isLoading: false,
      error: new Error('Not found'),
    } as ReturnType<typeof useUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /back to games/i }));

    expect(mockNavigate).toHaveBeenCalledWith({ to: '/games' });
  });

  it('navigates to the stored referrer after deleting a game', async () => {
    const user = userEvent.setup();
    sessionStorage.setItem(
      'game_return',
      JSON.stringify({ to: '/games', label: 'games', search: { q: 'rpg' } }),
    );

    const mockMutateAsync = vi.fn().mockResolvedValue(undefined);
    const { useDeleteUserGame } = vi.mocked(await import('@/hooks'));
    useDeleteUserGame.mockReturnValue({
      mutateAsync: mockMutateAsync,
    } as unknown as ReturnType<typeof useDeleteUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    // Open the delete confirmation dialog
    await user.click(screen.getByRole('button', { name: /remove/i }));
    await waitFor(() => {
      expect(screen.getByRole('alertdialog')).toBeInTheDocument();
    });

    // Confirm deletion (trigger is now inert behind the modal)
    await user.click(screen.getByRole('button', { name: 'Remove' }));

    await waitFor(() => {
      expect(mockMutateAsync).toHaveBeenCalledWith('game-123');
    });
    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/games',
      search: { q: 'rpg' },
    });
  });

  it('restores page number without double-encoding (regression: page="2" not page="\\"2\\"")', async () => {
    const user = userEvent.setup();
    sessionStorage.setItem(
      'game_return',
      JSON.stringify({ to: '/games', label: 'games', search: { page: '2', status: 'completed' } }),
    );

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /back to games/i }));

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/games',
      search: { page: '2', status: 'completed' },
    });
  });

  it('navigates to bare /games after deleting when no return URL stored', async () => {
    const user = userEvent.setup();

    const mockMutateAsync = vi.fn().mockResolvedValue(undefined);
    const { useDeleteUserGame } = vi.mocked(await import('@/hooks'));
    useDeleteUserGame.mockReturnValue({
      mutateAsync: mockMutateAsync,
    } as unknown as ReturnType<typeof useDeleteUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    await user.click(screen.getByRole('button', { name: /remove/i }));
    await waitFor(() => {
      expect(screen.getByRole('alertdialog')).toBeInTheDocument();
    });
    await user.click(screen.getByRole('button', { name: 'Remove' }));

    await waitFor(() => {
      expect(mockMutateAsync).toHaveBeenCalled();
    });
    expect(mockNavigate).toHaveBeenCalledWith({ to: '/games' });
  });
});

describe('GameDetailPage — IGDB rating display', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    sessionStorage.clear();

    vi.spyOn(Route, 'useParams').mockReturnValue({ id: 'game-123' });

    const { useDeleteUserGame, useSettings, useMoveToLibrary, useAllPlatforms } = vi.mocked(
      await import('@/hooks'),
    );
    useDeleteUserGame.mockReturnValue({
      mutateAsync: vi.fn().mockResolvedValue(undefined),
    } as unknown as ReturnType<typeof useDeleteUserGame>);
    useSettings.mockReturnValue({
      data: { dealRegion: 'us', dateFormat: 'auto' },
    } as unknown as ReturnType<typeof useSettings>);
    useMoveToLibrary.mockReturnValue({
      mutateAsync: vi.fn().mockResolvedValue(undefined),
      isPending: false,
      error: null,
    } as unknown as ReturnType<typeof useMoveToLibrary>);
    useAllPlatforms.mockReturnValue({
      data: [],
    } as unknown as ReturnType<typeof useAllPlatforms>);
  });

  it('shows IGDB rating in Quick Stats bar when rating_average is present', async () => {
    const { useUserGame } = vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: {
        ...mockGame,
        game: { ...mockGame.game, rating_average: 85.0 },
      },
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    expect(screen.getByText('8.5')).toBeInTheDocument();
    expect(screen.getByText('IGDB')).toBeInTheDocument();
  });

  it('does not show IGDB rating in Quick Stats bar when rating_average is null', async () => {
    const { useUserGame } = vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: {
        ...mockGame,
        game: { ...mockGame.game, rating_average: null },
      },
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    expect(screen.queryByText('IGDB')).not.toBeInTheDocument();
  });
});

describe('GameDetailPage — personal notes', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    sessionStorage.clear();

    vi.spyOn(Route, 'useParams').mockReturnValue({ id: 'game-123' });

    const { useDeleteUserGame, useSettings, useMoveToLibrary, useAllPlatforms } = vi.mocked(
      await import('@/hooks'),
    );
    useDeleteUserGame.mockReturnValue({
      mutateAsync: vi.fn().mockResolvedValue(undefined),
    } as unknown as ReturnType<typeof useDeleteUserGame>);
    useSettings.mockReturnValue({
      data: { dealRegion: 'us', dateFormat: 'auto' },
    } as unknown as ReturnType<typeof useSettings>);
    useMoveToLibrary.mockReturnValue({
      mutateAsync: vi.fn().mockResolvedValue(undefined),
      isPending: false,
      error: null,
    } as unknown as ReturnType<typeof useMoveToLibrary>);
    useAllPlatforms.mockReturnValue({
      data: [],
    } as unknown as ReturnType<typeof useAllPlatforms>);
  });

  // Regression: notes were put in the page as raw HTML, so a note from an
  // import or the API could run script in the viewer's session.
  it('shows the formatting but strips script from the notes', async () => {
    const { useUserGame } = vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: {
        ...mockGame,
        personal_notes:
          '<p><strong>Great</strong> game</p><img src=x onerror="alert(1)">' +
          '<a href="javascript:alert(1)">click</a>',
      },
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useUserGame>);

    const { GameDetailPage } = await import('./$id.index');
    const { container } = render(<GameDetailPage />);

    expect(screen.getByText('Great').tagName).toBe('STRONG');
    expect(container.querySelector('img[onerror]')).toBeNull();
    expect(container.querySelector('a[href^="javascript"]')).toBeNull();
    expect(screen.getByText('click')).toBeInTheDocument();
  });
});

describe('GameDetailPage — Add DLC', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    vi.spyOn(Route, 'useParams').mockReturnValue({ id: 'game-123' });
    const { useUserGame, useDeleteUserGame, useSettings, useMoveToLibrary, useAllPlatforms } =
      vi.mocked(await import('@/hooks'));
    useUserGame.mockReturnValue({
      data: mockGame,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useUserGame>);
    useDeleteUserGame.mockReturnValue({
      mutateAsync: vi.fn(),
    } as unknown as ReturnType<typeof useDeleteUserGame>);
    useSettings.mockReturnValue({
      data: { dealRegion: 'us', dateFormat: 'auto' },
    } as unknown as ReturnType<typeof useSettings>);
    useMoveToLibrary.mockReturnValue({
      mutateAsync: vi.fn(),
      isPending: false,
      error: null,
    } as unknown as ReturnType<typeof useMoveToLibrary>);
    useAllPlatforms.mockReturnValue({
      data: [],
    } as unknown as ReturnType<typeof useAllPlatforms>);
  });

  async function renderWithDlcInfo(info: unknown) {
    const { useUserGameDlc } = vi.mocked(await import('@/hooks'));
    useUserGameDlc.mockReturnValue({ data: info } as unknown as ReturnType<typeof useUserGameDlc>);
    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);
  }

  it('offers Add DLC on a game IGDB lists DLC for', async () => {
    await renderWithDlcInfo({ parent: null, dlc: [], has_dlc: true, igdb_configured: true });
    expect(screen.getByRole('button', { name: 'Add DLC' })).toBeInTheDocument();
  });

  it('hides Add DLC on a game IGDB lists no DLC for, or not fetched since', async () => {
    await renderWithDlcInfo({ parent: null, dlc: [], has_dlc: false, igdb_configured: true });
    expect(screen.queryByRole('button', { name: 'Add DLC' })).not.toBeInTheDocument();
  });

  it('hides Add DLC without IGDB', async () => {
    await renderWithDlcInfo({ parent: null, dlc: [], has_dlc: true, igdb_configured: false });
    expect(screen.queryByRole('button', { name: 'Add DLC' })).not.toBeInTheDocument();
  });

  it('hides Add DLC on a DLC', async () => {
    await renderWithDlcInfo({
      parent: { igdb_id: 122133, title: 'Not for Broadcast', library: null },
      dlc: [],
      has_dlc: true,
      igdb_configured: true,
    });
    expect(screen.queryByRole('button', { name: 'Add DLC' })).not.toBeInTheDocument();
  });

  it("shows a remaster's original and the user's other versions (#2018)", async () => {
    const { useUserGameVersions } = vi.mocked(await import('@/hooks'));
    const entry = (id: string, title: string) => ({
      user_game_id: id,
      igdb_id: 1,
      title,
      cover_art_url: null,
      release_date: null,
      game_type: 0,
      play_status: 'not_started',
      platforms: [],
    });
    useUserGameVersions.mockReturnValue({
      data: {
        other_versions: [entry('ug-deluxe', 'Return to Arkham Deluxe')],
        remakes: [],
        remake_of: {
          game_type: 9,
          versions: [entry('ug-batman', 'Batman: Arkham Asylum')],
          title: null,
          igdb_slug: null,
        },
      },
    } as unknown as ReturnType<typeof useUserGameVersions>);
    const { GameDetailPage } = await import('./$id.index');
    render(<GameDetailPage />);

    expect(screen.getByText(/Remaster of/)).toBeInTheDocument();
    expect(screen.getByRole('link', { name: 'Batman: Arkham Asylum' })).toBeInTheDocument();
    expect(screen.getByRole('region', { name: 'Other versions you own' })).toBeInTheDocument();
  });
});
