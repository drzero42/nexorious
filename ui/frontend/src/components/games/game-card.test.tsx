import { describe, it, expect, vi, beforeEach } from 'vitest';
import { render, screen } from '@/test/test-utils';
import userEvent from '@testing-library/user-event';
import { GameCard } from './game-card';
import { clearGameReturn, getGameReturn } from '@/lib/game-return';
import { PlayStatus, OwnershipStatus } from '@/types';
import type { UserGame, GameId, UserGameId } from '@/types';

// Render router links as plain anchors with their params filled in.
vi.mock('@tanstack/react-router', async (importOriginal) => {
  const actual = await importOriginal<typeof import('@tanstack/react-router')>();
  return {
    ...actual,
    Link: ({
      children,
      to,
      params,
      ...props
    }: {
      children: React.ReactNode;
      to: string;
      params?: Record<string, string>;
      [key: string]: unknown;
    }) => (
      <a
        href={Object.entries(params ?? {}).reduce((p, [k, v]) => p.replace(`$${k}`, v), to)}
        {...(props as React.AnchorHTMLAttributes<HTMLAnchorElement>)}
      >
        {children}
      </a>
    ),
  };
});

// Mock the env config
vi.mock('@/lib/env', () => ({
  config: {
    staticUrl: 'http://localhost:8000',
  },
}));

const createMockGame = (overrides: Partial<UserGame> = {}): UserGame => ({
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
      acquired_date: '2024-01-15',
      created_at: '2024-01-01T00:00:00Z',
    },
  ],
  tags: [],
  created_at: '2024-01-01T00:00:00Z',
  updated_at: '2024-01-01T00:00:00Z',
  ...overrides,
});

