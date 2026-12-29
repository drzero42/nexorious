import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen, waitFor } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { GameFilters, type GameFiltersProps } from './game-filters';
import { PlayStatus } from '@/types';
import type { Platform, Storefront } from '@/types/platform';
import type { Tag } from '@/types';

// Mock the hooks module
vi.mock('@/hooks', () => ({
  useAllPlatforms: vi.fn(),
  useAllStorefronts: vi.fn(),
  useFilterOptions: vi.fn(),
  useAllTags: vi.fn(),
  usePools: vi.fn(),
}));

// Mock lucide-react icons
vi.mock('lucide-react', () => ({
  SlidersHorizontal: () => null,
  Grid: ({ className }: { className?: string }) => (
    <div data-testid="grid-icon" className={className}>
      Grid
    </div>
  ),
  List: ({ className }: { className?: string }) => (
    <div data-testid="list-icon" className={className}>
      List
    </div>
  ),
  X: ({ className }: { className?: string }) => (
    <div data-testid="x-icon" className={className}>
      X
    </div>
  ),
  ChevronDown: ({ className }: { className?: string }) => (
    <div data-testid="chevron-down-icon" className={className}>
      ▼
    </div>
  ),
  ChevronUp: ({ className }: { className?: string }) => (
    <div data-testid="chevron-up-icon" className={className}>
      ▲
    </div>
  ),
  Minus: () => null,
  Check: ({ className }: { className?: string }) => (
    <div data-testid="check-icon" className={className}>
      ✓
    </div>
  ),
  ArrowDownAZ: ({ className }: { className?: string }) => (
    <div data-testid="arrow-down-az-icon" className={className}>
      AZ↓
    </div>
  ),
  ArrowUpAZ: ({ className }: { className?: string }) => (
    <div data-testid="arrow-up-az-icon" className={className}>
      AZ↑
    </div>
  ),
  ArrowDown: ({ className }: { className?: string }) => (
    <div data-testid="arrow-down-icon" className={className}>
      ↓
    </div>
  ),
  ArrowUp: ({ className }: { className?: string }) => (
    <div data-testid="arrow-up-icon" className={className}>
      ↑
    </div>
  ),
}));

const mockStorefronts: Storefront[] = [
  {
    name: 'steam',
    display_name: 'Steam',
  },
  {
    name: 'epic-games-store',
    display_name: 'Epic Games Store',
  },
];

const mockPlatforms: Platform[] = [
  {
    name: 'pc',
    display_name: 'PC',
    storefronts: mockStorefronts,
  },
  {
    name: 'ps5',
    display_name: 'PlayStation 5',
  },
  {
    name: 'xbox-series-x',
    display_name: 'Xbox Series X',
  },
];

const mockTags: Tag[] = [
  {
    id: 'tag-1',
    name: 'Favorite',
    color: '#ff0000',
    user_id: 'user-1',
    game_count: 5,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  },
  {
    id: 'tag-2',
    name: 'Backlog',
    color: '#00ff00',
    user_id: 'user-1',
    game_count: 10,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  },
];

const defaultProps: GameFiltersProps = {
  filters: {
    search: '',
  },
  onFiltersChange: vi.fn(),
  viewMode: 'grid',
  onViewModeChange: vi.fn(),
  sortBy: 'title',
  sortOrder: 'asc',
  onSortByChange: vi.fn(),
  onSortOrderToggle: vi.fn(),
};

const mockPools = [
  { id: 'pool-1', name: 'Up next', color: null, position: 0 },
  { id: 'pool-2', name: 'Co-op night', color: null, position: 1 },
];

// Mock filter options data
const mockFilterOptions = {
  genres: ['Action', 'RPG', 'Adventure'],
  gameModes: ['Single player', 'Multiplayer', 'Co-op'],
  themes: ['Horror', 'Sci-fi', 'Fantasy'],
  playerPerspectives: ['First person', 'Third person', 'Isometric'],
};

// The filter controls live in a sheet opened by the "Filters" button.
async function openFilters(user: ReturnType<typeof userEvent.setup>) {
  await user.click(screen.getByRole('button', { name: /^Filters/ }));
}

