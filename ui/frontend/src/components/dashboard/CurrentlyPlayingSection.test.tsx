import { describe, it, expect, vi } from 'vitest';
import { render, screen } from '@testing-library/react';
import { CurrentlyPlayingSection } from './CurrentlyPlayingSection';
import * as useGamesHook from '@/hooks/use-games';
import { PlayStatus, OwnershipStatus } from '@/types';
import type { UserGame, UserGameId, GameId } from '@/types';

// Mock the useActiveGames hook
vi.mock('@/hooks/use-games', async () => {
  const actual = await vi.importActual('@/hooks/use-games');
  return {
    ...actual,
    useActiveGames: vi.fn(),
  };
});

const createMockGame = (overrides: Partial<UserGame> = {}): UserGame => ({
  id: 'game-1' as UserGameId,
  game: {
    id: 1 as GameId,
    title: 'Test Game',
    description: 'Test description',
    cover_art_url: '/storage/covers/test-game.jpg',
    rating_average: 8.5,
    rating_count: 100,
    created_at: '2024-01-01T00:00:00Z',
    updated_at: '2024-01-01T00:00:00Z',
  },
  play_status: PlayStatus.IN_PROGRESS,
  hours_played: 10,
  is_loved: false,
  is_wishlisted: false,
  platforms: [
    {
      id: 'ugp-1',
      platform: 'pc',
      platform_details: {
        name: 'pc',
        display_name: 'PC',
        icon_url: '',
        is_active: true,
        source: 'official',
        default_storefront: 'steam',
        storefronts: [],
        created_at: '2024-01-01T00:00:00Z',
        updated_at: '2024-01-01T00:00:00Z',
      },
      is_available: true,
      hours_played: 10,
      ownership_status: OwnershipStatus.OWNED,
      created_at: '2024-01-01T00:00:00Z',
    },
  ],
  created_at: '2024-01-01T00:00:00Z',
  updated_at: '2024-01-01T00:00:00Z',
  ...overrides,
});

describe('CurrentlyPlayingSection', () => {
  const mockUseActiveGames = useGamesHook.useActiveGames as ReturnType<typeof vi.fn>;

  describe('Rendering conditions', () => {
    it('does not render when no active games exist', () => {
      mockUseActiveGames.mockReturnValue({
        data: { items: [], total: 0, page: 1, perPage: 50, pages: 0 },
        isLoading: false,
        isError: false,
        error: null,
      });

      const { container } = render(<CurrentlyPlayingSection />);
      expect(container.firstChild).toBeNull();
    });

    it('does not render while loading', () => {
      mockUseActiveGames.mockReturnValue({
        data: undefined,
        isLoading: true,
        isError: false,
        error: null,
      });

      const { container } = render(<CurrentlyPlayingSection />);
      expect(container.firstChild).toBeNull();
    });

    it('renders section header when active games exist', () => {
      const mockGame = createMockGame();
      mockUseActiveGames.mockReturnValue({
        data: { items: [mockGame], total: 1, page: 1, perPage: 50, pages: 1 },
        isLoading: false,
        isError: false,
        error: null,
      });

      render(<CurrentlyPlayingSection />);
      expect(screen.getByText('Currently Playing')).toBeInTheDocument();
    });
  });

  describe('Shelf', () => {
    const activeGames = (items: UserGame[]) => ({
      data: { items, total: items.length, page: 1, perPage: 50, pages: 1 },
      isLoading: false,
      isError: false,
      error: null,
    });

    it('renders the section title as an h2', () => {
      mockUseActiveGames.mockReturnValue(activeGames([createMockGame()]));

      render(<CurrentlyPlayingSection />);
      expect(
        screen.getByRole('heading', { level: 2, name: 'Currently Playing' }),
      ).toBeInTheDocument();
    });

    it('renders one cover tile per active game, in one list', () => {
      const game1 = createMockGame({
        id: 'game-1' as UserGameId,
        game: { ...createMockGame().game, id: 1 as GameId, title: 'Game One' },
      });
      const game2 = createMockGame({
        id: 'game-2' as UserGameId,
        game: { ...createMockGame().game, id: 2 as GameId, title: 'Game Two' },
      });
      mockUseActiveGames.mockReturnValue(activeGames([game1, game2]));

      render(<CurrentlyPlayingSection />);
      expect(screen.getAllByRole('listitem')).toHaveLength(2);
      expect(screen.getByRole('link', { name: 'Game One' })).toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'Game Two' })).toBeInTheDocument();
    });

    it('shows each game with its play status', () => {
      mockUseActiveGames.mockReturnValue(activeGames([createMockGame()]));

      render(<CurrentlyPlayingSection />);
      expect(screen.getByText('In Progress')).toBeInTheDocument();
    });

    it('opens the game through a real link to its detail page', () => {
      const mockGame = createMockGame({ id: 'test-game-id-123' as UserGameId });
      mockUseActiveGames.mockReturnValue(activeGames([mockGame]));

      render(<CurrentlyPlayingSection />);
      const link = screen.getByRole('link', { name: 'Test Game' });
      expect(link).toHaveAttribute('href', '/games/test-game-id-123');
    });

    it('renders the no-cover tile when the game has no cover art', () => {
      const mockGame = createMockGame({
        game: { ...createMockGame().game, cover_art_url: undefined },
      });
      mockUseActiveGames.mockReturnValue(activeGames([mockGame]));

      render(<CurrentlyPlayingSection />);
      expect(screen.queryByRole('img')).not.toBeInTheDocument();
      expect(screen.getByRole('link', { name: 'Test Game' })).toBeInTheDocument();
    });
  });
});
