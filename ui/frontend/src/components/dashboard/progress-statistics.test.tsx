import { describe, it, expect } from 'vitest';
import { render, screen } from '@/test/test-utils';
import { PlayStatus, OwnershipStatus } from '@/types';
import { ProgressStatistics } from './progress-statistics';
import { statusTokens } from '@/lib/play-status';

const createMockStats = (overrides = {}) => ({
  totalGames: 100,
  completionStats: {
    [PlayStatus.NOT_STARTED]: 30,
    [PlayStatus.IN_PROGRESS]: 15,
    [PlayStatus.COMPLETED]: 25,
    [PlayStatus.MASTERED]: 10,
    [PlayStatus.DOMINATED]: 5,
    [PlayStatus.SHELVED]: 8,
    [PlayStatus.DROPPED]: 5,
    [PlayStatus.NOT_INTERESTED]: 0,
    [PlayStatus.REPLAY]: 2,
  },
  ownershipStats: {
    [OwnershipStatus.OWNED]: 80,
    [OwnershipStatus.SUBSCRIPTION]: 20,
  },
  platformStats: {
    PC: 60,
    PlayStation: 30,
    Nintendo: 10,
  },
  genreStats: {
    RPG: 35,
    Action: 25,
    Adventure: 20,
    Puzzle: 10,
    Strategy: 10,
  },
  pileOfShame: 30,
  completionRate: 40,
  averageRating: 4.2,
  totalHoursPlayed: 1500,
  ...overrides,
});

describe('ProgressStatistics', () => {
  describe('Figures', () => {
    it('displays total games count', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      expect(screen.getByText('Total Games')).toBeInTheDocument();
      expect(screen.getByText('100')).toBeInTheDocument();
    });

    it('displays completion rate', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      expect(screen.getByText('Completion Rate')).toBeInTheDocument();
      expect(screen.getByText('40.0%')).toBeInTheDocument();
    });

    it('displays total hours', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      expect(screen.getByText('Total Hours')).toBeInTheDocument();
      // toLocaleString may format differently in test environment
      expect(screen.getAllByText(/1[,.]?500/).length).toBeGreaterThanOrEqual(1);
    });

    it('displays active games count (in_progress + replay)', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      expect(screen.getByText('Active Games')).toBeInTheDocument();
      // 15 in_progress + 2 replay = 17
      expect(screen.getByText('17')).toBeInTheDocument();
    });

    it('displays pile of shame as a figure', () => {
      render(<ProgressStatistics stats={createMockStats({ pileOfShame: 42 })} />);

      expect(screen.getByText('Pile of Shame')).toBeInTheDocument();
      expect(screen.getByText('42')).toBeInTheDocument();
    });

    it('pairs each figure with its label', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      const term = screen.getByText('Total Games');
      expect(term.tagName).toBe('DT');
      expect(term.parentElement).toHaveTextContent('100');
    });
  });

  describe('Status breakdown', () => {
    it('names every status with its count in the bar', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      const bar = screen.getByRole('img', { name: /^Games by status:/ });
      const name = bar.getAttribute('aria-label');
      expect(name).toContain('Not Started 30');
      expect(name).toContain('In Progress 15');
      expect(name).toContain('Completed 25');
      expect(name).toContain('Mastered 10');
      expect(name).toContain('Dominated 5');
      expect(name).toContain('Shelved 8');
      expect(name).toContain('Dropped 5');
      expect(name).toContain('Replaying 2');
    });

    it('draws one segment per status with games', () => {
      const stats = createMockStats({
        completionStats: {
          [PlayStatus.IN_PROGRESS]: 5,
          [PlayStatus.COMPLETED]: 3,
        } as Record<PlayStatus, number>,
      });
      render(<ProgressStatistics stats={stats} />);

      const bar = screen.getByRole('img', { name: /^Games by status:/ });
      expect(bar.children).toHaveLength(2);
      expect((bar.children[0] as HTMLElement).style.backgroundColor).toBe(
        'var(--status-in-progress)',
      );
    });

    it('lists every status in the legend with its count and share', () => {
      render(<ProgressStatistics stats={createMockStats()} />);

      expect(screen.getByText('30 games, 30.0%')).toBeInTheDocument(); // not_started
      expect(screen.getByText('25 games, 25.0%')).toBeInTheDocument(); // completed
      expect(screen.getByText('2 games, 2.0%')).toBeInTheDocument(); // replay
      expect(screen.getAllByRole('listitem')).toHaveLength(Object.values(PlayStatus).length);
    });

    it('has a colour token for every play status', () => {
      Object.values(PlayStatus).forEach((status) => {
        expect(statusTokens[status]).toMatch(/^status-/);
      });
    });
  });

  describe('Edge cases', () => {
    it('renders without crashing on sparse input (zero totals / missing statuses)', () => {
      // Zero total games with all statuses at 0.
      const emptyStats = createMockStats({
        totalGames: 0,
        completionStats: {
          [PlayStatus.NOT_STARTED]: 0,
          [PlayStatus.IN_PROGRESS]: 0,
          [PlayStatus.COMPLETED]: 0,
          [PlayStatus.MASTERED]: 0,
          [PlayStatus.DOMINATED]: 0,
          [PlayStatus.SHELVED]: 0,
          [PlayStatus.DROPPED]: 0,
          [PlayStatus.NOT_INTERESTED]: 0,
          [PlayStatus.REPLAY]: 0,
        },
        totalHoursPlayed: 0,
      });
      const { unmount } = render(<ProgressStatistics stats={emptyStats} />);
      expect(screen.getByText('Total Games')).toBeInTheDocument();
      expect(screen.getAllByText('0 games, 0.0%')).toHaveLength(Object.values(PlayStatus).length);
      unmount();

      // Sparse completionStats with most status keys missing.
      const partialStats = createMockStats({
        completionStats: {
          [PlayStatus.IN_PROGRESS]: 5,
        } as Record<PlayStatus, number>,
      });
      render(<ProgressStatistics stats={partialStats} />);
      expect(screen.getByText('In Progress')).toBeInTheDocument();
    });

    it('applies custom className', () => {
      const { container } = render(
        <ProgressStatistics stats={createMockStats()} className="custom-container" />,
      );

      expect(container.firstChild).toHaveClass('custom-container');
    });
  });
});
