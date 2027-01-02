import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor, within } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { GameEditForm } from './game-edit-form';
import { PlayStatus, OwnershipStatus } from '@/types';
import type { UserGame, GameId, UserGameId } from '@/types';

// Mock @tanstack/react-router navigation
const mockNavigate = vi.fn();

vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    useNavigate: () => mockNavigate,
    useParams: () => ({}),
    useSearch: () => ({}),
    useRouterState: vi.fn((opts?: { select?: (s: unknown) => unknown }) => {
      const state = { location: { pathname: '/', search: '', hash: '' } };
      return opts?.select ? opts.select(state) : state;
    }),
  };
});

// Mock sonner toast
// Stable, resettable spies + controllable platform data
const hooks = vi.hoisted(() => ({
  updateGame: vi.fn(),
  addPlatform: vi.fn(),
  removePlatform: vi.fn(),
  updatePlatform: vi.fn(),
  replaceTags: vi.fn(),
  createTag: vi.fn(),
}));

const state = vi.hoisted(() => ({
  platforms: [] as unknown[],
  tags: [] as { id: string; name: string; color: string }[],
}));

vi.mock('@/hooks', () => ({
  useUpdateUserGame: () => ({ mutateAsync: hooks.updateGame }),
  useAddPlatformToUserGame: () => ({ mutateAsync: hooks.addPlatform }),
  useRemovePlatformFromUserGame: () => ({ mutateAsync: hooks.removePlatform }),
  useUpdatePlatformAssociation: () => ({ mutateAsync: hooks.updatePlatform }),
  useReplaceUserGameTags: () => ({ mutateAsync: hooks.replaceTags, isPending: false }),
  useAllPlatforms: () => ({ data: state.platforms, isLoading: false }),
  useAllTags: () => ({ data: state.tags, isLoading: false }),
  useCreateTag: () => ({ mutateAsync: hooks.createTag }),
  useHoursSynced: () => () => false,
}));

const mockGame: UserGame = {
  id: 'f47ac10b-58cc-4372-a567-0e02b2c3d479' as UserGameId,
  game: {
    id: 123 as GameId,
    title: 'Test Game',
    description: 'A test game description',
    genre: 'RPG',
    developer: 'Test Developer',
    publisher: 'Test Publisher',
    release_date: '2024-01-01',
    cover_art_url: '/covers/test.jpg',
    rating_average: 4.5,
    rating_count: 100,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  },
  personal_rating: 4,
  cover_source: 'igdb',
  is_loved: false,
  is_wishlisted: false,
  play_status: PlayStatus.IN_PROGRESS,
  hours_played: 10,
  personal_notes: '<p>Some notes</p>',
  platforms: [
    {
      id: 'ugp-1',
      platform: 'pc',
      storefront: 'steam',
      platform_details: {
        name: 'pc',
        display_name: 'PC',
      },
      storefront_details: {
        name: 'steam',
        display_name: 'Steam',
      },
      is_available: true,
      hours_played: 10,
      ownership_status: OwnershipStatus.OWNED,
      // RFC3339 — the actual format the API returns for a DATE column. The edit
      // form must normalize this to YYYY-MM-DD for the date input (#849).
      acquired_date: '2024-01-15T00:00:00Z',
      created_at: '2024-01-01T00:00:00Z',
    },
  ],
  tags: [
    {
      id: 'tag-1',
      user_id: 'test-user-id',
      name: 'RPG',
      color: '#FF5733',
      created_at: '2024-01-01T00:00:00Z',
      updated_at: '2024-01-01T00:00:00Z',
    },
  ],
  created_at: '2024-01-01T00:00:00Z',
  updated_at: '2024-01-01T00:00:00Z',
};

const mockPlatformsData = [
  {
    name: 'pc',
    display_name: 'PC',
    is_active: true,
    source: 'official',
    default_storefront: 'steam',
    storefronts: [
      {
        name: 'steam',
        display_name: 'Steam',
        is_active: true,
        source: 'official',
        created_at: '2024-01-01T00:00:00Z',
        updated_at: '2024-01-01T00:00:00Z',
      },
    ],
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  },
];