describe('GameFilters', () => {
  beforeEach(async () => {
    vi.clearAllMocks();
    // Default mock implementation
    const { useAllPlatforms, useAllStorefronts, useFilterOptions, useAllTags, usePools } =
      vi.mocked(await import('@/hooks'));
    usePools.mockReturnValue({
      data: mockPools,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof usePools>);
    useAllPlatforms.mockReturnValue({
      data: mockPlatforms,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useAllPlatforms>);
    useAllStorefronts.mockReturnValue({
      data: mockStorefronts,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useAllStorefronts>);
    useFilterOptions.mockReturnValue({
      data: mockFilterOptions,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useFilterOptions>);
    useAllTags.mockReturnValue({
      data: mockTags,
      isLoading: false,
      error: null,
    } as unknown as ReturnType<typeof useAllTags>);
  });

  describe('accessible names', () => {
    it('names the grid/list toggle and marks the current view as pressed', () => {
      render(<GameFilters {...defaultProps} viewMode="list" />);

      expect(screen.getByRole('button', { name: 'Grid view' })).toHaveAttribute(
        'aria-pressed',
        'false',
      );
      expect(screen.getByRole('button', { name: 'List view' })).toHaveAttribute(
        'aria-pressed',
        'true',
      );
    });

    it('names the sort-direction button after the current direction', () => {
      const { rerender } = render(<GameFilters {...defaultProps} sortOrder="asc" />);
      expect(screen.getByRole('button', { name: 'Sort order: ascending' })).toBeInTheDocument();

      rerender(<GameFilters {...defaultProps} sortOrder="desc" />);
      expect(screen.getByRole('button', { name: 'Sort order: descending' })).toBeInTheDocument();
    });

    it('names the sort, ownership and loved dropdowns', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      expect(screen.getByRole('combobox', { name: 'Sort by' })).toBeInTheDocument();

      await openFilters(user);
      for (const name of ['Ownership', 'Loved']) {
        expect(screen.getByRole('combobox', { name })).toBeInTheDocument();
      }
    });
  });

  describe('search input', () => {
    it('renders search input with placeholder', () => {
      render(<GameFilters {...defaultProps} />);

      const searchInput = screen.getByPlaceholderText('Search games...');
      expect(searchInput).toBeInTheDocument();
      expect(searchInput).toHaveAttribute('type', 'search');
    });

    it('displays current search value', () => {
      render(<GameFilters {...defaultProps} filters={{ search: 'Zelda' }} />);

      const searchInput = screen.getByPlaceholderText('Search games...');
      expect(searchInput).toHaveValue('Zelda');
    });

    it('calls onFiltersChange when search input changes', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);

      const searchInput = screen.getByPlaceholderText('Search games...');
      await user.clear(searchInput);
      await user.type(searchInput, 'M');

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: 'M',
      });
      expect(onFiltersChange).toHaveBeenCalled();
    });

    it('preserves other filters when search changes', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: '',
            status: [PlayStatus.COMPLETED],
            platforms: ['pc-windows'],
          }}
          onFiltersChange={onFiltersChange}
        />,
      );

      const searchInput = screen.getByPlaceholderText('Search games...');
      await user.type(searchInput, 'T');

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: 'T',
        status: [PlayStatus.COMPLETED],
        platforms: ['pc-windows'],
      });
    });
  });

  describe('status filter (multi-select)', () => {
    it('calls onFiltersChange when a status is selected', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const statusButton = screen.getByText('Play Status').closest('button')!;
      await user.click(statusButton);

      const completedLabel = screen.getByText('Completed');
      await user.click(completedLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        status: [PlayStatus.COMPLETED],
      });
    });

    it('adds a second status (OR-within-facet)', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', status: [PlayStatus.NOT_STARTED] }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      const statusButton = screen.getByText('Play Status (1)').closest('button')!;
      await user.click(statusButton);

      const shelvedLabel = screen.getByText('Shelved');
      await user.click(shelvedLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        status: [PlayStatus.NOT_STARTED, PlayStatus.SHELVED],
      });
    });

    it('deselecting the last status clears the facet to an empty array', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', status: [PlayStatus.COMPLETED] }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      const statusButton = screen.getByText('Play Status (1)').closest('button')!;
      await user.click(statusButton);

      // "Completed" shows as an active-filter chip too; click the option.
      const completedLabel = screen.getAllByText('Completed').find((el) => el.closest('label'))!;
      await user.click(completedLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        status: [],
      });
    });

    it('renders all PlayStatus options', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const statusButton = screen.getByText('Play Status').closest('button')!;
      await user.click(statusButton);

      expect(screen.getByText('Not Started')).toBeInTheDocument();
      expect(screen.getByText('In Progress')).toBeInTheDocument();
      expect(screen.getByText('Completed')).toBeInTheDocument();
      expect(screen.getByText('Mastered')).toBeInTheDocument();
      expect(screen.getByText('Dominated')).toBeInTheDocument();
      expect(screen.getByText('Shelved')).toBeInTheDocument();
      expect(screen.getByText('Dropped')).toBeInTheDocument();
      expect(screen.getByText('Replaying')).toBeInTheDocument();
    });

    it('preserves other filters when status changes', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: 'Test',
            platforms: ['pc-windows'],
          }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      const statusButton = screen.getByText('Play Status').closest('button')!;
      await user.click(statusButton);

      const completedLabel = screen.getByText('Completed');
      await user.click(completedLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: 'Test',
        platforms: ['pc-windows'],
        status: [PlayStatus.COMPLETED],
      });
    });
  });

  describe('platform filter (multi-select)', () => {
    it('renders platforms multi-select button', async () => {
      render(<GameFilters {...defaultProps} />);
      const user = userEvent.setup();
      await openFilters(user);

      // MultiSelectFilter button contains the label text "Platforms"
      // The button has role="combobox" so find by text
      expect(screen.getByText('Platforms')).toBeInTheDocument();
    });

    it('displays platforms from useAllPlatforms hook', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      // MultiSelectFilter shows checkboxes for each option
      expect(screen.getByText('PC')).toBeInTheDocument();
      expect(screen.getByText('PlayStation 5')).toBeInTheDocument();
      expect(screen.getByText('Xbox Series X')).toBeInTheDocument();
    });

    it('leaves out platforms that are off, but one that is selected', async () => {
      const user = userEvent.setup();
      const { useAllPlatforms } = vi.mocked(await import('@/hooks'));
      useAllPlatforms.mockReturnValue({
        data: mockPlatforms.map((p) => ({ ...p, enabled: p.name === 'pc' })),
      } as unknown as ReturnType<typeof useAllPlatforms>);
      render(
        <GameFilters {...defaultProps} filters={{ ...defaultProps.filters, platforms: ['ps5'] }} />,
      );
      await user.click(screen.getByRole('button', { name: /filters/i }));
      await user.click(screen.getByRole('combobox', { name: /platform/i }));

      expect(screen.getByRole('checkbox', { name: 'PC' })).toBeInTheDocument();
      expect(screen.getByRole('checkbox', { name: 'PlayStation 5' })).toBeChecked();
      expect(screen.queryByRole('checkbox', { name: 'Xbox Series X' })).not.toBeInTheDocument();
    });

    it('leaves out storefronts whose platforms are off, but one that is selected', async () => {
      const user = userEvent.setup();
      const { useAllPlatforms, useAllStorefronts } = vi.mocked(await import('@/hooks'));
      const stadia = { name: 'stadia-store', display_name: 'Stadia Store' };
      const ouya = { name: 'ouya-store', display_name: 'Ouya Store' };
      useAllStorefronts.mockReturnValue({
        data: [...mockStorefronts, stadia, ouya],
      } as unknown as ReturnType<typeof useAllStorefronts>);
      useAllPlatforms.mockReturnValue({
        data: [
          ...mockPlatforms,
          { name: 'google-stadia', display_name: 'S', enabled: false, storefronts: [stadia] },
          { name: 'ouya', display_name: 'O', enabled: false, storefronts: [ouya] },
        ],
      } as unknown as ReturnType<typeof useAllPlatforms>);
      render(
        <GameFilters
          {...defaultProps}
          filters={{ ...defaultProps.filters, storefronts: ['stadia-store'] }}
        />,
      );
      await user.click(screen.getByRole('button', { name: /filters/i }));
      await user.click(screen.getByRole('combobox', { name: /storefront/i }));

      expect(screen.getByRole('checkbox', { name: 'Steam' })).toBeInTheDocument();
      expect(screen.getByRole('checkbox', { name: 'Stadia Store' })).toBeChecked();
      expect(screen.queryByRole('checkbox', { name: 'Ouya Store' })).not.toBeInTheDocument();
    });

    it('handles empty platforms list (still shows Unknown option)', async () => {
      const { useAllPlatforms } = vi.mocked(await import('@/hooks'));
      useAllPlatforms.mockReturnValue({
        data: [],
        isLoading: false,
        error: null,
      } as unknown as ReturnType<typeof useAllPlatforms>);

      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      // Should still show "Unknown" option even when platform list is empty
      expect(screen.getByText('Unknown')).toBeInTheDocument();
    });

    it('handles undefined platforms (still shows Unknown option)', async () => {
      const { useAllPlatforms } = vi.mocked(await import('@/hooks'));
      useAllPlatforms.mockReturnValue({
        data: undefined,
        isLoading: false,
        error: null,
      } as unknown as ReturnType<typeof useAllPlatforms>);

      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      // Should still show "Unknown" option even when platform list is undefined
      expect(screen.getByText('Unknown')).toBeInTheDocument();
    });

    it('calls onFiltersChange when platform is selected', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      // Click on PlayStation 5 checkbox
      // It shows as an active-filter chip too; click the option.
      const ps5Label = screen.getAllByText('PlayStation 5').find((el) => el.closest('label'))!;
      await user.click(ps5Label);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        platforms: ['ps5'],
      });
    });

    it('calls onFiltersChange when platform is deselected', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: '',
            platforms: ['ps5'],
          }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms (1)').closest('button')!;
      await user.click(platformsButton);

      // Click on PlayStation 5 checkbox to deselect
      // It shows as an active-filter chip too; click the option.
      const ps5Label = screen.getAllByText('PlayStation 5').find((el) => el.closest('label'))!;
      await user.click(ps5Label);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        platforms: [],
      });
    });

    it('preserves other filters when platform changes', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: 'Test',
            status: [PlayStatus.IN_PROGRESS],
          }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      const pcLabel = screen.getByText('PC');
      await user.click(pcLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: 'Test',
        status: [PlayStatus.IN_PROGRESS],
        platforms: ['pc'],
      });
    });

    it('shows selected count in button label', async () => {
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: '',
            platforms: ['pc', 'ps5'],
          }}
        />,
      );
      const user = userEvent.setup();
      await openFilters(user);

      expect(screen.getByText('Platforms (2)')).toBeInTheDocument();
    });
  });

  describe('storefront filter (multi-select)', () => {
    it('renders storefronts multi-select button in expanded section', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      expect(screen.getByText('Storefronts')).toBeInTheDocument();
    });

    it('displays storefronts from useAllStorefronts hook', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const storefrontsButton = screen.getByText('Storefronts').closest('button')!;
      await user.click(storefrontsButton);

      expect(screen.getByText('Steam')).toBeInTheDocument();
      expect(screen.getByText('Epic Games Store')).toBeInTheDocument();
    });

    it('calls onFiltersChange when storefront is selected', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const storefrontsButton = screen.getByText('Storefronts').closest('button')!;
      await user.click(storefrontsButton);

      const steamLabel = screen.getByText('Steam');
      await user.click(steamLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        storefronts: ['steam'],
      });
    });
  });

  describe('genre filter (multi-select)', () => {
    it('renders genres multi-select button in expanded section', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      expect(screen.getByText('Genres')).toBeInTheDocument();
    });

    it('displays genres from useFilterOptions hook', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const genresButton = screen.getByText('Genres').closest('button')!;
      await user.click(genresButton);

      expect(screen.getByText('Action')).toBeInTheDocument();
      expect(screen.getByText('RPG')).toBeInTheDocument();
      expect(screen.getByText('Adventure')).toBeInTheDocument();
    });

    it('calls onFiltersChange when genre is selected', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const genresButton = screen.getByText('Genres').closest('button')!;
      await user.click(genresButton);

      const rpgLabel = screen.getByText('RPG');
      await user.click(rpgLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        genres: ['RPG'],
      });
    });
  });

  describe('tags filter (multi-select)', () => {
    it('renders tags multi-select button in expanded section', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      expect(screen.getByText('Tags')).toBeInTheDocument();
    });

    it('displays tags from useAllTags hook', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const tagsButton = screen.getByText('Tags').closest('button')!;
      await user.click(tagsButton);

      expect(screen.getByText('Favorite')).toBeInTheDocument();
      expect(screen.getByText('Backlog')).toBeInTheDocument();
    });

    it('calls onFiltersChange when tag is selected', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const tagsButton = screen.getByText('Tags').closest('button')!;
      await user.click(tagsButton);

      const favoriteLabel = screen.getByText('Favorite');
      await user.click(favoriteLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        tags: ['Favorite'],
      });
    });
  });

  describe('pools filter (multi-select)', () => {
    it('offers each pool and "Not in any pool", and selecting adds to the facet', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      await user.click(screen.getByText('Pools').closest('button')!);
      expect(screen.getByText('Up next')).toBeInTheDocument();
      await user.click(screen.getByText('Not in any pool'));

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        pools: ['none'],
      });
    });

    it("names an active pool's chip by the pool's name", () => {
      render(<GameFilters {...defaultProps} filters={{ search: '', pools: ['pool-2', 'none'] }} />);

      expect(
        screen.getByRole('button', { name: 'Remove filter: Co-op night' }),
      ).toBeInTheDocument();
      expect(
        screen.getByRole('button', { name: 'Remove filter: Not in any pool' }),
      ).toBeInTheDocument();
    });

    it('is hidden while the user has no pools', async () => {
      const { usePools } = vi.mocked(await import('@/hooks'));
      usePools.mockReturnValue({ data: [] } as unknown as ReturnType<typeof usePools>);
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      expect(screen.getByText('Tags')).toBeInTheDocument();
      expect(screen.queryByText('Pools')).not.toBeInTheDocument();
    });
  });

  describe('filters button', () => {
    it('reads "Filters" with no active filter', () => {
      render(<GameFilters {...defaultProps} />);

      expect(screen.getByRole('button', { name: 'Filters' })).toBeInTheDocument();
    });

    it('counts the active filters and shows one chip per value', () => {
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', storefronts: ['steam'], genres: ['RPG'] }}
        />,
      );

      expect(screen.getByRole('button', { name: 'Filters (2)' })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Remove filter: Steam' })).toBeInTheDocument();
      expect(screen.getByRole('button', { name: 'Remove filter: RPG' })).toBeInTheDocument();
    });

    it('opens every filter control in a sheet', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      expect(screen.queryByText('Storefronts')).not.toBeInTheDocument();

      await openFilters(user);

      for (const name of ['Play Status', 'Platforms', 'Storefronts', 'Genres', 'Game Modes']) {
        expect(screen.getByText(name)).toBeInTheDocument();
      }
      expect(screen.getByText('Themes')).toBeInTheDocument();
      expect(screen.getByText('Perspectives')).toBeInTheDocument();
      expect(screen.getByText('Tags')).toBeInTheDocument();
    });
  });

  describe('each game once (#2018)', () => {
    it('turns on showing each game once', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '' }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      const toggle = screen.getByRole('switch', { name: 'Show each game once' });
      expect(toggle).not.toBeChecked();
      await user.click(toggle);

      expect(onFiltersChange).toHaveBeenCalledWith({ search: '', onePerGame: true });
    });

    it('turns it off again', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', onePerGame: true }}
          onFiltersChange={onFiltersChange}
        />,
      );
      await openFilters(user);

      await user.click(screen.getByRole('switch', { name: 'Show each game once' }));

      expect(onFiltersChange).toHaveBeenCalledWith({ search: '', onePerGame: undefined });
    });
  });

  describe('active filter chips', () => {
    it('shows no chips and no "Clear all" when no filter is active', () => {
      render(<GameFilters {...defaultProps} filters={{ search: 'Test' }} />);

      expect(screen.queryByRole('button', { name: /^Remove filter/ })).not.toBeInTheDocument();
      expect(screen.queryByRole('button', { name: 'Clear all' })).not.toBeInTheDocument();
    });

    it('removes one value when its chip is removed', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', genres: ['RPG', 'Action'] }}
          onFiltersChange={onFiltersChange}
        />,
      );

      await user.click(screen.getByRole('button', { name: 'Remove filter: RPG' }));

      expect(onFiltersChange).toHaveBeenCalledWith({ search: '', genres: ['Action'] });
    });

    it('goes back to only games when the games and DLC chip is removed', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', kind: 'all' }}
          onFiltersChange={onFiltersChange}
        />,
      );

      await user.click(screen.getByRole('button', { name: 'Remove filter: Games and DLC' }));

      expect(onFiltersChange).toHaveBeenCalledWith({ search: '', kind: undefined });
    });

    it('turns showing each game once off when its chip is removed (#2018)', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', onePerGame: true }}
          onFiltersChange={onFiltersChange}
        />,
      );

      await user.click(screen.getByRole('button', { name: 'Remove filter: Each game once' }));

      expect(onFiltersChange).toHaveBeenCalledWith({ search: '', onePerGame: undefined });
    });

    it('shows the achievement filter as one chip, which clears it', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: '',
            achievements: { achievements_missing_min: 1, achievements_missing_max: 5 },
          }}
          onFiltersChange={onFiltersChange}
        />,
      );

      await user.click(
        screen.getByRole('button', { name: 'Remove filter: Achievements: Almost there' }),
      );

      expect(onFiltersChange).toHaveBeenCalledWith({ search: '', achievements: undefined });
    });

    it('marks an achievement range the server would refuse as not applied', () => {
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: '',
            achievements: { achievements_missing_min: 5, achievements_missing_max: 1 },
          }}
        />,
      );
      expect(
        screen.getByRole('button', {
          name: 'Remove filter: Achievements: 5–1 missing (not applied)',
        }),
      ).toBeInTheDocument();
    });

    it('sets the achievement filter from the Achievements section', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);

      await user.click(screen.getByRole('button', { name: 'Filters' }));
      await user.click(screen.getByRole('button', { name: '100%' }));

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        achievements: { achievements_missing_max: 0 },
      });
    });

    it('shows "Clear all" only with more than one chip', () => {
      const { rerender } = render(
        <GameFilters {...defaultProps} filters={{ search: '', genres: ['RPG'] }} />,
      );
      expect(screen.queryByRole('button', { name: 'Clear all' })).not.toBeInTheDocument();

      rerender(
        <GameFilters
          {...defaultProps}
          filters={{ search: '', status: [PlayStatus.IN_PROGRESS], platforms: ['pc'] }}
        />,
      );
      expect(screen.getByRole('button', { name: 'Clear all' })).toBeInTheDocument();
    });

    it('counts search text towards "Clear all" without making it a chip', () => {
      const { rerender } = render(<GameFilters {...defaultProps} filters={{ search: 'Zelda' }} />);
      expect(screen.queryByRole('button', { name: 'Clear all' })).not.toBeInTheDocument();

      rerender(<GameFilters {...defaultProps} filters={{ search: 'Zelda', genres: ['RPG'] }} />);
      expect(screen.getByRole('button', { name: 'Clear all' })).toBeInTheDocument();
      expect(screen.getAllByRole('button', { name: /^Remove filter/ })).toHaveLength(1);
      expect(screen.getByRole('button', { name: 'Filters (1)' })).toBeInTheDocument();
    });

    it('moves focus to "Filters" after "Clear all"', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} filters={{ search: 'Zelda', genres: ['RPG'] }} />);

      await user.click(screen.getByRole('button', { name: 'Clear all' }));

      await waitFor(() => expect(screen.getByRole('button', { name: /^Filters/ })).toHaveFocus());
    });

    it('calls onFiltersChange with cleared filters when clicked', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          filters={{
            search: 'Test',
            status: [PlayStatus.COMPLETED],
            platforms: ['pc'],
            storefronts: ['steam'],
            genres: ['RPG'],
            gameModes: ['Single player'],
            themes: ['Horror'],
            playerPerspectives: ['First person'],
            tags: ['Favorite'],
          }}
          onFiltersChange={onFiltersChange}
        />,
      );

      await user.click(screen.getByRole('button', { name: 'Clear all' }));

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        status: [],
        platforms: [],
        storefronts: [],
        genres: [],
        gameModes: [],
        themes: [],
        playerPerspectives: [],
        tags: [],
        pools: [],
      });
    });
  });

  describe('view mode toggle', () => {
    it('renders both grid and list view buttons', () => {
      render(<GameFilters {...defaultProps} />);

      expect(screen.getByTestId('grid-icon')).toBeInTheDocument();
      expect(screen.getByTestId('list-icon')).toBeInTheDocument();
    });

    it('highlights grid button when viewMode is grid', () => {
      render(<GameFilters {...defaultProps} viewMode="grid" />);

      // Grid button should have secondary variant (check for the button containing grid icon)
      const gridButton = screen.getByTestId('grid-icon').closest('button');
      expect(gridButton).toHaveClass('bg-secondary');
    });

    it('highlights list button when viewMode is list', () => {
      render(<GameFilters {...defaultProps} viewMode="list" />);

      // List button should have secondary variant
      const listButton = screen.getByTestId('list-icon').closest('button');
      expect(listButton).toHaveClass('bg-secondary');
    });

    it('calls onViewModeChange with "grid" when grid button is clicked', async () => {
      const user = userEvent.setup();
      const onViewModeChange = vi.fn();
      render(<GameFilters {...defaultProps} viewMode="list" onViewModeChange={onViewModeChange} />);

      const gridButton = screen.getByTestId('grid-icon').closest('button')!;
      await user.click(gridButton);

      expect(onViewModeChange).toHaveBeenCalledWith('grid');
    });

    it('calls onViewModeChange with "list" when list button is clicked', async () => {
      const user = userEvent.setup();
      const onViewModeChange = vi.fn();
      render(<GameFilters {...defaultProps} viewMode="grid" onViewModeChange={onViewModeChange} />);

      const listButton = screen.getByTestId('list-icon').closest('button')!;
      await user.click(listButton);

      expect(onViewModeChange).toHaveBeenCalledWith('list');
    });
  });

  describe('integration', () => {
    it('handles multiple filter changes in sequence', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      const { rerender } = render(
        <GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />,
      );

      // Change search
      const searchInput = screen.getByPlaceholderText('Search games...');
      await user.type(searchInput, 'T');
      expect(onFiltersChange).toHaveBeenLastCalledWith({ search: 'T' });
      await openFilters(user);

      // Rerender with updated search filter
      rerender(
        <GameFilters
          {...defaultProps}
          filters={{ search: 'T' }}
          onFiltersChange={onFiltersChange}
        />,
      );

      // Change status (now multi-select)
      vi.clearAllMocks();
      const statusButton = screen.getByText('Play Status').closest('button')!;
      await user.click(statusButton);
      const completedLabel = screen.getByText('Completed');
      await user.click(completedLabel);
      expect(onFiltersChange).toHaveBeenCalledWith({
        search: 'T',
        status: [PlayStatus.COMPLETED],
      });

      // Rerender with updated filters
      rerender(
        <GameFilters
          {...defaultProps}
          filters={{ search: 'T', status: [PlayStatus.COMPLETED] }}
          onFiltersChange={onFiltersChange}
        />,
      );

      // Change platform (now multi-select)
      vi.clearAllMocks();
      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);
      const pcLabel = screen.getByText('PC');
      await user.click(pcLabel);
      expect(onFiltersChange).toHaveBeenCalledWith({
        search: 'T',
        status: [PlayStatus.COMPLETED],
        platforms: ['pc'],
      });
    });

    it('maintains view mode independently from filters', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      const onViewModeChange = vi.fn();
      render(
        <GameFilters
          {...defaultProps}
          onFiltersChange={onFiltersChange}
          onViewModeChange={onViewModeChange}
        />,
      );

      // Change filter
      const searchInput = screen.getByPlaceholderText('Search games...');
      await user.type(searchInput, 'T');
      expect(onFiltersChange).toHaveBeenCalled();
      expect(onViewModeChange).not.toHaveBeenCalled();

      // Change view mode
      vi.clearAllMocks();
      const listButton = screen.getByTestId('list-icon').closest('button')!;
      await user.click(listButton);
      expect(onViewModeChange).toHaveBeenCalledWith('list');
      expect(onFiltersChange).not.toHaveBeenCalled();
    });
  });

  describe('unknown filter option', () => {
    it('includes Unknown option in platform filter', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      // Should include "Unknown" option
      expect(screen.getByText('Unknown')).toBeInTheDocument();
    });

    it('includes Unknown option in storefront filter', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const storefrontsButton = screen.getByText('Storefronts').closest('button')!;
      await user.click(storefrontsButton);

      // Should include "Unknown" option
      expect(screen.getByText('Unknown')).toBeInTheDocument();
    });

    it('sorts platform options alphabetically including Unknown', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      // Get all option labels (query the text-sm span to exclude icon fallback characters)
      const options = screen
        .getAllByRole('checkbox')
        // Only the open list's options, which sit in labels.
        .filter((checkbox) => checkbox.closest('label'))
        .map(
          (checkbox) => checkbox.closest('label')?.querySelector('span.text-sm')?.textContent || '',
        );

      // Verify options are sorted alphabetically
      // Expected order: PC, PlayStation 5, Unknown, Xbox Series X
      expect(options).toEqual(['PC', 'PlayStation 5', 'Unknown', 'Xbox Series X']);
    });

    it('sorts storefront options alphabetically including Unknown', async () => {
      const user = userEvent.setup();
      render(<GameFilters {...defaultProps} />);
      await openFilters(user);

      const storefrontsButton = screen.getByText('Storefronts').closest('button')!;
      await user.click(storefrontsButton);

      // Get all option labels (query the text-sm span to exclude icon fallback characters)
      const options = screen
        .getAllByRole('checkbox')
        // Only the open list's options, which sit in labels.
        .filter((checkbox) => checkbox.closest('label'))
        .map(
          (checkbox) => checkbox.closest('label')?.querySelector('span.text-sm')?.textContent || '',
        );

      // Verify options are sorted alphabetically
      // Expected order: Epic Games Store, Steam, Unknown
      expect(options).toEqual(['Epic Games Store', 'Steam', 'Unknown']);
    });

    it('can select Unknown platform filter', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const platformsButton = screen.getByText('Platforms').closest('button')!;
      await user.click(platformsButton);

      const unknownLabel = screen.getByText('Unknown');
      await user.click(unknownLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        platforms: ['unknown'],
      });
    });

    it('can select Unknown storefront filter', async () => {
      const user = userEvent.setup();
      const onFiltersChange = vi.fn();
      render(<GameFilters {...defaultProps} onFiltersChange={onFiltersChange} />);
      await openFilters(user);

      const storefrontsButton = screen.getByText('Storefronts').closest('button')!;
      await user.click(storefrontsButton);

      const unknownLabel = screen.getByText('Unknown');
      await user.click(unknownLabel);

      expect(onFiltersChange).toHaveBeenCalledWith({
        search: '',
        storefronts: ['unknown'],
      });
    });
  });

  describe('sort controls', () => {
    it('renders sort direction toggle button', () => {
      render(<GameFilters {...defaultProps} />);

      expect(screen.getByTitle('Ascending')).toBeInTheDocument();
    });

    it('shows descending title when sortOrder is desc', () => {
      render(<GameFilters {...defaultProps} sortOrder="desc" />);

      expect(screen.getByTitle('Descending')).toBeInTheDocument();
    });

    it('calls onSortByChange when sort option is selected', async () => {
      const user = userEvent.setup();
      const onSortByChange = vi.fn();
      render(<GameFilters {...defaultProps} onSortByChange={onSortByChange} />);

      // Find the sort select by its current value "Title"
      const sortSelect = screen.getByText('Title').closest('button')!;
      await user.click(sortSelect);

      const dateAddedOption = screen.getByRole('option', { name: 'Date Added' });
      await user.click(dateAddedOption);

      expect(onSortByChange).toHaveBeenCalledWith('created_at');
    });

    it('calls onSortOrderToggle when direction button is clicked', async () => {
      const user = userEvent.setup();
      const onSortOrderToggle = vi.fn();
      render(<GameFilters {...defaultProps} onSortOrderToggle={onSortOrderToggle} />);

      await user.click(screen.getByTitle('Ascending'));
      expect(onSortOrderToggle).toHaveBeenCalled();
    });

    it('shows alphabetical icon for title sort', () => {
      render(<GameFilters {...defaultProps} sortBy="title" sortOrder="asc" />);

      expect(screen.getByTestId('arrow-down-az-icon')).toBeInTheDocument();
    });

    it('shows arrow icon for non-title sort', () => {
      render(<GameFilters {...defaultProps} sortBy="created_at" sortOrder="asc" />);

      expect(screen.getByTestId('arrow-up-icon')).toBeInTheDocument();
    });
  });
});