describe('GameCard', () => {
  beforeEach(() => {
    vi.clearAllMocks();
  });

  describe('rendering', () => {
    it('renders game title', () => {
      const game = createMockGame();
      render(<GameCard game={game} />);

      expect(screen.getByText('Test Game')).toBeInTheDocument();
    });

    it('renders "Unknown Game" when game title is not available', () => {
      const game = createMockGame({
        game: undefined as unknown as UserGame['game'],
      });
      render(<GameCard game={game} />);

      expect(screen.getByRole('link', { name: 'Unknown Game' })).toBeInTheDocument();
    });

    it('renders cover image when cover_art_url is provided', () => {
      const game = createMockGame();
      render(<GameCard game={game} />);

      const img = screen.getByRole('img', { name: 'Test Game' });
      expect(img).toBeInTheDocument();
      expect(img).toHaveAttribute('src', 'http://localhost:8000/covers/test.jpg');
    });

    it('renders absolute cover URL without prepending staticUrl', () => {
      const game = createMockGame({
        game: {
          ...createMockGame().game,
          cover_art_url: 'https://example.com/cover.jpg',
        },
      });
      render(<GameCard game={game} />);

      const img = screen.getByRole('img', { name: 'Test Game' });
      expect(img).toHaveAttribute('src', 'https://example.com/cover.jpg');
    });

    it('renders the title on a night tile when cover_art_url is not provided', () => {
      const game = createMockGame({
        game: {
          ...createMockGame().game,
          cover_art_url: undefined,
        },
      });
      render(<GameCard game={game} />);

      // Once on the tile (decorative), once as the link.
      expect(screen.queryByRole('img')).not.toBeInTheDocument();
      expect(screen.getAllByText('Test Game')).toHaveLength(2);
      expect(screen.getByRole('link', { name: 'Test Game' })).toBeInTheDocument();
    });

    it('renders platform icon', () => {
      const game = createMockGame({
        platforms: [
          {
            id: 'ugp-1',
            platform: 'pc',
            platform_details: {
              name: 'pc',
              display_name: 'PC',
              icon_url: '/logos/platforms/pc/pc-icon-light.svg',
            },
            is_available: true,
            hours_played: 10,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
          },
        ],
      });
      render(<GameCard game={game} />);

      // Card view shows icons with tooltips
      expect(screen.getByAltText('PC')).toBeInTheDocument();
    });

    it('renders multiple platform icons', () => {
      const game = createMockGame({
        platforms: [
          {
            id: 'ugp-1',
            platform: 'pc',
            platform_details: {
              name: 'pc',
              display_name: 'PC',
              icon_url: '/logos/platforms/pc/pc-icon-light.svg',
            },
            is_available: true,
            hours_played: 5,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
          },
          {
            id: 'ugp-2',
            platform: 'ps5',
            platform_details: {
              name: 'ps5',
              display_name: 'PlayStation 5',
              icon_url: '/logos/platforms/ps5/ps5-icon-light.svg',
            },
            is_available: true,
            hours_played: 5,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
          },
        ],
      });
      render(<GameCard game={game} />);

      // Card view shows icons with tooltips, verify icons are rendered
      const pcIcon = screen.getByAltText('PC');
      const ps5Icon = screen.getByAltText('PlayStation 5');
      expect(pcIcon).toBeInTheDocument();
      expect(ps5Icon).toBeInTheDocument();
    });

    it('does not render platform section when no platforms', () => {
      const game = createMockGame({ platforms: [] });
      render(<GameCard game={game} />);

      // Should not find any platform text
      expect(screen.queryByText('PC')).not.toBeInTheDocument();
    });

    it('renders hours played', () => {
      const game = createMockGame({ hours_played: 25 });
      render(<GameCard game={game} />);

      expect(screen.getByText('25h')).toBeInTheDocument();
    });

    it('renders 0h when hours_played is undefined', () => {
      const game = createMockGame({ hours_played: undefined as unknown as number });
      render(<GameCard game={game} />);

      expect(screen.getByText('0h')).toBeInTheDocument();
    });
  });

  describe('personal rating', () => {
    it('renders personal rating when provided', () => {
      const game = createMockGame({ personal_rating: 4 });
      render(<GameCard game={game} />);

      expect(screen.getByText('4')).toBeInTheDocument();
    });

    it('renders empty star when personal_rating is null', () => {
      const game = createMockGame({ personal_rating: null });
      render(<GameCard game={game} />);

      // The glyph is decorative; screen readers get "Not rated" instead.
      expect(screen.getByText('☆')).toHaveAttribute('aria-hidden', 'true');
      expect(screen.getByText('Not rated')).toHaveClass('sr-only');
    });

    it('renders empty star when personal_rating is undefined', () => {
      const game = createMockGame({ personal_rating: undefined });
      render(<GameCard game={game} />);

      // The glyph is decorative; screen readers get "Not rated" instead.
      expect(screen.getByText('☆')).toHaveAttribute('aria-hidden', 'true');
      expect(screen.getByText('Not rated')).toHaveClass('sr-only');
    });
  });

  describe('DLC badge (#2017)', () => {
    it.each([
      [1, 'DLC'],
      [2, 'Expansion'],
    ])('marks IGDB type %i as %s', (type, label) => {
      const base = createMockGame();
      render(<GameCard game={{ ...base, game: { ...base.game, igdb_game_type: type } }} />);
      expect(screen.getByText(label)).toBeInTheDocument();
    });

    it('marks a wishlisted DLC on the wishlist, where the wishlist badge is hidden', () => {
      const base = createMockGame({ is_wishlisted: true });
      render(
        <GameCard
          game={{ ...base, game: { ...base.game, igdb_game_type: 1 } }}
          hideWishlistBadge
        />,
      );
      expect(screen.getByText('DLC')).toBeInTheDocument();
    });

    it.each([0, 6, null])('does not mark IGDB type %s', (type) => {
      const base = createMockGame();
      render(<GameCard game={{ ...base, game: { ...base.game, igdb_game_type: type } }} />);
      expect(screen.queryByText('DLC')).not.toBeInTheDocument();
      expect(screen.queryByText('Expansion')).not.toBeInTheDocument();
    });
  });

  describe('versions marker (#2018)', () => {
    it('says how many versions of the game the user owns', () => {
      render(<GameCard game={{ ...createMockGame(), versions_owned: 3 }} />);
      expect(screen.getByLabelText('You own 3 versions of this game')).toHaveTextContent('3');
    });

    it.each([1, undefined])('is not shown for %s version', (count) => {
      render(<GameCard game={{ ...createMockGame(), versions_owned: count }} />);
      expect(screen.queryByLabelText(/versions of this game/)).not.toBeInTheDocument();
    });
  });

  describe('play status badge', () => {
    const statusTestCases: Array<{ status: PlayStatus; label: string }> = [
      { status: PlayStatus.NOT_STARTED, label: 'Not Started' },
      { status: PlayStatus.IN_PROGRESS, label: 'In Progress' },
      { status: PlayStatus.COMPLETED, label: 'Completed' },
      { status: PlayStatus.MASTERED, label: 'Mastered' },
      { status: PlayStatus.DOMINATED, label: 'Dominated' },
      { status: PlayStatus.SHELVED, label: 'Shelved' },
      { status: PlayStatus.DROPPED, label: 'Dropped' },
      { status: PlayStatus.REPLAY, label: 'Replaying' },
    ];

    it.each(statusTestCases)('renders "$label" badge for $status status', ({ status, label }) => {
      const game = createMockGame({ play_status: status });
      render(<GameCard game={game} />);

      expect(screen.getByText(label)).toBeInTheDocument();
    });

    it('does not render play-status badge when is_wishlisted is true', () => {
      const game = createMockGame({
        is_wishlisted: true,
        play_status: PlayStatus.NOT_STARTED,
      });
      render(<GameCard game={game} />);

      expect(screen.queryByText('Not Started')).not.toBeInTheDocument();
    });
  });

  describe('wishlist badge', () => {
    it('renders "Wishlisted" badge for a wishlisted game by default', () => {
      const game = createMockGame({ is_wishlisted: true });
      render(<GameCard game={game} />);

      expect(screen.getByText('Wishlisted')).toBeInTheDocument();
    });

    it('hides the "Wishlisted" badge when hideWishlistBadge is set', () => {
      const game = createMockGame({ is_wishlisted: true });
      render(<GameCard game={game} hideWishlistBadge />);

      expect(screen.queryByText('Wishlisted')).not.toBeInTheDocument();
    });

    it('does not render a "Wishlisted" badge for a non-wishlisted game', () => {
      const game = createMockGame({ is_wishlisted: false });
      render(<GameCard game={game} />);

      expect(screen.queryByText('Wishlisted')).not.toBeInTheDocument();
    });
  });

  describe('loved indicator', () => {
    it('renders loved indicator when is_loved is true', () => {
      const game = createMockGame({ is_loved: true });
      render(<GameCard game={game} />);

      // Heart symbol
      expect(screen.getByText('♥')).toBeInTheDocument();
    });

    it('does not render loved indicator when is_loved is false', () => {
      const game = createMockGame({ is_loved: false });
      render(<GameCard game={game} />);

      expect(screen.queryByText('♥')).not.toBeInTheDocument();
    });
  });

  describe('selection', () => {
    it('renders checkbox when onSelect is provided', () => {
      const game = createMockGame();
      const onSelect = vi.fn();
      render(<GameCard game={game} onSelect={onSelect} />);

      expect(screen.getByRole('checkbox')).toBeInTheDocument();
    });

    it('does not render checkbox when onSelect is not provided', () => {
      const game = createMockGame();
      render(<GameCard game={game} />);

      expect(screen.queryByRole('checkbox')).not.toBeInTheDocument();
    });

    it('checkbox reflects selected state', () => {
      const game = createMockGame();
      const onSelect = vi.fn();
      render(<GameCard game={game} selected={true} onSelect={onSelect} />);

      expect(screen.getByRole('checkbox')).toBeChecked();
    });

    it('checkbox reflects unselected state', () => {
      const game = createMockGame();
      const onSelect = vi.fn();
      render(<GameCard game={game} selected={false} onSelect={onSelect} />);

      expect(screen.getByRole('checkbox')).not.toBeChecked();
    });

    it('calls onSelect with game id when checkbox is clicked', async () => {
      const user = userEvent.setup();
      const game = createMockGame();
      const onSelect = vi.fn();
      render(<GameCard game={game} onSelect={onSelect} />);

      await user.click(screen.getByRole('checkbox'));

      expect(onSelect).toHaveBeenCalledWith('f47ac10b-58cc-4372-a567-0e02b2c3d479');
    });

    it("names the checkbox after the game's title", () => {
      render(<GameCard game={createMockGame()} onSelect={vi.fn()} />);

      expect(screen.getByRole('checkbox', { name: 'Select Test Game' })).toBeInTheDocument();
    });

    it('keeps the checkbox outside the link, so ticking it never opens the game', async () => {
      const user = userEvent.setup();
      clearGameReturn();
      const onSelect = vi.fn();
      render(
        <GameCard
          game={createMockGame()}
          onSelect={onSelect}
          gameReturn={{ to: '/wishlist', label: 'wishlist' }}
        />,
      );

      const checkbox = screen.getByRole('checkbox');
      expect(screen.getByRole('link', { name: 'Test Game' })).not.toContainElement(checkbox);
      await user.click(checkbox);

      expect(onSelect).toHaveBeenCalled();
      expect(getGameReturn().to).toBe('/games');
    });

    it('applies ring style when selected', () => {
      const game = createMockGame();
      const onSelect = vi.fn();
      const { container } = render(<GameCard game={game} selected={true} onSelect={onSelect} />);

      const card = container.querySelector('.ring-2');
      expect(card).toBeInTheDocument();
    });
  });

  describe('opening the game', () => {
    it("links to the game's page, named by its title", () => {
      render(<GameCard game={createMockGame()} />);

      expect(screen.getByRole('link', { name: 'Test Game' })).toHaveAttribute(
        'href',
        '/games/f47ac10b-58cc-4372-a567-0e02b2c3d479',
      );
    });

    it('records where the game was opened from when the link is followed', async () => {
      const user = userEvent.setup();
      clearGameReturn();
      render(
        <GameCard game={createMockGame()} gameReturn={{ to: '/wishlist', label: 'wishlist' }} />,
      );

      await user.click(screen.getByRole('link', { name: 'Test Game' }));

      expect(getGameReturn()).toEqual({ to: '/wishlist', label: 'wishlist' });
    });

    it('keeps the action row outside the link', () => {
      render(<GameCard game={createMockGame()} actionsSlot={<button>Promote</button>} />);

      expect(screen.getByRole('link', { name: 'Test Game' })).not.toContainElement(
        screen.getByRole('button', { name: 'Promote' }),
      );
    });

    it('renders no link as a preview (the drag overlay)', () => {
      render(<GameCard game={createMockGame()} preview />);

      expect(screen.queryByRole('link')).not.toBeInTheDocument();
    });
  });

  describe('edge cases', () => {
    it('handles game with null game object gracefully', () => {
      const game = createMockGame({
        game: null as unknown as UserGame['game'],
      });

      // Should not throw
      expect(() => render(<GameCard game={game} />)).not.toThrow();
    });

    it('renders fallback initial when icon_url is not available', () => {
      const game = createMockGame({
        platforms: [
          {
            id: 'ugp-1',
            platform: 'xbox',
            platform_details: {
              name: 'xbox',
              display_name: 'Xbox',
            },
            is_available: true,
            hours_played: 10,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
          },
        ],
      });
      render(<GameCard game={game} />);

      // Fallback shows first letter of display_name
      expect(screen.getByText('X')).toBeInTheDocument();
    });

    it('filters out platforms with no platform_details', () => {
      const game = createMockGame({
        platforms: [
          {
            id: 'ugp-1',
            platform: 'pc',
            platform_details: {
              name: 'pc',
              display_name: 'PC',
              icon_url: '/logos/platforms/pc/pc-icon-light.svg',
            },
            is_available: true,
            hours_played: 10,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
          },
          {
            id: 'ugp-2',
            platform: undefined,
            platform_details: undefined,
            is_available: true,
            hours_played: 0,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
          },
        ],
      });
      render(<GameCard game={game} />);

      // Should only show PC icon, not crash or show empty string
      expect(screen.getByAltText('PC')).toBeInTheDocument();
    });
  });

  describe('achievement badge', () => {
    it("shows the game's Achievement progress from the server", () => {
      // The server picks the best Copy; the card shows what it says, not
      // what the Copies alone would give.
      const game = createMockGame({
        achievement_progress: { unlocked: 5, total: 10 },
        platforms: [
          {
            id: 'ugp-1',
            platform: 'pc',
            is_available: true,
            hours_played: 0,
            ownership_status: OwnershipStatus.OWNED,
            created_at: '2024-01-01T00:00:00Z',
            achievements_unlocked: 25,
            achievements_total: 50,
          },
        ],
      });
      render(<GameCard game={game} />);
      expect(screen.getByText('5/10')).toBeInTheDocument();
      expect(screen.queryByText('25/50')).not.toBeInTheDocument();
    });

    it('makes 100% stand out, and nothing below it', () => {
      const { rerender } = render(
        <GameCard game={createMockGame({ achievement_progress: { unlocked: 200, total: 200 } })} />,
      );
      expect(screen.getByText('200/200').parentElement).toHaveClass('text-success', 'font-medium');

      rerender(
        <GameCard game={createMockGame({ achievement_progress: { unlocked: 199, total: 200 } })} />,
      );
      expect(screen.getByText('199/200').parentElement).not.toHaveClass('text-success');
      expect(screen.getByText('199/200').parentElement).not.toHaveClass('font-medium');
    });

    it('tells screen readers the count is achievements', () => {
      render(
        <GameCard game={createMockGame({ achievement_progress: { unlocked: 5, total: 10 } })} />,
      );
      expect(screen.getByText('5/10')).toHaveAttribute('aria-hidden', 'true');
      expect(screen.getByText('5 of 10 achievements')).toHaveClass('sr-only');
    });

    it('hides the achievement badge when the game has no Achievement progress', () => {
      const game = createMockGame({ achievement_progress: null });
      render(<GameCard game={game} />);
      expect(screen.queryByText(/^\d+\/\d+$/)).not.toBeInTheDocument();
    });
  });

  describe('time to beat display', () => {
    it('renders TTB row when main value is present', () => {
      const game = createMockGame({
        game: {
          ...createMockGame().game,
          howlongtobeat_main: 10,
          howlongtobeat_extra: 20,
          howlongtobeat_completionist: 30,
        },
      });
      render(<GameCard game={game} />);

      expect(screen.getByText('10h / 20h / 30h')).toBeInTheDocument();
    });

    it('renders em-dash for null TTB values', () => {
      const game = createMockGame({
        game: {
          ...createMockGame().game,
          howlongtobeat_main: 10,
          howlongtobeat_extra: null as unknown as number,
          howlongtobeat_completionist: null as unknown as number,
        },
      });
      render(<GameCard game={game} />);

      expect(screen.getByText('10h / — / —')).toBeInTheDocument();
    });

    it('does not render TTB row when all values are null', () => {
      const game = createMockGame({
        game: {
          ...createMockGame().game,
          howlongtobeat_main: undefined,
          howlongtobeat_extra: undefined,
          howlongtobeat_completionist: undefined,
        },
      });
      render(<GameCard game={game} />);

      expect(screen.queryByText(/h \//)).not.toBeInTheDocument();
    });
  });

  describe('pools', () => {
    const inPools = createMockGame({
      pools: [
        { id: 'pool-1', name: 'Backlog', color: null, queue_position: 1 },
        { id: 'pool-2', name: 'Co-op', color: '#ff0000', queue_position: 3 },
        { id: 'pool-3', name: 'RPGs', color: null, queue_position: null },
      ],
    });

    it('shows no pool icon for a game in no pool', () => {
      render(<GameCard game={createMockGame({ pools: [] })} />);
      expect(screen.queryByRole('button', { name: /pools?/i })).not.toBeInTheDocument();
    });

    it("opens the game's pools, in order, with its place in each, without opening the game", async () => {
      const user = userEvent.setup();
      clearGameReturn();
      render(
        <GameCard
          game={inPools}
          gameReturn={{ to: '/games', search: { q: 'opened' }, label: 'games' }}
        />,
      );

      await user.click(screen.getByRole('button', { name: 'In 3 pools' }));

      const items = screen.getAllByRole('listitem');
      expect(items.map((li) => li.textContent)).toEqual([
        'BacklogPlay Next',
        'Co-opQueue #3',
        'RPGsCandidate',
      ]);
      expect(screen.getByRole('link', { name: 'Co-op' })).toHaveAttribute('href', '/pools/pool-2');
      // The click opened the popover, not the game.
      expect(getGameReturn().search).not.toEqual({ q: 'opened' });
    });

    it('shows the same list when the pointer hovers the icon', async () => {
      const user = userEvent.setup();
      render(<GameCard game={inPools} />);

      await user.hover(screen.getByRole('button', { name: 'In 3 pools' }));

      expect(await screen.findByRole('link', { name: 'Backlog' })).toHaveAttribute(
        'href',
        '/pools/pool-1',
      );
    });

    it('hides the pool icon when asked (the pool page and the dashboard)', () => {
      render(<GameCard game={inPools} hidePools />);
      expect(screen.queryByRole('button', { name: 'In 3 pools' })).not.toBeInTheDocument();
    });
  });
});