describe('GameEditForm', () => {
  beforeEach(() => {
    vi.clearAllMocks();
    mockNavigate.mockReset();
    Object.values(hooks).forEach((fn) => fn.mockResolvedValue({}));
    state.platforms = [];
    state.tags = [];
  });

  it('renders the form with game title', async () => {
    render(<GameEditForm game={mockGame} />);

    expect(screen.getByText('Test Game')).toBeInTheDocument();
    expect(screen.getByText('Test Developer')).toBeInTheDocument();
  });

  it('renders status dropdowns with current values', async () => {
    render(<GameEditForm game={mockGame} />);

    // Check play status is shown
    expect(screen.getByText('In Progress')).toBeInTheDocument();

    // Check ownership status is shown per platform (in Platforms section)
    expect(screen.getByText('Owned')).toBeInTheDocument();
  });

  it('renders hours played summary', () => {
    render(<GameEditForm game={mockGame} />);

    // Hours played is now shown as aggregate total, not as an editable input
    // The per-platform playtime inputs are in the Platforms section
    expect(screen.getByText('10h total')).toBeInTheDocument();
  });

  it('renders acquired date input per platform with current value', () => {
    const { container } = render(<GameEditForm game={mockGame} />);

    // Acquired date is now per platform, find the date input in the platform section
    // The label isn't connected with htmlFor, so find via input type
    const dateInput = container.querySelector('input[type="date"]');
    expect(dateInput).toHaveValue('2024-01-15');
  });

  it('renders cancel button that navigates back', async () => {
    const user = userEvent.setup();
    render(<GameEditForm game={mockGame} />);

    const cancelButtons = screen.getAllByRole('button', { name: /cancel/i });
    await user.click(cancelButtons[0]);

    expect(mockNavigate).toHaveBeenCalledWith({
      to: '/games/f47ac10b-58cc-4372-a567-0e02b2c3d479',
    });
  });

  it('toggles is loved checkbox', async () => {
    const user = userEvent.setup();
    render(<GameEditForm game={mockGame} />);

    const checkbox = screen.getByRole('checkbox', { name: /mark as loved/i });
    expect(checkbox).not.toBeChecked();

    await user.click(checkbox);
    expect(checkbox).toBeChecked();
  });

  it('deletes only the clicked duplicate row id on save (#846)', async () => {
    const user = userEvent.setup();
    state.platforms = mockPlatformsData; // PC available with a Steam storefront

    // A game with TWO PC rows: ugp-1 (Steam) and ugp-2 (no storefront).
    const twoRowGame: UserGame = {
      ...mockGame,
      platforms: [
        mockGame.platforms[0], // ugp-1, pc, steam
        {
          id: 'ugp-2',
          platform: 'pc',
          storefront: undefined,
          platform_details: mockGame.platforms[0].platform_details,
          is_available: true,
          hours_played: 0,
          ownership_status: OwnershipStatus.OWNED,
          created_at: '2024-01-01T00:00:00Z',
        },
      ],
    };

    render(<GameEditForm game={twoRowGame} />);

    // Two remove buttons exist, disambiguated by storefront in their accessible name.
    expect(screen.getByRole('button', { name: 'Remove PC / Steam' })).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: 'Remove PC' })); // the no-storefront row (ugp-2)
    await user.click(screen.getAllByRole('button', { name: /save changes/i })[0]);

    await waitFor(() =>
      expect(hooks.removePlatform).toHaveBeenCalledWith({
        userGameId: twoRowGame.id,
        platformAssociationId: 'ugp-2',
      }),
    );
    // The Steam row must NOT be deleted.
    expect(hooks.removePlatform).not.toHaveBeenCalledWith({
      userGameId: twoRowGame.id,
      platformAssociationId: 'ugp-1',
    });
    expect(hooks.addPlatform).not.toHaveBeenCalled();
  });

  it('adds a second copy of a platform with default ownership/hours on save (#848)', async () => {
    const user = userEvent.setup();
    state.platforms = mockPlatformsData; // PC available (Steam storefront)

    // mockGame already holds PC + Steam (ugp-1); add a second PC copy.
    render(<GameEditForm game={mockGame} />);

    await user.click(screen.getByRole('button', { name: /add platform/i }));
    await user.click(screen.getByRole('option', { name: /^PC$/ }));
    await user.click(screen.getAllByRole('button', { name: /save changes/i })[0]);

    // The only free slot for a second PC copy is "No storefront".
    await waitFor(() =>
      expect(hooks.addPlatform).toHaveBeenCalledWith({
        userGameId: mockGame.id,
        data: {
          platform: 'pc',
          storefront: undefined,
          hoursPlayed: 0,
          ownershipStatus: OwnershipStatus.OWNED,
          acquiredDate: undefined,
        },
      }),
    );
    // The existing Steam row is untouched.
    expect(hooks.removePlatform).not.toHaveBeenCalled();
  });

  it("saves a copy's changed platform (#2279)", async () => {
    const user = userEvent.setup();
    state.platforms = [
      ...mockPlatformsData,
      { ...mockPlatformsData[0], name: 'mac', display_name: 'Mac' },
    ];

    render(<GameEditForm game={mockGame} />);

    await user.click(screen.getByRole('combobox', { name: 'Change platform: PC' }));
    await user.click(screen.getByRole('option', { name: /Mac$/ }));
    await user.click(screen.getAllByRole('button', { name: /save changes/i })[0]);

    await waitFor(() =>
      expect(hooks.updatePlatform).toHaveBeenCalledWith({
        userGameId: mockGame.id,
        platformAssociationId: 'ugp-1',
        data: {
          platform: 'mac',
          storefront: 'steam',
          hoursPlayed: 10,
          ownershipStatus: OwnershipStatus.OWNED,
          acquiredDate: '2024-01-15',
        },
      }),
    );
    expect(hooks.addPlatform).not.toHaveBeenCalled();
    expect(hooks.removePlatform).not.toHaveBeenCalled();
  });

  describe("a Copy's platform list", () => {
    const PLATFORMS = [
      { name: 'android', display_name: 'Android', igdb_platform_ids: [34], storefronts: [] },
      { name: 'pc', display_name: 'PC', igdb_platform_ids: [6], storefronts: [] },
      { name: 'playstation-4', display_name: 'PlayStation 4', igdb_platform_ids: [48] },
      { name: 'playstation-5', display_name: 'PlayStation 5', igdb_platform_ids: [167] },
      { name: 'xbox-series', display_name: 'Xbox Series X/S', igdb_platform_ids: [169] },
    ];
    const LISTED = 'Available on these platforms';
    const OTHERS = 'Other platforms';

    /** Opens the list of the game's one Copy. */
    async function openList(igdb_platform_ids?: string) {
      const user = userEvent.setup();
      state.platforms = PLATFORMS;
      render(
        <GameEditForm game={{ ...mockGame, game: { ...mockGame.game, igdb_platform_ids } }} />,
      );
      await user.click(screen.getByRole('combobox', { name: 'Change platform: PC' }));
      return user;
    }
    // Without a logo, a platform's first letter is shown before its name.
    const options = (list: HTMLElement) =>
      within(list)
        .getAllByRole('option')
        .map((o) => o.querySelector(':scope > span:last-child')!.textContent);
    const group = (name: string) => screen.getByRole('group', { name });

    it('shows the platforms IGDB lists first, and then the others', async () => {
      await openList('[169,167]');
      expect(options(group(LISTED))).toEqual(['PlayStation 5', 'Xbox Series X/S']);
      expect(options(group(OTHERS))).toEqual(['Android', 'PC', 'PlayStation 4']);
      expect(options(screen.getByRole('listbox'))[0]).toBe('PlayStation 5');
    });

    it('searches all platforms, in the same order', async () => {
      const user = await openList('[169,167]');
      await user.type(screen.getByPlaceholderText('Search platforms...'), 'playstation');
      expect(options(screen.getByRole('listbox'))).toEqual(['PlayStation 5', 'PlayStation 4']);
    });

    it.each([
      ['xbox', LISTED, OTHERS],
      ['android', OTHERS, LISTED],
    ])('shows no empty heading when %s matches one group', async (query, shown, hidden) => {
      const user = await openList('[169,167]');
      await user.type(screen.getByPlaceholderText('Search platforms...'), query);
      expect(screen.getByText(shown)).toBeInTheDocument();
      expect(screen.queryByText(hidden)).not.toBeInTheDocument();
    });

    it.each([undefined, '[9999]', '167,169'])(
      'is the full list, without headings, for stored platforms %s',
      async (stored) => {
        await openList(stored);
        expect(options(screen.getByRole('listbox'))).toEqual(PLATFORMS.map((p) => p.display_name));
        for (const heading of [LISTED, OTHERS, 'Platforms']) {
          expect(screen.queryByText(heading)).not.toBeInTheDocument();
        }
      },
    );
  });

  it('saves the selected tags as names via replace-set on save (#1054)', async () => {
    const user = userEvent.setup();
    state.tags = [{ id: 'tag-1', name: 'RPG', color: '#FF5733' }];
    render(<GameEditForm game={mockGame} />);

    await user.click(screen.getAllByRole('button', { name: /save changes/i })[0]);

    await waitFor(() => {
      expect(hooks.replaceTags).toHaveBeenCalledWith({
        userGameId: mockGame.id,
        tags: ['RPG'],
      });
    });
  });

  it('preserves inline-created tag name on save without server refetch (#1054)', async () => {
    // Regression: before the fix, a tag created inline (via handleCreateTag) was
    // added to selectedTagIds but NOT to tagNameById (which was derived only from
    // the server `tags` list). On save, tagNameById.get(created.id) returned
    // undefined and the name was filtered out, so replaceTags received [] instead
    // of ['Indie'].
    const user = userEvent.setup();

    // No pre-existing tags in the server list — simulates a fresh state where
    // 'Indie' doesn't exist yet and won't appear in allTags without the fix.
    state.tags = [];

    const createdTag: {
      id: string;
      name: string;
      color: string;
      user_id: string;
      created_at: string;
      updated_at: string;
    } = {
      id: 'tag-new',
      name: 'Indie',
      color: '#888888',
      user_id: 'u1',
      created_at: '',
      updated_at: '',
    };
    hooks.createTag.mockResolvedValue(createdTag);

    // Game with no initial tags so the only tag in the save payload comes from
    // the inline creation.
    const noTagGame: typeof mockGame = { ...mockGame, tags: [] };
    render(<GameEditForm game={noTagGame} />);

    // Open the tag selector popover.
    await user.click(screen.getByRole('combobox', { name: /select tags/i }));

    // Type the new tag name so the "Create" option appears.
    const searchInput = screen.getByPlaceholderText('Search tags...');
    await user.type(searchInput, 'Indie');

    // Click the "Create «Indie»" command item (role=option in cmdk).
    const createOption = await screen.findByRole('option', { name: /Create "Indie"/i });
    await user.click(createOption);

    // Wait for createTag to have been called (handleCreateTag is async).
    await waitFor(() => expect(hooks.createTag).toHaveBeenCalledWith({ name: 'Indie' }));

    // Now save the form.
    await user.click(screen.getAllByRole('button', { name: /save changes/i })[0]);

    // The fix ensures the created tag's name is resolved via allTags (which
    // includes createdTags), so replaceTags receives ['Indie'] not [].
    await waitFor(() => {
      expect(hooks.replaceTags).toHaveBeenCalledWith({
        userGameId: noTagGame.id,
        tags: ['Indie'],
      });
    });
  });
});
